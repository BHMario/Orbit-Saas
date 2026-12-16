package middleware

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/BHMario/orbit/internal/apperror"
	"github.com/BHMario/orbit/internal/http/response"
)

// CORS enforces an explicit origin allowlist (never wildcard '*') and handles
// CORS preflight requests.
func CORS(allowedOrigins []string) func(next http.Handler) http.Handler {
	allowlist := buildOriginSet(allowedOrigins)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Add("Vary", "Origin")

			origin := normalizeOrigin(r.Header.Get("Origin"))
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}

			_, allowed := allowlist[origin]
			isPreflight := r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""

			if !allowed {
				if isPreflight {
					response.WriteError(w, r, nil, apperror.Forbidden("cors_origin_forbidden", "Origin is not allowed."))
					return
				}
				// Proceed without Access-Control-Allow-* headers so browsers block cross-origin reads.
				next.ServeHTTP(w, r)
				return
			}

			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Expose-Headers", RequestIDHeader)

			if isPreflight {
				h.Add("Vary", "Access-Control-Request-Method")
				h.Add("Vary", "Access-Control-Request-Headers")
				h.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Content-Type, X-Request-ID, X-CSRF-Token, Idempotency-Key")
				h.Set("Access-Control-Max-Age", "600")
				response.NoContent(w)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// OriginValidation checks Origin, Referer, and Sec-Fetch-Site headers on state-changing
// HTTP methods (POST, PUT, PATCH, DELETE) to mitigate cross-origin mutation requests.
func OriginValidation(allowedOrigins []string) func(next http.Handler) http.Handler {
	allowlist := buildOriginSet(allowedOrigins)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isSafeMethod(r.Method) {
				next.ServeHTTP(w, r)
				return
			}

			if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
				response.WriteError(w, r, nil, apperror.Forbidden("origin_forbidden", "Cross-site mutation requests are not allowed."))
				return
			}

			if origin := normalizeOrigin(r.Header.Get("Origin")); origin != "" {
				if _, ok := allowlist[origin]; !ok {
					response.WriteError(w, r, nil, apperror.Forbidden("origin_forbidden", "Request origin is not allowed."))
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			if referer := r.Header.Get("Referer"); referer != "" {
				refOrigin := extractOriginFromReferer(referer)
				if _, ok := allowlist[refOrigin]; !ok {
					response.WriteError(w, r, nil, apperror.Forbidden("origin_forbidden", "Request referer origin is not allowed."))
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}

func buildOriginSet(origins []string) map[string]struct{} {
	set := make(map[string]struct{}, len(origins))
	for _, o := range origins {
		normalized := normalizeOrigin(o)
		if normalized == "" || normalized == "*" {
			continue
		}
		set[normalized] = struct{}{}
	}
	return set
}

func normalizeOrigin(raw string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(raw), "/"))
}

func extractOriginFromReferer(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}
