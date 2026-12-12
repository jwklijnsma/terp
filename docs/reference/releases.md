# Releases and updates

Releases work like the other jwklijnsma projects:

- After one of your PRs is merged into `main`, **auto-release** starts **release**.
  The bump comes from the PR labels: `release:major`, `release:minor`, otherwise
  patch. Label a PR `no-release` to hold it for the next release.
- **release** checks the commit with the full **ci** workflow, tags `vX.Y.Z`,
  writes notes from the merged PRs and publishes
  `ghcr.io/jwklijnsma/terp:X.Y.Z`, `:X.Y` and `:latest` (amd64 and arm64, with SBOM
  and provenance).
- Every Monday it releases whatever was merged since the last release (bot updates).

## Dependencies

Renovate opens PRs for Go, npm, GitHub Actions, the Docker base images, `helm`,
`trivy` and the commits of the nine engine projects in
`engines/requirements-tools.txt`. Patch and minor updates are merged by
**automerge** once every check is green; majors wait for you.

## Upgrading

```bash
docker pull ghcr.io/jwklijnsma/terp:latest && docker rm -f terp && docker run ...   # same flags
```

Jobs and history in `/data` carry over. A job that was running during the upgrade
is marked "interrupted"; run it again.
