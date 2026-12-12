package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestSSO(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("192.168.1.10/32")}
	const hdr = "X-authentik-username"
	var gotUser, gotHeader string
	h := SSO(trusted, hdr)(Auth("token-0123456789abcdef", nil, func(*http.Request) string { return "no" })(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotUser, gotHeader = SSOUser(r.Context()), r.Header.Get(hdr)
			w.WriteHeader(http.StatusOK)
		})))

	cases := []struct {
		name, remote, user string
		want               int
		wantUser           string
	}{
		{"trusted proxy signs in", "192.168.1.10:5555", "jan", 200, "jan"},
		{"ipv4-mapped proxy", "[::ffff:192.168.1.10]:5555", "jan", 200, "jan"},
		{"untrusted peer cannot", "192.168.1.99:5555", "jan", 401, ""},
		{"trusted proxy without user", "192.168.1.10:5555", "", 401, ""},
		{"header injection rejected", "192.168.1.10:5555", "jan\nadmin", 401, ""},
	}
	for _, c := range cases {
		gotUser, gotHeader = "", ""
		r := httptest.NewRequest("GET", "/api/v1/jobs", nil)
		r.RemoteAddr = c.remote
		if c.user != "" {
			r.Header[http.CanonicalHeaderKey(hdr)] = []string{c.user}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want || gotUser != c.wantUser {
			t.Errorf("%s: status %d user %q, want %d %q", c.name, w.Code, gotUser, c.want, c.wantUser)
		}
		if c.want == 200 && gotHeader == "" {
			t.Errorf("%s: header should be kept for a trusted proxy", c.name)
		}
	}

	// an untrusted peer's header never reaches the handler, even on public paths
	open := SSO(trusted, hdr)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { gotHeader = r.Header.Get(hdr) }))
	r := httptest.NewRequest("GET", "/healthz", nil)
	r.RemoteAddr = "192.168.1.99:1"
	r.Header.Set(hdr, "jan")
	open.ServeHTTP(httptest.NewRecorder(), r)
	if gotHeader != "" {
		t.Fatal("header from an untrusted peer must be stripped")
	}
}

func TestSSOOffIsPassThrough(t *testing.T) {
	called := false
	h := SSO(nil, "")(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if !called {
		t.Fatal("handler not called")
	}
}
