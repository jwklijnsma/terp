# Security

- **Auth**: one bearer token (`TERP_TOKEN`), compared in constant time. The UI keeps
  it in the tab's session storage and sends it as a header, never as a cookie, so
  cross-site requests can't use it. Report downloads go through `fetch` for the same
  reason.
- **Single sign-on** (optional): with `TERP_TRUSTED_PROXIES` set, a forward-auth
  header such as `X-authentik-username` signs a user in, but only on connections from
  those proxy addresses (checked on the socket, not on `X-Forwarded-For`). From any
  other address the header is removed before anything reads it.
- **Headers**: a strict Content-Security-Policy (no outside scripts, styles or
  frames), `X-Frame-Options: DENY`, `nosniff`, no referrer.
- **Inputs**: archives can't write outside their folder and skip symlinks and
  devices; there are size and file-count limits. Paths must stay inside
  `TERP_REPOS_DIR` after following symlinks. Only `https://` git URLs without
  credentials are cloned, with `--` before the URL so it can't be read as an option.
  Networks are limited to /16 (IPv4) and /112 (IPv6).
- **Pentest**: demo only, unless `TERP_ENABLE_PENTEST=true`. Plan and run need a
  scope file; terp never passes `--auto-approve-risky`.
- **greenlight** only pushes when the job asks for it.
- **The container** runs as UID 1000 with group 0 (or any UID on OpenShift), under
  tini, with no extra capabilities.
- **No data leaves your network**: all models are on your own Ollama servers.

Report a problem privately through
[GitHub security advisories](https://github.com/jwklijnsma/terp/security/advisories/new).
