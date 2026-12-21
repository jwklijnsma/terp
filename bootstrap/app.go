// Package bootstrap wires terp together: config, translations, store, queue,
// Ollama pool, controllers and routes. main.go and the tests both start here.
package bootstrap

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/jwklijnsma/terp/app/engines"
	"github.com/jwklijnsma/terp/app/http/controllers"
	"github.com/jwklijnsma/terp/app/http/middleware"
	"github.com/jwklijnsma/terp/app/i18n"
	"github.com/jwklijnsma/terp/app/inputs"
	"github.com/jwklijnsma/terp/app/jobs"
	"github.com/jwklijnsma/terp/app/ollama"
	"github.com/jwklijnsma/terp/config"
	"github.com/jwklijnsma/terp/lang"
	"github.com/jwklijnsma/terp/routes"
)

// App is a configured terp instance.
type App struct {
	Config  *config.Config
	Log     *slog.Logger
	Lang    *i18n.Translator
	Store   *jobs.Store
	Queue   *jobs.Queue
	Servers *ollama.Pool
	Runner  *engines.Runner
	Handler http.Handler

	requeue []string

	statusMu  sync.Mutex
	status    map[string]string
	statusAt  time.Time
	statusTTL time.Duration
}

// Options let tests swap parts.
type Options struct {
	Web      fs.FS         // built UI; nil = API only
	Executor jobs.Executor // nil = run the Python adapters
	Doctor   func(ctx context.Context) (map[string]string, error)
}

// New builds the app; call Start to begin processing jobs.
func New(cfg *config.Config, log *slog.Logger, o Options) (*App, error) {
	tr, err := i18n.Load(lang.FS, cfg.DefaultLang)
	if err != nil {
		return nil, err
	}
	store, requeue, err := jobs.OpenStore(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	a := &App{
		Config: cfg, Log: log, Lang: tr, Store: store, requeue: requeue,
		Servers: ollama.NewPool(cfg.Ollama, cfg.Model, 30*time.Second),
		Runner: &engines.Runner{
			Python: cfg.Python,
			// history databases and indexes that outlive one job
			Env: []string{"TERP_STATE_DIR=" + filepath.Join(cfg.DataDir, "state")},
		},
		statusTTL: 10 * time.Minute,
	}
	exec := o.Executor
	if exec == nil {
		exec = a.Runner
	}
	doctor := o.Doctor
	if doctor == nil {
		doctor = a.Runner.DoctorCheck
	}
	a.Queue = jobs.NewQueue(store, &inputs.Preparer{ReposDir: cfg.ReposDir}, exec, a.Servers,
		jobs.QueueOptions{Workers: cfg.Workers, Timeout: cfg.JobTimeout, Logger: log})

	deps := &controllers.Deps{
		Config: cfg, Lang: tr, Store: store, Queue: a.Queue, Servers: a.Servers,
		EngineStatus: func(ctx context.Context) map[string]string { return a.engineStatus(ctx, doctor) },
	}
	mux := http.NewServeMux()
	routes.Register(mux, deps, o.Web)
	token := cfg.Token
	if cfg.AuthDisabled {
		token = ""
	}
	a.Handler = middleware.Chain(mux,
		middleware.RequestID,
		middleware.Recover(log),
		middleware.Logger(log),
		middleware.SecurityHeaders,
		middleware.SSO(cfg.TrustedProxies, cfg.SSOHeader),
		middleware.TokenIPs(cfg.APIAllowedIPs, cfg.TrustProxy, routes.Public),
		middleware.Auth(token, routes.Public, func(r *http.Request) string {
			return tr.T(tr.FromRequest(r), "errors.unauthorized")
		}),
	)
	return a, nil
}

// engineStatus caches the adapters' self-check. If the check itself fails (no
// Python, package missing), every engine is reported with that error.
func (a *App) engineStatus(ctx context.Context, doctor func(context.Context) (map[string]string, error)) map[string]string {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	if a.status != nil && time.Since(a.statusAt) < a.statusTTL {
		return a.status
	}
	st, err := doctor(ctx)
	if err != nil {
		a.Log.Warn("engine self-check failed", "err", err)
		st = map[string]string{}
		for _, e := range engines.All() {
			st[e.ID] = "engine runtime not available: " + err.Error()
		}
	}
	a.status, a.statusAt = st, time.Now()
	return st
}

// Start begins processing jobs, including the ones left queued by a previous run.
func (a *App) Start() {
	a.Queue.Start(a.requeue)
	a.requeue = nil
}

// Prune deletes old finished jobs, if TERP_KEEP_DAYS is set.
func (a *App) Prune() int {
	if a.Config.KeepDays == 0 {
		return 0
	}
	n := a.Store.Prune(time.Now().Add(-time.Duration(a.Config.KeepDays) * 24 * time.Hour))
	if n > 0 {
		a.Log.Info("pruned old jobs", "count", n)
	}
	return n
}

// Serve runs the HTTP server until ctx ends, then shuts down cleanly: stop taking
// requests, give running jobs a grace period, then cancel them.
func (a *App) Serve(ctx context.Context) error {
	srv := &http.Server{
		Addr:              a.Config.Addr,
		Handler:           a.Handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		// No WriteTimeout: large report downloads and slow uploads are normal here.
	}
	a.Start()
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		a.Prune()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				a.Prune()
			}
		}
	}()

	errc := make(chan error, 1)
	go func() {
		a.Log.Info("terp listening", "addr", a.Config.Addr, "version", a.Config.Version,
			"workers", a.Config.Workers, "auth", !a.Config.AuthDisabled)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}
	a.Log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(sctx)
	a.Queue.Shutdown(20 * time.Second)
	return nil
}
