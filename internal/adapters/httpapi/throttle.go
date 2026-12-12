package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/ports"
)

// BypassHeader carries a pre-shared secret that skips the rate limiter.
const BypassHeader = "X-Bypass-Key"

// throttle is the middleware that rate limits by client IP, unless the
// request carries a valid bypass key.
type throttle struct {
	limiter    ports.RateLimiter
	bypass     bypassKeys
	trustProxy bool
}

func (t *throttle) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if t.bypass.valid(r.Header.Get(BypassHeader)) {
			next.ServeHTTP(w, r)
			return
		}
		if t.limiter != nil {
			ok, wait := t.limiter.Allow(clientIP(r, t.trustProxy))
			if !ok {
				secs := int(math.Ceil(wait.Seconds()))
				if secs < 1 {
					secs = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				writeJSON(w, http.StatusTooManyRequests, errorBody{Error: "Too Many Requests."})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// bypassKeys stores the SHA-256 of each secret. Comparing digests with
// subtle.ConstantTimeCompare takes the same time whatever the input, so the
// response time does not leak how many leading bytes of a guess are right.
type bypassKeys [][sha256.Size]byte

func newBypassKeys(keys []string) bypassKeys {
	var out bypassKeys
	for _, k := range keys {
		if k = strings.TrimSpace(k); k != "" {
			out = append(out, sha256.Sum256([]byte(k)))
		}
	}
	return out
}

func (b bypassKeys) valid(candidate string) bool {
	if candidate == "" || len(b) == 0 {
		return false
	}
	sum := sha256.Sum256([]byte(candidate))
	match := 0
	for _, k := range b {
		// No early return: every key is compared every time.
		match |= subtle.ConstantTimeCompare(sum[:], k[:])
	}
	return match == 1
}

// clientIP returns the key used for rate limiting.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		// The last entry is the one appended by our own proxy; the ones
		// before it are whatever the client chose to send, so they cannot
		// be trusted.
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
