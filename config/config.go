// Package config reads terp's settings from the environment (TERP_*), Laravel-style:
// one place, typed values, sane defaults. Nothing else in terp reads os.Getenv.
package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// OllamaServer is one named Ollama endpoint, e.g. v620=http://192.168.1.20:11434.
type OllamaServer struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Config is the whole application configuration.
type Config struct {
	Addr          string         // listen address, e.g. :8080
	DataDir       string         // jobs, uploads, logs
	ReposDir      string         // read-only root for "local path" jobs; empty = disabled
	Token         string         // API bearer token; required unless AuthDisabled
	AuthDisabled  bool           // TERP_AUTH=none, for local development only
	Workers       int            // jobs that run at the same time
	JobTimeout    time.Duration  // hard limit per job
	KeepDays      int            // finished jobs older than this are deleted; 0 = keep
	MaxUploadMB   int64          // upload size limit
	Python        string         // interpreter that runs the engines
	Ollama        []OllamaServer // in order of preference
	Model         string         // default model; empty = each engine's own default
	EnablePentest bool           // PenLocal-lite runs against real targets
	DefaultLang   string         // UI/API fallback language
	Version       string

	// Single sign-on behind a reverse proxy with forward auth (authentik, Authelia,
	// oauth2-proxy). Only requests whose TCP peer is in TrustedProxies may carry
	// SSOHeader; for anyone else the header is ignored and the token is still needed.
	TrustedProxies []netip.Prefix // TERP_TRUSTED_PROXIES: IPs or CIDRs, comma separated
	SSOHeader      string         // TERP_SSO_HEADER, default X-authentik-username

	// APIAllowedIPs limits where the API token works (TERP_API_ALLOWED_IPS: IPs or CIDRs, comma
	// separated; empty = anywhere). A request signed in by SSO is not checked. TrustProxy
	// (TERP_TRUST_PROXY=1) takes the client address from the last X-Forwarded-For entry, the one
	// the reverse proxy added; set it only when every request passes through such a proxy.
	APIAllowedIPs []netip.Prefix
	TrustProxy    bool
}

// Load reads the environment. It returns an error for values that are set but invalid,
// so a typo fails at start-up instead of halfway through a job.
func Load(version string) (*Config, error) {
	c := &Config{
		Addr:          env("TERP_ADDR", ":8080"),
		DataDir:       env("TERP_DATA_DIR", "./storage"),
		ReposDir:      env("TERP_REPOS_DIR", ""),
		Token:         os.Getenv("TERP_TOKEN"),
		AuthDisabled:  strings.EqualFold(os.Getenv("TERP_AUTH"), "none"),
		Python:        env("TERP_PYTHON", "python3"),
		Model:         os.Getenv("TERP_MODEL"),
		EnablePentest: truthy(os.Getenv("TERP_ENABLE_PENTEST")),
		DefaultLang:   env("TERP_LANG", "en"),
		Version:       version,
	}
	var err error
	if c.Workers, err = intEnv("TERP_WORKERS", 2, 1, 64); err != nil {
		return nil, err
	}
	if c.KeepDays, err = intEnv("TERP_KEEP_DAYS", 30, 0, 3650); err != nil {
		return nil, err
	}
	mb, err := intEnv("TERP_MAX_UPLOAD_MB", 200, 1, 10240)
	if err != nil {
		return nil, err
	}
	c.MaxUploadMB = int64(mb)
	if c.JobTimeout, err = durEnv("TERP_JOB_TIMEOUT", 2*time.Hour); err != nil {
		return nil, err
	}
	if c.Ollama, err = ParseServers(env("TERP_OLLAMA_SERVERS", env("OLLAMA_HOST", "http://127.0.0.1:11434"))); err != nil {
		return nil, err
	}
	if c.TrustedProxies, err = ParsePrefixes(env("TERP_TRUSTED_PROXIES", "")); err != nil {
		return nil, err
	}
	if c.APIAllowedIPs, err = parsePrefixes("TERP_API_ALLOWED_IPS", env("TERP_API_ALLOWED_IPS", "")); err != nil {
		return nil, err
	}
	c.TrustProxy = truthy(os.Getenv("TERP_TRUST_PROXY"))
	c.SSOHeader = env("TERP_SSO_HEADER", "")
	switch {
	case c.SSOHeader != "" && len(c.TrustedProxies) == 0:
		return nil, fmt.Errorf("TERP_SSO_HEADER needs TERP_TRUSTED_PROXIES: without it anyone could send the header")
	case c.SSOHeader == "" && len(c.TrustedProxies) > 0:
		c.SSOHeader = "X-authentik-username"
	}
	if c.DataDir, err = filepath.Abs(c.DataDir); err != nil {
		return nil, err
	}
	if c.ReposDir != "" {
		if c.ReposDir, err = filepath.Abs(c.ReposDir); err != nil {
			return nil, err
		}
	}
	if !c.AuthDisabled && len(c.Token) < 16 {
		return nil, fmt.Errorf("TERP_TOKEN must be at least 16 characters (or set TERP_AUTH=none for local development)")
	}
	return c, nil
}

// ParseServers reads "name=url,name=url" or a bare "url" (named "default").
func ParseServers(s string) ([]OllamaServer, error) {
	var out []OllamaServer
	seen := map[string]bool{}
	for i, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, raw, ok := strings.Cut(part, "=")
		if !ok {
			raw, name = part, "default"
			if i > 0 {
				name = fmt.Sprintf("server%d", i+1)
			}
		}
		name, raw = strings.TrimSpace(name), strings.TrimRight(strings.TrimSpace(raw), "/")
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("ollama server %q: %q is not an http(s) URL", name, raw)
		}
		if seen[name] {
			return nil, fmt.Errorf("ollama server name %q is used twice", name)
		}
		seen[name] = true
		out = append(out, OllamaServer{Name: name, URL: raw})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no Ollama server configured (TERP_OLLAMA_SERVERS)")
	}
	return out, nil
}

// SSOEnabled reports whether a trusted proxy may sign users in with SSOHeader.
func (c *Config) SSOEnabled() bool { return c.SSOHeader != "" && len(c.TrustedProxies) > 0 }

// ParsePrefixes reads "10.0.0.5, 192.168.1.0/24, ::1" (bare IPs become /32 or /128).
func ParsePrefixes(s string) ([]netip.Prefix, error) { return parsePrefixes("TERP_TRUSTED_PROXIES", s) }

func parsePrefixes(name, s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "/") {
			p, err := netip.ParsePrefix(part)
			if err != nil {
				return nil, fmt.Errorf("%s: %q is not an IP or CIDR", name, part)
			}
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("%s: %q is not an IP or CIDR", name, part)
		}
		a = a.Unmap()
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func intEnv(key string, def, lo, hi int) (int, error) {
	v := env(key, "")
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s=%q: want a whole number from %d to %d", key, v, lo, hi)
	}
	return n, nil
}

func durEnv(key string, def time.Duration) (time.Duration, error) {
	v := env(key, "")
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < time.Minute {
		return 0, fmt.Errorf("%s=%q: want a duration of at least 1m, e.g. 90m or 2h", key, v)
	}
	return d, nil
}
