// Package controllers holds terp's HTTP handlers, one file per resource.
package controllers

import (
	"context"
	"net/http"

	"github.com/jwklijnsma/terp/app/http/middleware"
	"github.com/jwklijnsma/terp/app/i18n"
	"github.com/jwklijnsma/terp/app/jobs"
	"github.com/jwklijnsma/terp/app/ollama"
	"github.com/jwklijnsma/terp/config"
)

// Deps are the services the controllers use.
type Deps struct {
	Config  *config.Config
	Lang    *i18n.Translator
	Store   *jobs.Store
	Queue   *jobs.Queue
	Servers *ollama.Pool
	// EngineStatus says, per engine id, "ok" or why it can't run here
	// (missing tool). Filled at start-up by `terp_engines --doctor`.
	EngineStatus func(ctx context.Context) map[string]string
}

// fail writes a translated error.
func (d *Deps) fail(w http.ResponseWriter, r *http.Request, status int, key string, args ...string) {
	middleware.WriteError(w, status, key, d.Lang.T(d.Lang.FromRequest(r), key, args...))
}
