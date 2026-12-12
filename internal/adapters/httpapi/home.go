package httpapi

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/domain"
	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/ports"
)

//go:embed web/home.html web/static
var webFS embed.FS

// homeTmpl is parsed once at package initialisation: template.Must panics
// on a syntax error, so a broken template stops the program at startup
// (and fails every test) instead of failing a request.
var homeTmpl = template.Must(template.ParseFS(webFS, "web/home.html"))

func staticHandler() http.Handler {
	sub, err := fs.Sub(webFS, "web/static")
	if err != nil {
		panic(err) // cannot happen: the directory is embedded above
	}
	return http.StripPrefix("/static/", http.FileServerFS(sub))
}

// sampleTTL is how long a homepage sample is reused, like the 15 second
// Cache::remember of the Laravel version.
const sampleTTL = 15 * time.Second

type homeLink struct{ Label, Description, URL, Image string }

var ecosystem = []homeLink{
	{"polygen-go on GitHub", "Go port of the Polygen sentence generator", "https://github.com/Procionegobbo/polygen-go", "https://github.githubassets.com/favicons/favicon.png"},
	{"Polygen", "The original grammar engine by Alvise Spanò", "https://github.com/alvisespano/Polygen", "https://github.githubassets.com/favicons/favicon.png"},
	{"Federico Maiorini", "Backend dev & GM, personal blog", "https://procionegobbo.it", "https://procionegobbo.it/favicon.png"},
	{"Chimera Forge", "AI art for tabletop RPG sessions", "https://chimera-forge.it", "https://chimera-forge.it/apple-touch-icon.png"},
	{"Kichand the KoboldBot", "Discord bot that summons koboldi", "https://kichand.procionegobbo.it", "https://kichand.procionegobbo.it/assets/kichand-icon.jpg"},
	{"Go", "The language behind KAAS", "https://go.dev", "https://go.dev/images/favicon-gopher.png"},
}

var languageLabels = map[domain.Language]string{"en": "English", "it": "Italian"}

type homeSample struct {
	Lang  domain.Language
	Label string
	JSON  string
}

type homeData struct {
	Endpoint  string
	RateLimit string
	Languages []domain.Language
	Samples   []homeSample
	Links     []homeLink
}

type home struct {
	svc        ports.KoboldService
	log        *slog.Logger
	publicURL  string
	trustProxy bool
	rateText   string
	samples    *sampleCache
}

func (h *home) serve(w http.ResponseWriter, r *http.Request) {
	data := homeData{
		Endpoint:  h.endpoint(r),
		RateLimit: h.rateText,
		Languages: h.svc.Languages(),
		Links:     ecosystem,
	}
	for _, lang := range data.Languages {
		js, err := h.samples.get(r.Context(), lang)
		if err != nil {
			// The page is still useful without a sample: log and go on.
			h.log.Error("homepage sample", "lang", lang, "err", err)
			continue
		}
		label := languageLabels[lang]
		if label == "" {
			label = strings.ToUpper(string(lang))
		}
		data.Samples = append(data.Samples, homeSample{Lang: lang, Label: label, JSON: js})
	}

	// Render into a buffer first: if the template fails halfway we can
	// still send a clean 500 instead of half a page with status 200.
	var buf bytes.Buffer
	if err := homeTmpl.Execute(&buf, data); err != nil {
		h.log.Error("homepage template", "err", err)
		http.Error(w, "Internal server error.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}

// endpoint is the URL shown in the code examples: the configured public
// URL, or else the one the browser used to reach us.
func (h *home) endpoint(r *http.Request) string {
	base := h.publicURL
	if base == "" {
		scheme := "http"
		if r.TLS != nil || (h.trustProxy && r.Header.Get("X-Forwarded-Proto") == "https") {
			scheme = "https"
		}
		base = scheme + "://" + r.Host
	}
	return strings.TrimRight(base, "/") + "/api/generate-kobold"
}

func rateText(perSecond float64) string {
	if perSecond == 1 {
		return "1 request per second"
	}
	return fmt.Sprintf("%g requests per second", perSecond)
}

// sampleCache keeps one pretty printed kobold per language for ttl.
type sampleCache struct {
	svc ports.KoboldService
	ttl time.Duration
	now func() time.Time

	mu      sync.Mutex
	entries map[domain.Language]sampleEntry
}

type sampleEntry struct {
	json string
	at   time.Time
}

func newSampleCache(svc ports.KoboldService, ttl time.Duration) *sampleCache {
	return &sampleCache{svc: svc, ttl: ttl, now: time.Now, entries: make(map[domain.Language]sampleEntry)}
}

func (c *sampleCache) get(ctx context.Context, lang domain.Language) (string, error) {
	// Holding the lock while generating is deliberate: generation takes
	// microseconds, and it means concurrent visitors after expiry wait
	// for one fresh sample instead of all generating their own.
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[lang]; ok && c.now().Sub(e.at) < c.ttl {
		return e.json, nil
	}
	k, _, err := c.svc.Generate(ctx, string(lang))
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // html/template escapes it anyway
	enc.SetIndent("", "  ")
	if err := enc.Encode(toResponse(k)); err != nil {
		return "", err
	}
	js := strings.TrimSpace(buf.String())
	c.entries[lang] = sampleEntry{json: js, at: c.now()}
	return js, nil
}
