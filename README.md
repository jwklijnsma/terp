# terp — one local-AI platform for your infrastructure

[![ci](https://github.com/jwklijnsma/terp/actions/workflows/ci.yml/badge.svg)](https://github.com/jwklijnsma/terp/actions/workflows/ci.yml)
[![docker](https://github.com/jwklijnsma/terp/actions/workflows/docker.yml/badge.svg)](https://github.com/jwklijnsma/terp/actions/workflows/docker.yml)
[![Docs](https://github.com/jwklijnsma/terp/actions/workflows/docs.yml/badge.svg)](https://jwklijnsma.github.io/terp/)
[![Release](https://img.shields.io/github/v/release/jwklijnsma/terp?sort=semver)](https://github.com/jwklijnsma/terp/releases)

**Review, fix, document, secure and discover** — with your own Ollama models, in one
web UI, one API and one container. In **English, Nederlands, Frysk, Deutsch and
Français**.

A *terp* is the raised mound Frisians built so everything stayed safe and dry in one
place. This one holds nine tools:

| Area | Engine | From |
|---|---|---|
| Review | Ansible review · Helm review · BIO2 compliance | ansreview · helmreview · Test-bio-pipeline-check |
| Fix | Fix plan · Green light for a PR | fixplan · greenlight |
| Docs & knowledge | Documentation · Ask the knowledge base | docpipe · lorekeeper |
| Security | Vulnerability board · Pentest | vulnboard · PenLocal-lite |
| Discover | Network discovery | labscout |

📖 **Documentation: <https://jwklijnsma.github.io/terp/>**

![terp](docs/assets/dashboard.png)

## Quick start

```bash
docker run -d --name terp -p 127.0.0.1:8080:8080 \
  -e TERP_TOKEN="$(openssl rand -hex 24)" \
  -e TERP_OLLAMA_SERVERS="gpu-a=http://192.168.1.20:11434" \
  -v terp-data:/data -v ~/git:/repos:ro \
  ghcr.io/jwklijnsma/terp:latest
```

Open <http://127.0.0.1:8080>, sign in with the token, pick an engine.

## How it is built

```
browser / API ─► Go core (UI, API, auth, queue, inputs, Ollama choice)
                     │  python -m terp_engines <engine>   (JSON in, JSON out)
                     ▼
     ansreview · helmreview · BIO · fixplan · greenlight · docpipe
     lorekeeper · vulnboard · PenLocal-lite · labscout ─► your Ollama servers
```

- **Go core** in a Laravel-style layout (`app/`, `config/`, `routes/`, `lang/`,
  `bootstrap/`, an artisan-like CLI), standard library only.
- **Engines**: the original, tested Python tools, pinned per commit, behind small
  adapters that turn every report into one format.
- **Web UI**: React, embedded in the binary.
- **Sign-in**: a token, or single sign-on through a trusted reverse proxy with forward
  auth (authentik and friends), see the configuration docs.
- **Stable**: jobs survive restarts, cancels stop whole process trees, panics are
  contained, uploads are unpacked safely, and every part has tests.

## Development

```bash
make install   # venv with the engines + npm ci
make test      # Go, Python and web tests
make serve     # http://127.0.0.1:8080 without login
```

MIT licensed.
