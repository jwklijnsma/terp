package controllers

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/jwklijnsma/terp/app/engines"
	"github.com/jwklijnsma/terp/app/http/middleware"
	"github.com/jwklijnsma/terp/app/i18n"
)

// Healthz is the liveness probe: the process answers.
func (d *Deps) Healthz(w http.ResponseWriter, r *http.Request) {
	middleware.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Readyz is the readiness probe: the data folder is writable.
func (d *Deps) Readyz(w http.ResponseWriter, r *http.Request) {
	f, err := os.CreateTemp(filepath.Join(d.Config.DataDir, "jobs"), ".ready-*")
	if err != nil {
		middleware.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "data folder not writable"})
		return
	}
	f.Close()
	os.Remove(f.Name())
	middleware.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

type language struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// Info is public: what the UI needs before login.
func (d *Deps) Info(w http.ResponseWriter, r *http.Request) {
	langs := make([]language, 0, len(i18n.Supported))
	for _, c := range i18n.Supported {
		langs = append(langs, language{Code: c, Name: i18n.Names[c]})
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"name":          "terp",
		"version":       d.Config.Version,
		"auth":          !d.Config.AuthDisabled,
		"sso":           d.Config.SSOEnabled(),
		"user":          middleware.SSOUser(r.Context()),
		"languages":     langs,
		"default_lang":  d.Lang.FromRequest(r),
		"max_upload_mb": d.Config.MaxUploadMB,
	})
}

// Stats counts jobs per status and shows the queue.
func (d *Deps) Stats(w http.ResponseWriter, r *http.Request) {
	counts := map[string]int{}
	for _, j := range d.Store.List("", "", 0) {
		counts[j.Status]++
	}
	queued, running := d.Queue.Stats()
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"jobs":    counts,
		"queue":   map[string]int{"waiting": queued, "running": running, "workers": d.Config.Workers},
		"version": d.Config.Version,
	})
}

// Servers lists the Ollama servers and their models.
func (d *Deps) ListServers(w http.ResponseWriter, r *http.Request) {
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"servers": d.Servers.Statuses(r.Context())})
}

type optionView struct {
	engines.Option
	Label string `json:"label"`
}

type engineView struct {
	engines.Engine
	Title       string       `json:"title"`
	Description string       `json:"description"`
	AreaTitle   string       `json:"area_title"`
	Options     []optionView `json:"options"`
	Enabled     bool         `json:"enabled"`
	Reason      string       `json:"reason,omitempty"`
}

// Engines lists every engine with translated texts and whether it can run here.
func (d *Deps) Engines(w http.ResponseWriter, r *http.Request) {
	lang := d.Lang.FromRequest(r)
	status := map[string]string{}
	if d.EngineStatus != nil {
		status = d.EngineStatus(r.Context())
	}
	out := []engineView{}
	for _, e := range engines.All() {
		v := engineView{
			Engine:      e,
			Title:       d.Lang.T(lang, "engines."+e.ID+".title"),
			Description: d.Lang.T(lang, "engines."+e.ID+".description"),
			AreaTitle:   d.Lang.T(lang, "areas."+e.Area),
			Options:     []optionView{},
			Enabled:     true,
		}
		for _, o := range e.Options {
			v.Options = append(v.Options, optionView{Option: o, Label: d.Lang.T(lang, "options."+o.Name)})
		}
		if s, ok := status[e.ID]; ok && s != "ok" {
			v.Enabled, v.Reason = false, s
		}
		out = append(out, v)
	}
	areas := []map[string]string{}
	for _, a := range engines.Areas {
		areas = append(areas, map[string]string{
			"id": a, "title": d.Lang.T(lang, "areas."+a), "description": d.Lang.T(lang, "areas."+a+"_description"),
		})
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"engines":         out,
		"areas":           areas,
		"pentest_enabled": d.Config.EnablePentest,
		"paths_enabled":   d.Config.ReposDir != "",
	})
}
