// Package console is terp's command line, in the spirit of Laravel's artisan:
//
//	terp serve        start the web UI, API and workers (default)
//	terp engines      list the engines and whether they can run here
//	terp doctor       check the engines and the Ollama servers
//	terp lang:check   report missing translations
//	terp version      print the version
package console

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/jwklijnsma/terp/app/engines"
	"github.com/jwklijnsma/terp/app/i18n"
	"github.com/jwklijnsma/terp/app/ollama"
	"github.com/jwklijnsma/terp/bootstrap"
	"github.com/jwklijnsma/terp/config"
	"github.com/jwklijnsma/terp/lang"
	"github.com/jwklijnsma/terp/public"
)

const usage = `terp - review, fix, document, secure and discover, on your own hardware

Usage:
  terp [command]

Commands:
  serve        start the web UI, API and workers (default)
  engines      list the engines and whether they can run here
  doctor       check the engines and the Ollama servers
  lang:check   report missing translations
  version      print the version
  help         show this help

Settings come from TERP_* environment variables; see the docs.
`

// Run executes one command and returns the exit code.
func Run(args []string, version string, stdout, stderr io.Writer) int {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, "terp", version)
		return 0
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return 0
	case "lang:check":
		return langCheck(stdout, stderr)
	case "serve", "engines", "doctor":
	default:
		fmt.Fprintf(stderr, "terp: unknown command %q\n\n%s", cmd, usage)
		return 2
	}

	cfg, err := config.Load(version)
	if err != nil && cmd != "serve" {
		// engines/doctor don't need a token; load the rest with auth off.
		os.Setenv("TERP_AUTH", "none")
		cfg, err = config.Load(version)
	}
	if err != nil {
		fmt.Fprintln(stderr, "terp:", err)
		return 2
	}
	log := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	switch cmd {
	case "engines":
		return listEngines(cfg, stdout)
	case "doctor":
		return doctor(cfg, stdout)
	}

	app, err := bootstrap.New(cfg, log, bootstrap.Options{Web: public.FS()})
	if err != nil {
		fmt.Fprintln(stderr, "terp:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Serve(ctx); err != nil {
		log.Error("server stopped", "err", err)
		return 1
	}
	return 0
}

func listEngines(cfg *config.Config, out io.Writer) int {
	r := &engines.Runner{Python: cfg.Python}
	st, err := r.DoctorCheck(context.Background())
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ENGINE\tAREA\tTOOL\tINPUTS\tSTATUS")
	for _, e := range engines.All() {
		s := "unknown"
		if err != nil {
			s = "runtime missing"
		} else if v, ok := st[e.ID]; ok {
			s = v
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", e.ID, e.Area, e.Tool, strings.Join(e.Inputs, ","), s)
	}
	tw.Flush()
	if err != nil {
		fmt.Fprintln(out, "\nengine runtime:", err)
		return 1
	}
	return 0
}

func doctor(cfg *config.Config, out io.Writer) int {
	code := listEngines(cfg, out)
	fmt.Fprintln(out)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool := ollama.NewPool(cfg.Ollama, cfg.Model, 0)
	up := 0
	for _, s := range pool.Statuses(ctx) {
		if s.Up {
			up++
			fmt.Fprintf(out, "ollama %-10s %s  up, %d models\n", s.Name, s.URL, len(s.Models))
		} else {
			fmt.Fprintf(out, "ollama %-10s %s  DOWN: %s\n", s.Name, s.URL, s.Error)
		}
	}
	if up == 0 {
		fmt.Fprintln(out, "\nNo Ollama server answers: engines run their rule-based checks only.")
		code = 1
	}
	return code
}

func langCheck(out, errw io.Writer) int {
	tr, err := i18n.Load(lang.FS, "en")
	if err != nil {
		fmt.Fprintln(errw, "terp:", err)
		return 1
	}
	missing := 0
	codes := append([]string(nil), i18n.Supported...)
	sort.Strings(codes)
	for _, c := range codes {
		m := tr.Missing(c)
		missing += len(m)
		status := "complete"
		if len(m) > 0 {
			status = fmt.Sprintf("%d missing: %s", len(m), strings.Join(m, ", "))
		}
		fmt.Fprintf(out, "%-3s %-11s %s\n", c, i18n.Names[c], status)
	}
	if missing > 0 {
		return 1
	}
	return 0
}
