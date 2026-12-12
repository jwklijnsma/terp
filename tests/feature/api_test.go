// Feature tests: the whole app over HTTP, with a fake engine instead of Python.
package feature

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jwklijnsma/terp/app/engines"
	"github.com/jwklijnsma/terp/bootstrap"
	"github.com/jwklijnsma/terp/config"
)

const token = "test-token-0123456789"

type fakeExec struct{}

// Run behaves like an adapter: it checks the prepared input and writes a report.
func (fakeExec) Run(ctx context.Context, s engines.Spec, log io.Writer) (*engines.Result, error) {
	io.WriteString(log, "fake engine running\n")
	switch s.Engine {
	case "lorekeeper":
		return &engines.Result{OK: true, Answer: "42 (" + s.Lang + ")"}, nil
	case "vulnboard":
		select { // slow, so tests can cancel it
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Second):
		}
	}
	if s.Input.Path != "" {
		if _, err := os.Stat(s.Input.Path); err != nil {
			return nil, errors.New("prepared input missing: " + err.Error())
		}
	}
	_ = os.WriteFile(filepath.Join(s.OutDir, "report.md"), []byte("# report"), 0o640)
	return &engines.Result{
		OK: true, Summary: "1 finding",
		Findings:  []engines.Finding{{Rule: "AR001", Severity: "high", Message: "secret", File: "site.yml", Line: 3}},
		Artifacts: []string{"report.md"},
	}, nil
}

type harness struct {
	t   *testing.T
	srv *httptest.Server
	app *bootstrap.App
}

func setup(t *testing.T, mutate ...func(*config.Config)) *harness {
	t.Helper()
	repos := t.TempDir()
	_ = os.MkdirAll(filepath.Join(repos, "infra"), 0o750)
	_ = os.WriteFile(filepath.Join(repos, "infra", "site.yml"), []byte("- hosts: all\n"), 0o640)
	cfg := &config.Config{
		Addr: "127.0.0.1:0", DataDir: t.TempDir(), ReposDir: repos, Token: token,
		Workers: 2, JobTimeout: time.Minute, MaxUploadMB: 1, Python: "python3",
		Ollama:      []config.OllamaServer{{Name: "v620", URL: "http://127.0.0.1:1"}},
		DefaultLang: "en", Version: "test",
	}
	for _, m := range mutate {
		m(cfg)
	}
	web := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><div id=root></div>")}, "assets/app.js": {Data: []byte("1")}}
	app, err := bootstrap.New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), bootstrap.Options{
		Web: web, Executor: fakeExec{},
		Doctor: func(context.Context) (map[string]string, error) {
			return map[string]string{"ansible": "ok", "labscout": "nmap is not installed"}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	app.Start()
	srv := httptest.NewServer(app.Handler)
	t.Cleanup(func() { srv.Close(); app.Queue.Shutdown(time.Second) })
	return &harness{t: t, srv: srv, app: app}
}

func (h *harness) do(method, path string, body io.Reader, hdr map[string]string) (*http.Response, []byte) {
	h.t.Helper()
	req, _ := http.NewRequest(method, h.srv.URL+path, body)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, b
}

func (h *harness) json(method, path, body string, wantStatus int, out any) {
	h.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	resp, b := h.do(method, path, r, nil)
	if resp.StatusCode != wantStatus {
		h.t.Fatalf("%s %s: status %d, want %d: %s", method, path, resp.StatusCode, wantStatus, b)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			h.t.Fatalf("%s %s: %v: %s", method, path, err, b)
		}
	}
}

type job struct {
	ID     string          `json:"id"`
	Status string          `json:"status"`
	Error  string          `json:"error"`
	Lang   string          `json:"lang"`
	Result *engines.Result `json:"result"`
}

