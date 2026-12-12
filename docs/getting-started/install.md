# Install

terp ships as one container image with the Go core, the web UI, every engine and
the helper tools they use (`helm`, `ansible-lint`, `trivy`, `nmap`, `git`). Ollama
is **not** in the image: point terp at the servers you already run.

## Docker

```bash
docker run -d --name terp --restart unless-stopped \
  -p 127.0.0.1:8080:8080 \
  -e TERP_TOKEN="$(openssl rand -hex 24)" \
  -e TERP_OLLAMA_SERVERS="gpu-a=http://192.168.1.20:11434,gpu-b=http://192.168.1.21:11434" \
  -v terp-data:/data \
  -v ~/git:/repos:ro \
  ghcr.io/jwklijnsma/terp:latest
```

Open <http://127.0.0.1:8080> and sign in with the token (`docker inspect terp | grep TERP_TOKEN`
shows it again).

- `/data` keeps jobs, reports and history (vulnboard trends). Use a volume.
- `/repos` is optional: mount the folders you want to review by path. Mount it
  **read-only** (`:ro`); terp then also tells the reviewers not to write caches there.
- Put terp behind your reverse proxy (Traefik, nginx) for HTTPS. It listens on
  plain HTTP and expects TLS in front of it.

## Docker Compose

```yaml title="compose.yaml"
--8<-- "deploy/compose.yaml"
```

## Podman Quadlet (systemd)

`deploy/systemd/terp.container` runs terp as a rootless Podman service:

```bash
mkdir -p ~/.config/containers/systemd ~/.config/terp
cp deploy/systemd/terp.container ~/.config/containers/systemd/
cp deploy/systemd/terp.env.example ~/.config/terp/terp.env   # set TERP_TOKEN
systemctl --user daemon-reload
systemctl --user start terp
```

## From source

You need Go 1.24+ and Python 3.10+.

```bash
git clone https://github.com/jwklijnsma/terp && cd terp
python3 -m venv .venv && . .venv/bin/activate
pip install -r engines/requirements-tools.txt ./engines
go build -o terp .
TERP_AUTH=none TERP_PYTHON=.venv/bin/python ./terp serve
```

`TERP_AUTH=none` switches the login off; only use it on your own machine.

## Check the install

```console
$ docker exec terp terp doctor
ENGINE      AREA       TOOL                INPUTS              STATUS
ansible     review     ansreview           upload,git,path     ok
helm        review     helmreview          upload,git,path     ok
bio         review     bio-pipeline-check  upload,git,path     ok
...
ollama gpu-a      http://192.168.1.20:11434  up, 12 models
```

An engine whose tool is missing shows why, and the UI greys it out.
