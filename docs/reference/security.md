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

### Token login off with single sign-on
While single sign-on is configured (`TERP_TRUSTED_PROXIES`), the web login page shows no token box: people sign in through the proxy. Scripts and CI keep using `Authorization: Bearer <token>`.
### Limit where the token works
| Variable | Default | Meaning |
|---|---|---|
| `TERP_API_ALLOWED_IPS` | *(empty: any address)* | Comma-separated IPs/CIDRs, e.g. `192.168.1.10, 10.0.0.0/8`. When set, a request that authenticates with the token from any other address is refused. An entry that is not an address or network is ignored and logged; a list with only such entries lets nobody in. A single sign-on session is not checked. |
| `TERP_TRUST_PROXY` | `0` | `1` behind a reverse proxy: the client address is then the **last** `X-Forwarded-For` entry (the one your proxy added). Only set it when every request passes through such a proxy. |
