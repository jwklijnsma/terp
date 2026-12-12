package config

import (
	"strings"
	"testing"
	"time"
)

func TestParseServers(t *testing.T) {
	got, err := ParseServers("v620=http://192.168.1.20:11434, nvidia=http://192.168.1.21:11434/")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "v620" || got[1].URL != "http://192.168.1.21:11434" {
		t.Fatalf("unexpected servers: %+v", got)
	}

	bare, err := ParseServers("http://localhost:11434")
	if err != nil || bare[0].Name != "default" {
		t.Fatalf("bare URL: %+v %v", bare, err)
	}

	for _, bad := range []string{"", "x=ftp://h", "a=http://h,a=http://g", "a=notaurl"} {
		if _, err := ParseServers(bad); err == nil {
			t.Errorf("ParseServers(%q) should fail", bad)
		}
	}
}

func TestLoadDefaultsAndValidation(t *testing.T) {
	t.Setenv("TERP_TOKEN", "a-token-that-is-long-enough")
	t.Setenv("TERP_DATA_DIR", t.TempDir())
	t.Setenv("TERP_OLLAMA_SERVERS", "http://127.0.0.1:11434")
	c, err := Load("1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if c.Workers != 2 || c.JobTimeout != 2*time.Hour || c.MaxUploadMB != 200 || c.EnablePentest {
		t.Fatalf("defaults: %+v", c)
	}

	t.Setenv("TERP_WORKERS", "0")
	if _, err := Load("x"); err == nil || !strings.Contains(err.Error(), "TERP_WORKERS") {
		t.Fatalf("want TERP_WORKERS error, got %v", err)
	}
	t.Setenv("TERP_WORKERS", "3")
	t.Setenv("TERP_JOB_TIMEOUT", "5s")
	if _, err := Load("x"); err == nil {
		t.Fatal("a timeout under a minute should fail")
	}
	t.Setenv("TERP_JOB_TIMEOUT", "90m")

	t.Setenv("TERP_TOKEN", "short")
	if _, err := Load("x"); err == nil {
		t.Fatal("a short token should fail")
	}
	t.Setenv("TERP_AUTH", "none")
	if c, err := Load("x"); err != nil || !c.AuthDisabled {
		t.Fatalf("TERP_AUTH=none: %v", err)
	}
	t.Setenv("TERP_ENABLE_PENTEST", "yes")
	if c, _ := Load("x"); !c.EnablePentest {
		t.Fatal("TERP_ENABLE_PENTEST=yes should enable it")
	}
}

func TestSSOConfig(t *testing.T) {
	t.Setenv("TERP_TOKEN", "a-token-that-is-long-enough")
	t.Setenv("TERP_DATA_DIR", t.TempDir())
	t.Setenv("TERP_OLLAMA_SERVERS", "http://127.0.0.1:11434")
	if c, err := Load("x"); err != nil || c.SSOEnabled() {
		t.Fatalf("SSO should be off by default: %v", err)
	}

	t.Setenv("TERP_SSO_HEADER", "X-Remote-User")
	if _, err := Load("x"); err == nil || !strings.Contains(err.Error(), "TERP_TRUSTED_PROXIES") {
		t.Fatalf("a header without trusted proxies must fail, got %v", err)
	}
	t.Setenv("TERP_SSO_HEADER", "")

	t.Setenv("TERP_TRUSTED_PROXIES", "192.168.1.10, 10.9.0.0/16")
	c, err := Load("x")
	if err != nil {
		t.Fatal(err)
	}
	if !c.SSOEnabled() || c.SSOHeader != "X-authentik-username" || len(c.TrustedProxies) != 2 {
		t.Fatalf("SSO config: %+v", c)
	}

	t.Setenv("TERP_TRUSTED_PROXIES", "not-an-ip")
	if _, err := Load("x"); err == nil {
		t.Fatal("a bad proxy address should fail")
	}
}

func TestParsePrefixes(t *testing.T) {
	ps, err := ParsePrefixes("192.168.1.10,::ffff:192.168.1.11,fd00::/8, ")
	if err != nil || len(ps) != 3 {
		t.Fatalf("got %v %v", ps, err)
	}
	if ps[0].Bits() != 32 || ps[1].Bits() != 32 || ps[2].Bits() != 8 {
		t.Fatalf("bits: %v", ps)
	}
}
