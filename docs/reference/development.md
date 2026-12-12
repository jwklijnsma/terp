# Development

```bash
make install    # Python venv with the tools and the adapters, and npm ci
make test       # Go (race detector), Python and web tests
make web        # rebuild public/dist after changing web/ (commit the result)
make serve      # terp on :8080 with TERP_AUTH=none and ./storage
make web-dev    # Vite dev server with hot reload, next to `make serve`
make docker     # the image, as terp:dev
```

## Tests

| Part | Where | What |
|---|---|---|
| Go | `*_test.go`, `tests/feature/` | config, translations, registry, runner (incl. killing child processes), store and queue (restart, cancel, timeout, panics), input safety (zip/tar slip, bombs, symlinks), and the whole API over HTTP |
| Python | `engines/tests/` | every adapter: against the real tools offline, or against fake tools that check the command line |
| Web | `web/src/app.test.tsx` | every language complete with the same placeholders, components, helpers |
| Image | `.github/workflows/docker.yml` | runs five engines for real inside the built image |

## Adding an engine

1. Add it to `app/engines/registry.go` (area, inputs, options).
2. Add its title, description and option labels to every `lang/*.json`.
3. Write the adapter in `engines/src/terp_engines/` and register it in
   `ENGINES` and `REQUIRED`.
4. Pin the tool in `engines/requirements-tools.txt`.
5. Tests: one in `engines/tests/`, and the Go registry test lists engine ids.

## CI runners

The workflows run on GitHub's own runners (`ubuntu-latest`). To use the self-hosted
`projects` runner instead, register it for this repository and set the repository
variable `TERP_RUNNER` to `self-hosted` (Settings → Secrets and variables → Actions →
Variables). Pull requests from forks always use GitHub's runners.
