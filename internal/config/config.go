// Package config reads the service settings from environment variables,
// following the twelve-factor convention (the same idea as Laravel's .env,
// without the file: export the variables or use your process manager).
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds every setting of the service.
type Config struct {
	Addr       string   // KAAS_ADDR, default ":8080"
	RateLimit  float64  // KAAS_RATE_LIMIT, requests per second per IP, default 1
	RateBurst  int      // KAAS_RATE_BURST, default 1
	Bypassers  []string // THROTTLE_BYPASSERS, comma separated secrets
	TrustProxy bool     // KAAS_TRUST_PROXY, default false
	GrammarDir string   // KAAS_GRAMMAR_DIR, empty = embedded grammars
	PublicURL  string   // KAAS_PUBLIC_URL, base URL shown on the homepage
}

// FromEnv builds a Config from the process environment.
func FromEnv() (Config, error) { return Load(os.Getenv) }

// Load builds a Config using getenv to read variables. Taking the lookup
// function as a parameter makes the function testable without touching
// the real environment.
func Load(getenv func(string) string) (Config, error) {
	c := Config{
		Addr:       ":8080",
		RateLimit:  1,
		RateBurst:  1,
		GrammarDir: getenv("KAAS_GRAMMAR_DIR"),
		PublicURL:  getenv("KAAS_PUBLIC_URL"),
		Bypassers:  splitList(getenv("THROTTLE_BYPASSERS")),
	}
	if v := getenv("KAAS_ADDR"); v != "" {
		c.Addr = v
	} else if v := getenv("PORT"); v != "" { // convention of many PaaS
		c.Addr = ":" + v
	}
	if v := getenv("KAAS_RATE_LIMIT"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f <= 0 {
			return c, fmt.Errorf("KAAS_RATE_LIMIT: want a positive number, got %q", v)
		}
		c.RateLimit = f
	}
	if v := getenv("KAAS_RATE_BURST"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return c, fmt.Errorf("KAAS_RATE_BURST: want a positive integer, got %q", v)
		}
		c.RateBurst = n
	}
	if v := getenv("KAAS_TRUST_PROXY"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return c, fmt.Errorf("KAAS_TRUST_PROXY: want true or false, got %q", v)
		}
		c.TrustProxy = b
	}
	return c, nil
}

// splitList parses "a, b ,,c" into [a b c].
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