func (h *harness) wait(id string, want string) job {
	h.t.Helper()
	var j job
	for i := 0; i < 500; i++ {
		h.json("GET", "/api/v1/jobs/"+id, "", 200, &j)
		if j.Status == want {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.t.Fatalf("job %s is %s (%s), want %s", id, j.Status, j.Error, want)
	return j
}

func TestHealthAndPublicInfo(t *testing.T) {
	h := setup(t)
	for _, p := range []string{"/healthz", "/readyz"} {
		resp, _ := h.do("GET", p, nil, map[string]string{"Authorization": ""})
		if resp.StatusCode != 200 {
			t.Errorf("%s: %d", p, resp.StatusCode)
		}
	}
	resp, b := h.do("GET", "/api/v1/info", nil, map[string]string{"Authorization": "", "Accept-Language": "fy-NL,nl;q=0.9"})
	if resp.StatusCode != 200 {
		t.Fatalf("info: %d", resp.StatusCode)
	}
	var info struct {
		Languages   []struct{ Code string } `json:"languages"`
		DefaultLang string                  `json:"default_lang"`
	}
	_ = json.Unmarshal(b, &info)
	if len(info.Languages) != 5 || info.DefaultLang != "fy" {
		t.Fatalf("info: %s", b)
	}
	if resp.Header.Get("Content-Security-Policy") == "" || resp.Header.Get("X-Request-ID") == "" {
		t.Error("security headers or request id missing")
	}
}

func TestAuthRequired(t *testing.T) {
	h := setup(t)
	for _, auth := range []string{"", "Bearer wrong", "Basic " + token, token} {
		resp, b := h.do("GET", "/api/v1/jobs", nil, map[string]string{"Authorization": auth, "Accept-Language": "de"})
		if resp.StatusCode != 401 {
			t.Fatalf("auth %q: status %d", auth, resp.StatusCode)
		}
		if !strings.Contains(string(b), "Token") { // German message
			t.Errorf("401 message not translated: %s", b)
		}
	}
	// the UI itself loads without a token
	resp, b := h.do("GET", "/some/client/route", nil, map[string]string{"Authorization": ""})
	if resp.StatusCode != 200 || !strings.Contains(string(b), "root") {
		t.Fatalf("SPA fallback: %d %s", resp.StatusCode, b)
	}
}

func TestAuthDisabled(t *testing.T) {
	h := setup(t, func(c *config.Config) { c.AuthDisabled = true; c.Token = "" })
	resp, _ := h.do("GET", "/api/v1/jobs", nil, map[string]string{"Authorization": ""})
	if resp.StatusCode != 200 {
		t.Fatalf("TERP_AUTH=none: status %d", resp.StatusCode)
	}
}

func TestEnginesTranslatedAndStatus(t *testing.T) {
	h := setup(t)
	for lang, title := range map[string]string{"en": "Ansible review", "nl": "Ansible-review", "fy": "Ansible-review", "de": "Ansible-Review", "fr": "Revue Ansible"} {
		var out struct {
			Engines []struct {
				ID, Title, Reason string
				Enabled           bool
			} `json:"engines"`
			Areas []struct{ ID, Title string } `json:"areas"`
		}
		h.json("GET", "/api/v1/engines?lang="+lang, "", 200, &out)
		if len(out.Engines) != 10 || len(out.Areas) != 5 {
			t.Fatalf("%s: %d engines, %d areas", lang, len(out.Engines), len(out.Areas))
		}
		for _, e := range out.Engines {
			if e.ID == "ansible" && e.Title != title {
				t.Errorf("%s: ansible title %q, want %q", lang, e.Title, title)
			}
			if e.ID == "labscout" && (e.Enabled || !strings.Contains(e.Reason, "nmap")) {
				t.Errorf("labscout should be disabled with a reason: %+v", e)
			}
		}
	}
}

func TestJobLifecycleJSON(t *testing.T) {
	h := setup(t)
	var created job
	h.json("POST", "/api/v1/jobs", `{"engine":"ansible","input":{"kind":"path","path":"infra"},"options":{"use_llm":false},"lang":"fr"}`, 201, &created)
	if created.Status != "queued" || created.Lang != "fr" {
		t.Fatalf("created: %+v", created)
	}
	done := h.wait(created.ID, "done")
	if done.Result == nil || done.Result.Counts["high"] != 1 || len(done.Result.Findings) != 1 {
		t.Fatalf("result: %+v", done.Result)
	}

	resp, b := h.do("GET", "/api/v1/jobs/"+created.ID+"/log", nil, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(b), "fake engine running") {
		t.Fatalf("log: %d %q", resp.StatusCode, b)
	}
	resp, b = h.do("GET", "/api/v1/jobs/"+created.ID+"/files/report.md", nil, nil)
	if resp.StatusCode != 200 || string(b) != "# report" {
		t.Fatalf("file: %d %q", resp.StatusCode, b)
	}
	for _, evil := range []string{"../job.json", "..%2fjob.json", "%2e%2e/%2e%2e/%2e%2e/etc/passwd"} {
		resp, _ = h.do("GET", "/api/v1/jobs/"+created.ID+"/files/"+evil, nil, nil)
		if resp.StatusCode == 200 {
			t.Errorf("traversal %q was served", evil)
		}
	}

	var list struct{ Jobs []job }
	h.json("GET", "/api/v1/jobs?engine=ansible", "", 200, &list)
	if len(list.Jobs) != 1 || list.Jobs[0].Result == nil || len(list.Jobs[0].Result.Findings) != 0 {
		t.Fatalf("list should carry a summary without findings: %+v", list.Jobs)
	}

	h.json("DELETE", "/api/v1/jobs/"+created.ID, "", 204, nil)
	h.json("GET", "/api/v1/jobs/"+created.ID, "", 404, nil)
}

func TestUploadJob(t *testing.T) {
	h := setup(t)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("engine", "fixplan")
	_ = mw.WriteField("options", `{"use_llm":false,"goal":"run on OpenShift"}`)
	fw, _ := mw.CreateFormFile("file", "../../app.log")
	_, _ = fw.Write([]byte("ERROR: connection refused"))
	_ = mw.Close()
	resp, b := h.do("POST", "/api/v1/jobs", &body, map[string]string{"Content-Type": mw.FormDataContentType()})
	if resp.StatusCode != 201 {
		t.Fatalf("upload: %d %s", resp.StatusCode, b)
	}
	var j job
	_ = json.Unmarshal(b, &j)
	h.wait(j.ID, "done")
	if _, err := os.Stat(filepath.Join(h.app.Store.WorkDir(j.ID), "upload", "app.log")); err != nil {
		t.Fatalf("upload not stored under a safe name: %v", err)
	}
}

func TestUploadTooLarge(t *testing.T) {
	h := setup(t)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("engine", "fixplan")
	fw, _ := mw.CreateFormFile("file", "big.log")
	_, _ = fw.Write(bytes.Repeat([]byte("x"), 3<<20)) // limit is 1 MB in this test
	_ = mw.Close()
	resp, b := h.do("POST", "/api/v1/jobs", &body, map[string]string{"Content-Type": mw.FormDataContentType(), "Accept-Language": "nl"})
	if resp.StatusCode != 413 || !strings.Contains(string(b), "te groot") {
		t.Fatalf("want 413 in Dutch, got %d %s", resp.StatusCode, b)
	}
}

func TestValidation(t *testing.T) {
	h := setup(t)
	cases := []struct {
		body string
		want int
	}{
		{`{"engine":"nope","input":{"kind":"none"}}`, 400},
		{`{"engine":"ansible","input":{"kind":"question","text":"hi"}}`, 400},
		{`{"engine":"ansible","input":{"kind":"git","url":"http://insecure/x"}}`, 400},
		{`{"engine":"ansible","input":{"kind":"git","url":"https://github.com/a/b","ref":"--upload-pack=x"}}`, 400},
		{`{"engine":"ansible","input":{"kind":"path","path":"/etc"}}`, 400},
		{`{"engine":"ansible","input":{"kind":"path","path":"infra"},"options":{"use_llm":"yes"}}`, 400},
		{`{"engine":"labscout","input":{"kind":"networks","networks":["192.168.1.0/24"]}}`, 409},
		{`{"engine":"greenlight","input":{"kind":"pr","forge":"github","repo":"x","number":1}}`, 400},
		{`{"engine":"pentest","input":{"kind":"scope","text":"targets: [x]"},"options":{"mode":"run"}}`, 403},
		{`{"engine":"lorekeeper","input":{"kind":"question","text":"   "}}`, 400},
		{`{"engine":"ansible","input":{"kind":"path","path":"infra"},"unknown":1}`, 400},
		{`not json`, 400},
	}
	for _, c := range cases {
		resp, b := h.do("POST", "/api/v1/jobs", strings.NewReader(c.body), nil)
		if resp.StatusCode != c.want {
			t.Errorf("%s: status %d, want %d: %s", c.body, resp.StatusCode, c.want, b)
		}
		var e struct{ Error, Code string }
		if json.Unmarshal(b, &e) != nil || e.Error == "" || !strings.HasPrefix(e.Code, "errors.") {
			t.Errorf("%s: error body %s", c.body, b)
		}
	}
	// pentest demo is always allowed; it runs a mock brain
	var j job
	h.json("POST", "/api/v1/jobs", `{"engine":"pentest","input":{"kind":"none"},"options":{"mode":"demo"}}`, 201, &j)
}

func TestPentestEnabled(t *testing.T) {
	h := setup(t, func(c *config.Config) { c.EnablePentest = true })
	h.json("POST", "/api/v1/jobs", `{"engine":"pentest","input":{"kind":"none"},"options":{"mode":"run"}}`, 400, nil)
	h.json("POST", "/api/v1/jobs", `{"engine":"pentest","input":{"kind":"scope","text":"targets: [192.168.1.10]"},"options":{"mode":"run"}}`, 201, nil)
}

func TestQuestionLanguage(t *testing.T) {
	h := setup(t)
	var j job
	req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/jobs", strings.NewReader(`{"engine":"lorekeeper","input":{"kind":"question","text":"Wat is MTU?"}}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Terp-Lang", "fy")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewDecoder(resp.Body).Decode(&j)
	resp.Body.Close()
	done := h.wait(j.ID, "done")
	if done.Result.Answer != "42 (fy)" {
		t.Fatalf("answer %q: the job should carry the user's language", done.Result.Answer)
	}
}

func TestCancelRunningJob(t *testing.T) {
	h := setup(t)
	var j job
	h.json("POST", "/api/v1/jobs", `{"engine":"vulnboard","input":{"kind":"none"},"options":{"demo":true}}`, 201, &j)
	h.wait(j.ID, "running")
	h.json("DELETE", "/api/v1/jobs/"+j.ID, "", 409, nil) // can't delete while running
	h.json("POST", "/api/v1/jobs/"+j.ID+"/cancel", "", 200, nil)
	h.wait(j.ID, "cancelled")
	h.json("POST", "/api/v1/jobs/"+j.ID+"/cancel", "", 409, nil)

	var stats struct {
		Jobs map[string]int `json:"jobs"`
	}
	h.json("GET", "/api/v1/stats", "", 200, &stats)
	if stats.Jobs["cancelled"] != 1 {
		t.Fatalf("stats: %+v", stats)
	}
}

func TestUnknownRoutes(t *testing.T) {
	h := setup(t)
	h.json("GET", "/api/v1/jobs/not-an-id", "", 404, nil)
	h.json("GET", "/api/v1/jobs/0123456789abcdef", "", 404, nil)
	h.json("GET", "/api/v1/nothing", "", 404, nil)
}

func TestServersEndpoint(t *testing.T) {
	ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			_, _ = w.Write([]byte(`{"models":[{"name":"qwen2.5-coder:14b"},{"name":"nomic-embed-text"}]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer ollama.Close()
	h := setup(t, func(c *config.Config) {
		c.Ollama = []config.OllamaServer{{Name: "down", URL: "http://127.0.0.1:1"}, {Name: "up", URL: ollama.URL}}
	})
	var out struct {
		Servers []struct {
			Name   string
			Up     bool
			Models []string
		}
	}
	h.json("GET", "/api/v1/servers", "", 200, &out)
	if len(out.Servers) != 2 || out.Servers[0].Up || !out.Servers[1].Up || len(out.Servers[1].Models) != 2 {
		t.Fatalf("servers: %+v", out.Servers)
	}
	// a job goes to the server that is up
	var j job
	h.json("POST", "/api/v1/jobs", `{"engine":"ansible","input":{"kind":"path","path":"infra"}}`, 201, &j)
	h.wait(j.ID, "done")
	got, _ := h.app.Store.Get(j.ID)
	if got.Server != "up" {
		t.Fatalf("job ran on %q, want the live server", got.Server)
	}
}

func TestSSOBehindTrustedProxy(t *testing.T) {
	sso := func(proxy string) func(*config.Config) {
		return func(c *config.Config) {
			c.TrustedProxies, _ = config.ParsePrefixes(proxy)
			c.SSOHeader = "X-authentik-username"
		}
	}
	// the test client connects from 127.0.0.1, so here it is the trusted proxy
	h := setup(t, sso("127.0.0.1"))
	noToken := map[string]string{"Authorization": "", "X-authentik-username": "jan"}
	if resp, b := h.do("GET", "/api/v1/jobs", nil, noToken); resp.StatusCode != http.StatusOK {
		t.Fatalf("SSO user without token: %d %s", resp.StatusCode, b)
	}
	var info struct {
		SSO  bool   `json:"sso"`
		User string `json:"user"`
	}
	_, b := h.do("GET", "/api/v1/info", nil, noToken)
	if err := json.Unmarshal(b, &info); err != nil || !info.SSO || info.User != "jan" {
		t.Fatalf("info: %s", b)
	}
	if resp, _ := h.do("GET", "/api/v1/jobs", nil, map[string]string{"Authorization": ""}); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no header and no token must be 401, got %d", resp.StatusCode)
	}

	// from a peer that is not the proxy the header counts for nothing
	other := setup(t, sso("192.168.1.10"))
	if resp, _ := other.do("GET", "/api/v1/jobs", nil, noToken); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("spoofed header from an untrusted peer: got %d", resp.StatusCode)
	}
	if resp, _ := other.do("GET", "/api/v1/jobs", nil, nil); resp.StatusCode != http.StatusOK {
		t.Fatal("the token must still work when SSO is on")
	}
}
