# Configuration

terp reads everything from environment variables. A value that is set but wrong
(a typo in a duration, a URL without `http://`) stops terp at start-up with a clear
message, instead of failing halfway through a job.

| Variable | Default | What it does |
|---|---|---|
| `TERP_TOKEN` | — | **Required.** API and UI token, at least 16 characters. |
| `TERP_AUTH` | — | `none` switches the login off (local development only). |
| `TERP_OLLAMA_SERVERS` | `$OLLAMA_HOST` or `http://127.0.0.1:11434` | Ollama servers in order of preference: `name=url,name=url`. |
| `TERP_MODEL` | each engine's own | Model for every engine, e.g. `qwen2.5-coder:14b`. |
| `TERP_ADDR` | `:8080` | Listen address. |
| `TERP_DATA_DIR` | `./storage` (`/data` in the image) | Jobs, uploads, reports, history. |
| `TERP_REPOS_DIR` | — (`/repos` in the image) | Root for "local path" jobs. Empty switches path input off. |
| `TERP_WORKERS` | `2` | Jobs that run at the same time. |
| `TERP_JOB_TIMEOUT` | `2h` | Hard limit per job; the whole process tree is stopped. |
| `TERP_KEEP_DAYS` | `30` | Finished jobs older than this are deleted. `0` keeps everything. |
| `TERP_MAX_UPLOAD_MB` | `200` | Upload limit. Unpacked archives are capped at 2 GiB / 50,000 files. |
| `TERP_LANG` | `en` | Fallback language when the browser asks for none of the five. |
| `TERP_ENABLE_PENTEST` | off | Allows PenLocal-lite **plan** and **run**. Demo mode always works. |
| `TERP_PYTHON` | `python3` | Interpreter with `terp_engines` installed. |
| `TERP_TRUSTED_PROXIES` | — | Reverse proxies (IPs or CIDRs, comma separated) that may sign users in with `TERP_SSO_HEADER`. Setting it turns single sign-on on. |
| `TERP_API_ALLOWED_IPS` | — | IPs or CIDRs, comma separated. When set, the API token only works from these addresses (403 elsewhere). Single sign-on sessions are not checked. |
| `TERP_TRUST_PROXY` | `0` | `1` behind a reverse proxy: the client address is the last `X-Forwarded-For` entry. |
| `TERP_SSO_HEADER` | `X-authentik-username` | Header with the signed-in user, set by the proxy's forward auth. |

## Ollama servers

```bash
TERP_OLLAMA_SERVERS="gpu-a=http://192.168.1.20:11434,gpu-b=http://192.168.1.21:11434"
```

terp checks every server (cached for 30 seconds). A job goes to the server you pick
in the form; with **Automatic** it goes to the first one that answers. When none
answers the job still runs: the reviewers then do their rule-based checks only, and
the log says so.

## Single sign-on

Put terp behind a reverse proxy with forward auth (authentik, Authelia,
oauth2-proxy) and tell terp which proxy to trust:

```bash
TERP_TRUSTED_PROXIES=192.168.1.5          # the proxy, as terp sees it connect
TERP_SSO_HEADER=X-authentik-username      # the default; X-Forwarded-User for oauth2-proxy
```

A request whose connection comes from a trusted proxy and carries the header is
signed in as that user: no token screen, and the top bar shows the name. terp checks
the connecting address itself, not `X-Forwarded-For`, and drops the header from
everyone else, so a client that talks to terp directly can't fake it. The token
keeps working for scripts and for direct access. Only publish terp's port where the
proxy is the one way in, or a client that can reach the proxy's address could
pretend to be it.

## Settings of the engines themselves

Some engines need their own configuration. terp passes the environment through, so
set these on the container:

| Engine | What it needs |
|---|---|
| greenlight | `GITHUB_TOKEN` and/or `GITLAB_TOKEN` (+ `GITLAB_URL`), or `GREENLIGHT_CONFIG` |
| lorekeeper | `LOREKEEPER_CONFIG` pointing at its `lorekeeper.yml`; index with `lorekeeper index` |
| vulnboard | a kubeconfig (`KUBECONFIG`) or in-cluster service account; demo mode needs nothing |
| labscout | `labscout.yml` in `/data` for NetBox and Proxmox tokens; `nmap` is in the image |
| docpipe | works without config; a `config.yaml` adds publishing |
