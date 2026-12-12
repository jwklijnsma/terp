// Package i18n holds terp's server-side translations (lang/*.json) and picks the
// language for a request: ?lang=, then the X-Terp-Lang header, then Accept-Language.
//
// Supported: English (en), Dutch (nl), West Frisian (fy), German (de), French (fr).
// A missing key falls back to Dutch for Frisian, then to English, then to the key
// itself, so a gap is visible but never breaks a response.
package i18n

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// Supported is the list of language codes, in display order.
var Supported = []string{"en", "nl", "fy", "de", "fr"}

// Names are the languages' names in their own language.
var Names = map[string]string{
	"en": "English",
	"nl": "Nederlands",
	"fy": "Frysk",
	"de": "Deutsch",
	"fr": "Français",
}

// fallback chains: Frisian readers read Dutch far better than English.
var chains = map[string][]string{
	"en": {"en"},
	"nl": {"nl", "en"},
	"fy": {"fy", "nl", "en"},
	"de": {"de", "en"},
	"fr": {"fr", "en"},
}

// Translator looks up messages.
type Translator struct {
	msgs map[string]map[string]string
	def  string
}

// Load reads <code>.json for every supported language from fsys.
func Load(fsys fs.FS, def string) (*Translator, error) {
	t := &Translator{msgs: map[string]map[string]string{}, def: Normalize(def, "en")}
	for _, code := range Supported {
		b, err := fs.ReadFile(fsys, code+".json")
		if err != nil {
			return nil, fmt.Errorf("lang/%s.json: %w", code, err)
		}
		var nested map[string]any
		if err := json.Unmarshal(b, &nested); err != nil {
			return nil, fmt.Errorf("lang/%s.json: %w", code, err)
		}
		flat := map[string]string{}
		flatten("", nested, flat)
		t.msgs[code] = flat
	}
	return t, nil
}

func flatten(prefix string, in map[string]any, out map[string]string) {
	for k, v := range in {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch x := v.(type) {
		case string:
			out[key] = x
		case map[string]any:
			flatten(key, x, out)
		}
	}
}

// T translates key into lang. Placeholders are written :name and filled from args
// given as name, value pairs: T("nl", "errors.too_large", "max", "200").
func (t *Translator) T(lang, key string, args ...string) string {
	msg := key
	for _, code := range chains[Normalize(lang, t.def)] {
		if m, ok := t.msgs[code][key]; ok {
			msg = m
			break
		}
	}
	for i := 0; i+1 < len(args); i += 2 {
		msg = strings.ReplaceAll(msg, ":"+args[i], args[i+1])
	}
	return msg
}

// Keys returns the sorted keys of one language, for parity checks.
func (t *Translator) Keys(lang string) []string {
	keys := make([]string, 0, len(t.msgs[lang]))
	for k := range t.msgs[lang] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Missing lists keys that English has and lang does not.
func (t *Translator) Missing(lang string) []string {
	var miss []string
	for _, k := range t.Keys("en") {
		if _, ok := t.msgs[lang][k]; !ok {
			miss = append(miss, k)
		}
	}
	return miss
}

// Normalize maps "nl-NL", "FY", "de_CH" to a supported code, or def.
func Normalize(lang, def string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	l, _, _ = strings.Cut(l, "-")
	l, _, _ = strings.Cut(l, "_")
	if l == "fry" { // ISO 639-2/3 for West Frisian
		l = "fy"
	}
	if _, ok := chains[l]; ok {
		return l
	}
	if def == "" {
		return "en"
	}
	return def
}

// FromRequest picks the language for r.
func (t *Translator) FromRequest(r *http.Request) string {
	if q := r.URL.Query().Get("lang"); q != "" {
		return Normalize(q, t.def)
	}
	if h := r.Header.Get("X-Terp-Lang"); h != "" {
		return Normalize(h, t.def)
	}
	return t.fromAcceptLanguage(r.Header.Get("Accept-Language"))
}

func (t *Translator) fromAcceptLanguage(h string) string {
	best, bestQ := t.def, -1.0
	for _, part := range strings.Split(h, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if tag == "" || tag == "*" {
			continue
		}
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				q = f
			}
		}
		code := Normalize(tag, "")
		if code == "" || (code == "en" && !strings.HasPrefix(strings.ToLower(tag), "en")) {
			continue // unsupported language
		}
		if q > bestQ {
			best, bestQ = code, q
		}
	}
	return best
}
