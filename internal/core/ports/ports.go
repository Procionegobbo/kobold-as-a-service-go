// Package ports declares the interfaces between the core and the outside.
//
// Driving (incoming) ports are implemented by the core and called by
// adapters such as the HTTP API. Driven (outgoing) ports are called by the
// core, or by an incoming adapter, and implemented by adapters such as the
// Polygen engine or the in-memory rate limiter.
package ports

import (
	"context"
	"time"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/domain"
)

// KoboldService is the driving port: the use case "generate a kobold".
type KoboldService interface {
	// Generate validates the requested language (an empty string means the
	// default) and returns a new kobold. It returns domain.ErrInvalidLanguage
	// for a malformed code; an unknown but well formed code falls back to
	// domain.DefaultLanguage.
	Generate(ctx context.Context, language string) (domain.Kobold, domain.Language, error)
	// Languages lists the languages that have a grammar, sorted.
	Languages() []domain.Language
}

// KoboldGenerator is a driven port: something able to invent kobolds.
type KoboldGenerator interface {
	// Languages lists the supported languages, sorted.
	Languages() []domain.Language
	// Supports reports whether kobolds can be generated in lang.
	Supports(lang domain.Language) bool
	// Generate returns a new kobold described in lang.
	Generate(ctx context.Context, lang domain.Language) (domain.Kobold, error)
}

// RateLimiter is a driven port used by the HTTP adapter to throttle
// callers. key identifies the caller, typically its IP address.
type RateLimiter interface {
	// Allow consumes one request for key. When the request is refused it
	// also says how long the caller should wait before retrying.
	Allow(key string) (ok bool, retryAfter time.Duration)
}
