package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestTokenIPs(t *testing.T) {
	allowed := []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("192.168.1.10/32")}
	trusted := []netip.Prefix{netip.MustParsePrefix("192.168.1.10/32")}
	const token = "token-0123456789abcdef"
	build := func(list []netip.Prefix, trustProxy bool) http.Handler {
		return SSO(trusted, "X-authentik-username")(TokenIPs(list, trustProxy, map[string]bool{"/api/v1/info": true})(
			Auth(token, map[string]bool{"/api/v1/info": true}, func(*http.Request) string { return "no" })(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))))
	}
	cases := []struct {
		name, path, remote, xff, bearer, sso string
		list                                 []netip.Prefix
		trustProxy                           bool
		want                                 int
	}{
		{"no list: anywhere", "/api/v1/jobs", "203.0.113.9:1", "", token, "", nil, false, 200},
		{"listed peer", "/api/v1/jobs", "198.51.100.7:1", "", token, "", allowed, false, 200},
		{"peer outside the list", "/api/v1/jobs", "203.0.113.9:1", "", token, "", allowed, false, 403},
		{"ipv4-mapped peer", "/api/v1/jobs", "[::ffff:198.51.100.7]:1", "", token, "", allowed, false, 200},
		{"X-Forwarded-For ignored without trust", "/api/v1/jobs", "203.0.113.9:1", "198.51.100.7", token, "", allowed, false, 403},
		{"last entry via trusted proxy", "/api/v1/jobs", "10.0.0.1:1", "1.2.3.4, 198.51.100.7", token, "", allowed, true, 200},
		{"forged first entry", "/api/v1/jobs", "10.0.0.1:1", "198.51.100.7, 1.2.3.4", token, "", allowed, true, 403},
		{"wrong token from a listed peer is still 401", "/api/v1/jobs", "198.51.100.7:1", "", "nope", "", allowed, false, 401},
		{"no token is left to Auth (401)", "/api/v1/jobs", "203.0.113.9:1", "", "", "", allowed, false, 401},
		{"public path is not checked", "/api/v1/info", "203.0.113.9:1", "", token, "", allowed, false, 200},
		{"SSO user is not checked", "/api/v1/jobs", "192.168.1.10:1", "", "", "jan", allowed[:1], false, 200},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", c.path, nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if c.bearer != "" {
			r.Header.Set("Authorization", "Bearer "+c.bearer)
		}
		if c.sso != "" {
			r.Header.Set("X-authentik-username", c.sso)
		}
		w := httptest.NewRecorder()
		build(c.list, c.trustProxy).ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.name, w.Code, c.want)
		}
	}
}
