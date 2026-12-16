package middleware

import (
	"context"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/BHMario/orbit/internal/apperror"
	"github.com/BHMario/orbit/internal/http/response"
)

// RateLimitDecision represents the result of evaluating a rate limit check.
type RateLimitDecision struct {
	Allowed    bool
	Limit      int
	Remaining  int
	ResetAt    time.Time
	RetryAfter time.Duration
}

// RateLimiter evaluates whether an operation associated with key may proceed.
// Implementations can be backed by in-memory state (MVP) or an external store.
type RateLimiter interface {
	Allow(ctx context.Context, key string) (RateLimitDecision, error)
}

// KeyFunc derives a rate-limiting bucket key from an incoming HTTP request.
type KeyFunc func(r *http.Request) string

type fixedWindowBucket struct {
	count   int
	resetAt time.Time
}

// MemoryRateLimiter is a thread-safe, in-memory fixed-window rate limiter with
// lazy eviction of expired buckets.
type MemoryRateLimiter struct {
	mu          sync.Mutex
	limit       int
	window      time.Duration
	buckets     map[string]*fixedWindowBucket
	now         func() time.Time
	lastCleanup time.Time
}

// NewMemoryRateLimiter creates an in-memory fixed-window limiter allowing up to
// limit requests per window per key.
func NewMemoryRateLimiter(limit int, window time.Duration) *MemoryRateLimiter {
	if limit < 1 {
		limit = 1
	}
	if window <= 0 {
		window = time.Minute
	}
	nowFn := time.Now
	return &MemoryRateLimiter{
		limit:       limit,
		window:      window,
		buckets:     make(map[string]*fixedWindowBucket),
		now:         nowFn,
		lastCleanup: nowFn(),
	}
}

// Allow checks and updates the quota for key.
func (m *MemoryRateLimiter) Allow(_ context.Context, key string) (RateLimitDecision, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()

	// Periodically evict expired entries to bound memory growth.
	if now.Sub(m.lastCleanup) >= m.window {
		for k, b := range m.buckets {
			if !now.Before(b.resetAt) {
				delete(m.buckets, k)
			}
		}
		m.lastCleanup = now
	}

	b, exists := m.buckets[key]
	if !exists || !now.Before(b.resetAt) {
		b = &fixedWindowBucket{
			count:   1,
			resetAt: now.Add(m.window),
		}
		m.buckets[key] = b
		return RateLimitDecision{
			Allowed:   true,
			Limit:     m.limit,
			Remaining: max(0, m.limit-1),
			ResetAt:   b.resetAt,
		}, nil
	}

	if b.count >= m.limit {
		retryAfter := b.resetAt.Sub(now)
		if retryAfter < 0 {
			retryAfter = 0
		}
		return RateLimitDecision{
			Allowed:    false,
			Limit:      m.limit,
			Remaining:  0,
			ResetAt:    b.resetAt,
			RetryAfter: retryAfter,
		}, nil
	}

	b.count++
	return RateLimitDecision{
		Allowed:   true,
		Limit:     m.limit,
		Remaining: max(0, m.limit-b.count),
		ResetAt:   b.resetAt,
	}, nil
}

// ClientIPKey returns a KeyFunc that identifies clients by IP address.
// Proxy headers (X-Forwarded-For, X-Real-IP) are inspected only when trustProxy is true.
func ClientIPKey(trustProxy bool) KeyFunc {
	return func(r *http.Request) string {
		if trustProxy {
			if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
				first, _, _ := strings.Cut(xff, ",")
				if ip := net.ParseIP(strings.TrimSpace(first)); ip != nil {
					return ip.String()
				}
			}
			if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
				if ip := net.ParseIP(xri); ip != nil {
					return ip.String()
				}
			}
		}

		host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
		if err == nil && host != "" {
			return host
		}
		if r.RemoteAddr != "" {
			return r.RemoteAddr
		}
		return "unknown"
	}
}

// RateLimit enforces limiter using keyFn on incoming HTTP requests.
func RateLimit(limiter RateLimiter, keyFn KeyFunc, logger *slog.Logger) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if limiter == nil {
			return next
		}
		if keyFn == nil {
			keyFn = ClientIPKey(false)
		}

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFn(r)
			decision, err := limiter.Allow(r.Context(), key)
			if err != nil {
				// Fail open on rate limiter backend errors while logging for visibility.
				if logger != nil {
					logger.Error("rate limiter check failed",
						"error", err,
						"request_id", GetRequestID(r.Context()),
					)
				}
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(decision.Limit))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(decision.Remaining))
			w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(decision.ResetAt.Unix(), 10))

			if !decision.Allowed {
				retrySecs := max(1, int(math.Ceil(decision.RetryAfter.Seconds())))
				w.Header().Set("Retry-After", strconv.Itoa(retrySecs))
				response.WriteError(w, r, logger, apperror.RateLimited(""))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
