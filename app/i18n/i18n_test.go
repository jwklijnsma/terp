package i18n

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jwklijnsma/terp/lang"
)

func load(t *testing.T) *Translator {
	t.Helper()
	tr, err := Load(lang.FS, "en")
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

// Every language must have every key English has, and no extra ones: a missing
// translation should fail CI, not show up as a raw key in someone's browser.
func TestAllLanguagesComplete(t *testing.T) {
	tr := load(t)
	en := tr.Keys("en")
	if len(en) < 50 {
		t.Fatalf("suspiciously few keys: %d", len(en))
	}
	for _, code := range Supported {
		if miss := tr.Missing(code); len(miss) > 0 {
			t.Errorf("%s misses %v", code, miss)
		}
		if got := len(tr.Keys(code)); got != len(en) {
			t.Errorf("%s has %d keys, en has %d", code, got, len(en))
		}
	}
}

// Placeholders must survive translation.
func TestPlaceholdersKept(t *testing.T) {
	tr := load(t)
	for _, k := range tr.Keys("en") {
		en := tr.msgs["en"][k]
		for _, ph := range []string{":detail", ":engine", ":reason", ":kind", ":max"} {
			if !strings.Contains(en, ph) {
				continue
			}
			for _, code := range Supported {
				if !strings.Contains(tr.msgs[code][k], ph) {
					t.Errorf("%s %s lost placeholder %s", code, k, ph)
				}
			}
		}
	}
}

func TestTranslateWithArgsAndFallback(t *testing.T) {
	tr := load(t)
	if got := tr.T("de", "errors.too_large", "max", "200"); !strings.Contains(got, "200 MB") {
		t.Errorf("de too_large: %q", got)
	}
	if got := tr.T("fy", "status.running"); got != "Dwaande" {
		t.Errorf("fy status.running = %q", got)
	}
	if got := tr.T("xx", "status.done"); got != "Done" {
		t.Errorf("unknown language should fall back to English, got %q", got)
	}
	if got := tr.T("nl", "no.such.key"); got != "no.such.key" {
		t.Errorf("missing key should return the key, got %q", got)
	}
	// Frisian falls back to Dutch before English.
	tr.msgs["nl"]["only.nl"] = "alleen nl"
	if got := tr.T("fy", "only.nl"); got != "alleen nl" {
		t.Errorf("fy should fall back to nl, got %q", got)
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"nl-NL": "nl", "FY": "fy", "fy_NL": "fy", "fry": "fy", "de-CH": "de",
		"fr-BE": "fr", "en-GB": "en", "es": "en", "": "en",
	}
	for in, want := range cases {
		if got := Normalize(in, "en"); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFromRequest(t *testing.T) {
	tr := load(t)
	cases := []struct{ query, header, accept, want string }{
		{"fr", "de", "nl", "fr"},
		{"", "de", "nl", "de"},
		{"", "", "es-ES,es;q=0.9,fy;q=0.8,nl;q=0.7", "fy"},
		{"", "", "fr-CH, fr;q=0.9, en;q=0.8", "fr"},
		{"", "", "es, it", "en"},
		{"", "", "", "en"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/api/v1/info?lang="+c.query, nil)
		if c.header != "" {
			r.Header.Set("X-Terp-Lang", c.header)
		}
		r.Header.Set("Accept-Language", c.accept)
		if got := tr.FromRequest(r); got != c.want {
			t.Errorf("query=%q header=%q accept=%q: got %q want %q", c.query, c.header, c.accept, got, c.want)
		}
	}
}
