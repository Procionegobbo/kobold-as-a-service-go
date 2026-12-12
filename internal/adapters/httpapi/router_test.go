package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/adapters/polygen"
	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/domain"
	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/service"
)

var koboldKeys = []string{
	"KoboldName", "KoboldSurname", "KoboldOrigin", "KoboldColor", "SpecialTrait",
	"KoboldKinship", "KoboldDish", "KoboldStory", "KoboldJob",
}

// quiet discards the error logs that some tests trigger on purpose.
var quiet = slog.New(slog.DiscardHandler)

// allowAll and denyAll are tiny RateLimiter doubles.
type allowAll struct{}

func (allowAll) Allow(string) (bool, time.Duration) { return true, 0 }

type denyAll struct{ calls int }

func (d *denyAll) Allow(string) (bool, time.Duration) {
	d.calls++
	return false, 300 * time.Millisecond
}

// realRouter wires the real core and Polygen adapter: these tests cover the
// whole hexagon except the network, like Laravel feature tests.
func realRouter(t *testing.T, o Options) http.Handler {
	t.Helper()
	gen, err := polygen.New(polygen.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	o.Service = service.NewKoboldService(gen)
	if o.Limiter == nil {
		o.Limiter = allowAll{}
	}
	o.Logger = quiet
	return NewRouter(o)
}

func post(h http.Handler, body string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/generate-kobold", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGenerateKobold(t *testing.T) {
	h := realRouter(t, Options{})
	tests := []struct {
		name, body, lang string
	}{
		{"empty body", "", "it"},
		{"empty object", "{}", "it"},
		{"italian", `{"language":"it"}`, "it"},
		{"english", `{"language":"en"}`, "en"},
		{"upper case", `{"language":"EN"}`, "en"},
		{"unknown falls back", `{"language":"fr"}`, "it"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := post(h, tt.body)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			if got := rec.Header().Get("Content-Language"); got != tt.lang {
				t.Fatalf("Content-Language %q, want %q", got, tt.lang)
			}
			var m map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
				t.Fatal(err)
			}
			for _, k := range koboldKeys {
				if _, ok := m[k]; !ok {
					t.Fatalf("missing key %s in %s", k, rec.Body)
				}
			}
		})
	}
}

func TestValidation(t *testing.T) {
	h := realRouter(t, Options{})
	for _, body := range []string{`{"language":"ita"}`, `{"language":"1t"}`, `{"language":"42"}`, `{"language":""}`} {
		rec := post(h, body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status %d, want 422", body, rec.Code)
		}
		var v validationBody
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || len(v.Errors["language"]) == 0 {
			t.Fatalf("%s: body %s", body, rec.Body)
		}
	}
}

func TestBadRequest(t *testing.T) {
	h := realRouter(t, Options{})
	for _, body := range []string{`{`, `{"language":42}`, `[1]`, strings.Repeat(" ", 2000) + "{}"} {
		if rec := post(h, body); rec.Code != http.StatusBadRequest {
			t.Fatalf("%.20q: status %d, want 400", body, rec.Code)
		}
	}
}

func TestMethodNotAllowed(t *testing.T) {
	h := realRouter(t, Options{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/generate-kobold", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d, want 405", rec.Code)
	}
}

// failingService lets us check how domain errors become HTTP responses.
type failingService struct{ err error }

func (failingService) Languages() []domain.Language { return []domain.Language{"it"} }

func (f failingService) Generate(context.Context, string) (domain.Kobold, domain.Language, error) {
	return domain.Kobold{}, "", f.err
}

func TestErrorMapping(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{domain.ErrGrammarUnavailable, "Grammar file could not be loaded."},
		{domain.ErrMalformedOutput, "Generated output was not valid JSON."},
		{errors.New("boom"), "Internal server error."},
	}
	for _, tt := range tests {
		h := NewRouter(Options{Service: failingService{tt.err}, Limiter: allowAll{}, Logger: quiet})
		rec := post(h, `{"language":"it"}`)
		var e errorBody
		_ = json.Unmarshal(rec.Body.Bytes(), &e)
		if rec.Code != http.StatusInternalServerError || e.Error != tt.want {
			t.Fatalf("%v: got %d %q", tt.err, rec.Code, e.Error)
		}
	}
}

func TestThrottle(t *testing.T) {
	lim := &denyAll{}
	h := realRouter(t, Options{Limiter: lim, BypassKeys: []string{"s3cret", " other "}})

	rec := post(h, "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("Retry-After %q, want 1", rec.Header().Get("Retry-After"))
	}

	for _, key := range []string{"s3cret", "other"} {
		lim.calls = 0
		if rec := post(h, "", BypassHeader, key); rec.Code != http.StatusOK {
			t.Fatalf("bypass %q: status %d", key, rec.Code)
		}
		if lim.calls != 0 {
			t.Fatal("a bypassed request must not touch the limiter")
		}
	}
	for _, key := range []string{"wrong", "s3cre", "S3CRET"} {
		if rec := post(h, "", BypassHeader, key); rec.Code != http.StatusTooManyRequests {
			t.Fatalf("key %q: status %d, want 429", key, rec.Code)
		}
	}
}

func TestNoBypassKeysConfigured(t *testing.T) {
	h := realRouter(t, Options{Limiter: &denyAll{}})
	if rec := post(h, "", BypassHeader, ""); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status %d, want 429", rec.Code)
	}
}

func TestClientIP(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.RemoteAddr = "10.0.0.1:5555"
	req.Header.Set("X-Forwarded-For", "6.6.6.6, 1.2.3.4")
	if got := clientIP(req, false); got != "10.0.0.1" {
		t.Fatalf("untrusted: %q", got)
	}
	if got := clientIP(req, true); got != "1.2.3.4" {
		t.Fatalf("trusted: %q", got)
	}
}

// The route lives under /api, like the Laravel service it replaces.
func TestRoutePath(t *testing.T) {
	h := realRouter(t, Options{})
	req := httptest.NewRequest(http.MethodPost, "/generate-kobold", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/generate-kobold: status %d, want 404", rec.Code)
	}
}
