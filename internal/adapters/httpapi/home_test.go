package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/domain"
)

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHomepage(t *testing.T) {
	h := realRouter(t, Options{Limiter: &denyAll{}}) // the homepage is never throttled
	rec := get(h, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("Content-Type %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Kobold As A Service",
		"http://example.com/api/generate-kobold", // httptest requests have Host example.com
		"language=en · English",
		"language=it · Italian",
		"&#34;KoboldName&#34;", // the sample JSON, HTML-escaped by html/template
		"1 request per second",
		"polygen-go",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("homepage does not contain %q", want)
		}
	}
}

func TestHomepagePublicURL(t *testing.T) {
	h := realRouter(t, Options{PublicURL: "https://kaas.example.org/", RatePerSecond: 2})
	body := get(h, "/").Body.String()
	if !strings.Contains(body, "https://kaas.example.org/api/generate-kobold") {
		t.Error("public URL not used in the examples")
	}
	if !strings.Contains(body, "2 requests per second") {
		t.Error("rate limit text not updated")
	}
}

func TestStaticAndNotFound(t *testing.T) {
	h := realRouter(t, Options{})
	rec := get(h, "/static/style.css")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("style.css: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec := get(h, "/static/tabs.js"); rec.Code != http.StatusOK {
		t.Fatalf("tabs.js: %d", rec.Code)
	}
	for _, p := range []string{"/nope", "/static/home.html"} {
		if rec := get(h, p); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", p, rec.Code)
		}
	}
	// ServeMux cleans ".." with a redirect, so the template outside
	// static/ can never be reached.
	if rec := get(h, "/static/../home.html"); rec.Code == http.StatusOK {
		t.Error("path traversal served a file")
	}
}

func TestHomepageWithoutSamples(t *testing.T) {
	h := NewRouter(Options{Service: failingService{domain.ErrMalformedOutput}, Limiter: allowAll{}, Logger: quiet})
	rec := get(h, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: a failing generator must not break the page", rec.Code)
	}
}

// countingService counts generations, to test the sample cache.
type countingService struct{ calls int }

func (c *countingService) Languages() []domain.Language { return []domain.Language{"it"} }

func (c *countingService) Generate(context.Context, string) (domain.Kobold, domain.Language, error) {
	c.calls++
	return domain.Kobold{Name: "Kandr"}, "it", nil
}

func TestSampleCache(t *testing.T) {
	svc := &countingService{}
	c := newSampleCache(svc, 15*time.Second)
	now := time.Unix(1_000_000, 0)
	c.now = func() time.Time { return now }

	for i := 0; i < 3; i++ {
		js, err := c.get(context.Background(), "it")
		if err != nil || !strings.Contains(js, `"KoboldName": "Kandr"`) {
			t.Fatalf("got %q, %v", js, err)
		}
	}
	if svc.calls != 1 {
		t.Fatalf("%d generations within the TTL, want 1", svc.calls)
	}
	now = now.Add(16 * time.Second)
	_, _ = c.get(context.Background(), "it")
	if svc.calls != 2 {
		t.Fatalf("%d generations after the TTL, want 2", svc.calls)
	}
}
