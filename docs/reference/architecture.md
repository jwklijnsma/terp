# How it works

terp is a Go core with a Laravel-style layout, and the original Python tools as
engines behind a small adapter.

```text
main.go               → app/console (serve, engines, doctor, lang:check, version)
bootstrap/app.go      wires config, translations, store, queue, routes
config/               TERP_* environment, validated at start-up
routes/api.go         URL → controller
app/http/controllers  engines, jobs, servers, info
app/http/middleware   request id, logging, panic recovery, security headers, auth
app/jobs              job store (one JSON file per job, atomic writes) and the queue
app/inputs            upload unpacking, git clone, path resolution, validation
app/engines           engine registry and the runner
app/ollama            server health and selection
app/i18n + lang/      server translations (en, nl, fy, de, fr)
public/dist           the built web UI, embedded in the binary
web/                  the React UI source
engines/              the Python adapters (terp_engines) and their tests
```

## A job, step by step

```mermaid
sequenceDiagram
  participant UI
  participant API as Go core
  participant W as worker
  participant A as terp_engines
  participant T as tool (e.g. helmreview)
  UI->>API: POST /api/v1/jobs
  API->>API: validate input + options, save job (queued)
  API-->>UI: 201 + job id
  W->>W: pick Ollama server, mark running
  W->>W: unpack / clone / resolve path
  W->>A: python -m terp_engines helm (job JSON on stdin)
  A->>T: helmreview scan ... -f json
  T-->>A: report.json
  A-->>W: one JSON result line
  W->>W: normalise, save (done / failed)
  UI->>API: GET /api/v1/jobs/{id} (polls)
```

## Stability

- **Restarts**: queued jobs are picked up again; a job that was running is marked
  failed with "interrupted", never left hanging.
- **Atomic state**: every job file is written to a temp file and renamed.
- **Process groups**: cancel and timeout stop the tool and everything it started
  (ansible-lint, helm, nmap), not only the Python parent.
- **Panics** in a job or a request are caught; the worker and the server keep going.
- **Graceful shutdown** on SIGTERM: stop taking requests, give running jobs 20
  seconds, then cancel them.
- **Retention**: finished jobs older than `TERP_KEEP_DAYS` are removed hourly.

## Why Go plus Python

The nine tools are about 53,000 lines of tested Python. Rewriting them before terp
does anything useful would take months and bring new bugs. The Go core gives one
binary, one UI and one API now; engines can move to Go one at a time where it pays
off (the rule-based checks first).
