// Package httpapi is the driving adapter that exposes the service over
// HTTP. It translates requests into calls to ports.KoboldService and domain
// errors into status codes; it holds no business logic.
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/ports"
)

// Options configures the HTTP adapter.
type Options struct {
	Service ports.KoboldService
	Limiter ports.RateLimiter
	// BypassKeys are the secrets that, sent in the X-Bypass-Key header,
	// skip the rate limiter. Empty disables the bypass.
	BypassKeys []string
	// TrustProxy makes the client IP come from X-Forwarded-For, which is
	// only safe when the service is reachable solely through a reverse
	// proxy that sets that header.
	TrustProxy bool
	// RatePerSecond is only shown on the homepage; the limiting itself is
	// done by Limiter.
	RatePerSecond float64
	// PublicURL is the base URL used in the homepage examples, such as
	// https://kaas.example.com. Empty means "the host of the request".
	PublicURL string
	Logger    *slog.Logger
}

// NewRouter returns the http.Handler of the service: the API route
// POST /api/generate-kobold behind the throttle, plus the homepage and its
// static assets.
func NewRouter(o Options) http.Handler {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	h := &handler{svc: o.Service, log: o.Logger}
	t := &throttle{
		limiter:    o.Limiter,
		bypass:     newBypassKeys(o.BypassKeys),
		trustProxy: o.TrustProxy,
	}

	mux := http.NewServeMux()
	// Go 1.22+ patterns: method and path in one string. Other methods on
	// this path get 405 Method Not Allowed for free.
	mux.Handle("POST /api/generate-kobold", t.wrap(http.HandlerFunc(h.generateKobold)))

	if o.RatePerSecond <= 0 {
		o.RatePerSecond = 1
	}
	hp := &home{
		svc:        o.Service,
		log:        o.Logger,
		publicURL:  o.PublicURL,
		trustProxy: o.TrustProxy,
		rateText:   rateText(o.RatePerSecond),
		samples:    newSampleCache(o.Service, sampleTTL),
	}
	// "{$}" anchors the pattern: only "/" itself, not every path (a bare
	// "/" pattern in ServeMux matches everything not matched elsewhere).
	// The homepage is not throttled: its samples are cached instead.
	mux.HandleFunc("GET /{$}", hp.serve)
	mux.Handle("GET /static/", staticHandler())
	return mux
}
