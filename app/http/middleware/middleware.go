// Package middleware holds terp's HTTP middleware: request ids, logging, panic
// recovery, security headers and bearer-token auth.
package middleware

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"runtime/debug"
	"strings"
	"time"
)

type ctxKey int

const (
	requestIDKey ctxKey = iota
	ssoUserKey
)

// Chain applies middleware so the first one listed runs first.
func Chain(h http.Handler, mw ...func(http.Handler) http.Handler) http.Handler {
	for i := len(mw) - 1; i >= 0; i-- {
		h = mw[i](h)
	}
	return h
}

// RequestID gives every request an id (kept from X-Request-ID if it is sane).
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if len(id) == 0 || len(id) > 64 || strings.ContainsAny(id, "\r\n\t ") {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			id = hex.EncodeToString(b)
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

// GetRequestID returns the id of the current request.
func GetRequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusWriter) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// Logger logs one line per API request (static files and health checks are skipped).
func Logger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w}
			next.ServeHTTP(sw, r)
			if !strings.HasPrefix(r.URL.Path, "/api/") {
				return
			}
			log.Info("http", "method", r.Method, "path", r.URL.Path, "status", sw.status,
				"bytes", sw.bytes, "ms", time.Since(start).Milliseconds(), "id", GetRequestID(r.Context()))
		})
	}
}

// Recover turns a panic into a 500 instead of a dropped connection.
func Recover(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if v := recover(); v != nil {
					if v == http.ErrAbortHandler {
						panic(v)
					}
					log.Error("panic", "err", v, "path", r.URL.Path, "stack", string(debug.Stack()))
					WriteError(w, http.StatusInternalServerError, "errors.internal", "internal error")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaders sets a strict default for every response.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

// SSO signs a request in as the user in header, but only when the TCP peer is one
// of the trusted proxies. From any other peer the header is removed, so nothing
// further down can trust it. The peer is r.RemoteAddr, never X-Forwarded-For.
func SSO(trusted []netip.Prefix, header string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if header == "" || len(trusted) == 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := strings.TrimSpace(r.Header.Get(header))
			if user != "" && peerTrusted(r.RemoteAddr, trusted) && saneUser(user) {
				r = r.WithContext(context.WithValue(r.Context(), ssoUserKey, user))
			} else {
				r.Header.Del(header)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// SSOUser returns the user a trusted proxy signed in, or "".
func SSOUser(ctx context.Context) string {
	u, _ := ctx.Value(ssoUserKey).(string)
	return u
}

func peerTrusted(remote string, trusted []netip.Prefix) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func saneUser(u string) bool {
	return len(u) <= 256 && !strings.ContainsAny(u, "\r\n\t\x00")
}

// TokenIPs refuses an API request that carries a bearer token from an address outside allowed
// (TERP_API_ALLOWED_IPS). With an empty list it does nothing. A request that SSO signed in is
// let through: the proxy is the control for people, the list is for the token that scripts hold.
// With trustProxy the client is the last X-Forwarded-For entry (the one the reverse proxy added;
// earlier entries come from the client and can be forged), otherwise the TCP peer.
func TokenIPs(allowed []netip.Prefix, trustProxy bool, public map[string]bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if len(allowed) == 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") && !public[r.URL.Path] && SSOUser(r.Context()) == "" &&
				strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") &&
				!peerTrusted(clientAddr(r, trustProxy), allowed) {
				WriteError(w, http.StatusForbidden, "errors.ip_not_allowed", "this token may not be used from your IP address")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func clientAddr(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
			parts := strings.Split(fwd, ",")
			if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
				return last
			}
		}
	}
	return r.RemoteAddr
}

// Auth requires "Authorization: Bearer <token>" on /api/ routes, except the public
// ones. With token "" (TERP_AUTH=none) everything is open. A request that SSO
// signed in needs no token.
func Auth(token string, public map[string]bool, msg func(r *http.Request) string) func(http.Handler) http.Handler {
	want := []byte(token)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if token == "" || !strings.HasPrefix(r.URL.Path, "/api/") || public[r.URL.Path] || SSOUser(r.Context()) != "" {
				next.ServeHTTP(w, r)
				return
			}
			got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(got)), want) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="terp"`)
				WriteError(w, http.StatusUnauthorized, "errors.unauthorized", msg(r))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// WriteJSON writes v as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}

// WriteError writes {"error": msg, "code": code}.
func WriteError(w http.ResponseWriter, status int, code, msg string) {
	WriteJSON(w, status, map[string]string{"error": msg, "code": code})
}
