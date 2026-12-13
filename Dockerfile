# syntax=docker/dockerfile:1
#
# terp: one image with the Go core, the web UI and every engine.
#
#   docker run -d --name terp -p 127.0.0.1:8080:8080 \
#     --add-host=host.docker.internal:host-gateway \
#     -e TERP_TOKEN="$(openssl rand -hex 24)" \
#     -e TERP_OLLAMA_SERVERS="gpu-a=http://192.168.1.20:11434,gpu-b=http://192.168.1.21:11434" \
#     -v terp-data:/data -v ~/git:/repos:ro \
#     ghcr.io/jwklijnsma/terp
#
# Ollama is not in this image. The web UI bundle (public/dist) is committed, so this
# build needs no Node.

ARG GO_VERSION=1.24
ARG PYTHON_VERSION=3.12

# ---------------------------------------------------------------- go
FROM golang:${GO_VERSION}-bookworm AS go
ARG VERSION=dev
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/terp . \
 && /out/terp version

# ---------------------------------------------------------------- helm (helmreview renders charts with it)
FROM python:${PYTHON_VERSION}-slim AS helm
# renovate: datasource=github-releases depName=helm/helm
ARG HELM_VERSION=4.3.3
ARG TARGETARCH
# hadolint ignore=DL3008
RUN apt-get update && apt-get install -y --no-install-recommends curl ca-certificates \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /tmp/helm
RUN set -eux; arch="${TARGETARCH:-amd64}"; \
    tgz="helm-v${HELM_VERSION}-linux-${arch}.tar.gz"; \
    curl -fsSLO "https://get.helm.sh/${tgz}"; \
    curl -fsSLo sum "https://get.helm.sh/${tgz}.sha256sum"; \
    echo "$(cut -d' ' -f1 sum)  ${tgz}" | sha256sum -c -; \
    tar -xzf "${tgz}" "linux-${arch}/helm"; \
    install -m 0755 "linux-${arch}/helm" /usr/local/bin/helm; \
    helm version --short

# ---------------------------------------------------------------- trivy (vulnboard)
# The official release binary, checked against its published checksums. Never "latest":
# Trivy 0.69.4-0.69.6 were compromised (CVE-2026-33634), so bump it deliberately.
FROM python:${PYTHON_VERSION}-slim AS trivy
# renovate: datasource=github-releases depName=aquasecurity/trivy
ARG TRIVY_VERSION=0.77.0
ARG TARGETARCH
# hadolint ignore=DL3008
RUN apt-get update && apt-get install -y --no-install-recommends curl ca-certificates \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /tmp/trivy
RUN set -eux; \
    case "${TARGETARCH:-amd64}" in amd64) a=64bit ;; arm64) a=ARM64 ;; *) echo "unsupported ${TARGETARCH}"; exit 1 ;; esac; \
    base="https://github.com/aquasecurity/trivy/releases/download/v${TRIVY_VERSION}"; \
    tgz="trivy_${TRIVY_VERSION}_Linux-${a}.tar.gz"; \
    curl -fsSLO "${base}/${tgz}"; \
    curl -fsSLO "${base}/trivy_${TRIVY_VERSION}_checksums.txt"; \
    grep " ${tgz}\$" "trivy_${TRIVY_VERSION}_checksums.txt" | sha256sum -c -; \
    tar -xzf "${tgz}" trivy; \
    install -m 0755 trivy /usr/local/bin/trivy; \
    trivy --version

# ---------------------------------------------------------------- python engines
FROM python:${PYTHON_VERSION}-slim AS engines
ENV PIP_NO_CACHE_DIR=1 PIP_DISABLE_PIP_VERSION_CHECK=1
# hadolint ignore=DL3008
RUN apt-get update && apt-get install -y --no-install-recommends git \
 && rm -rf /var/lib/apt/lists/*
RUN python -m venv /opt/venv
ENV PATH=/opt/venv/bin:$PATH
WORKDIR /src
COPY engines/requirements-tools.txt ./
# The tools are pinned to commits in requirements-tools.txt.
# hadolint ignore=DL3013
RUN pip install -r requirements-tools.txt
COPY engines ./engines
# hadolint ignore=DL3013
RUN pip install ./engines \
 && python -m terp_engines --list \
 && ansreview --version && helmreview --version && fixplan --version \
 && greenlight --version && docpipe --version && lorekeeper --version \
 && vulnboard --version && penlocal --version && labscout --version

# ---------------------------------------------------------------- runtime
FROM python:${PYTHON_VERSION}-slim

ARG VERSION=dev
ARG REVISION=unknown
LABEL org.opencontainers.image.title="terp" \
      org.opencontainers.image.description="Review, fix, document, secure and discover your infrastructure with a local model" \
      org.opencontainers.image.source="https://github.com/jwklijnsma/terp" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"

# - git: cloning git inputs, greenlight; nmap: labscout; tini: a proper PID 1.
# - safe.directory: mounted repos belong to the host user.
# - $HOME and /data are writable for any UID with group 0 (docker --user, OpenShift).
# hadolint ignore=DL3008
RUN apt-get update \
 && apt-get install -y --no-install-recommends git tini nmap ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && git config --system --add safe.directory '*' \
 && useradd --uid 1000 --gid 0 --home-dir /home/terp --create-home --shell /usr/sbin/nologin terp \
 && chmod 1777 /home/terp \
 && mkdir -p /data /repos \
 && chgrp 0 /data /repos && chmod 0775 /data /repos

COPY --from=engines /opt/venv /opt/venv
COPY --from=helm /usr/local/bin/helm /usr/local/bin/helm
COPY --from=trivy /usr/local/bin/trivy /usr/local/bin/trivy
COPY --from=go /out/terp /usr/local/bin/terp

ENV PATH=/opt/venv/bin:$PATH \
    HOME=/home/terp \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    ANSIBLE_LOCAL_TEMP=/tmp/.ansible-tmp \
    TERP_ADDR=:8080 \
    TERP_DATA_DIR=/data \
    TERP_REPOS_DIR=/repos \
    TERP_PYTHON=/opt/venv/bin/python \
    TERP_OLLAMA_SERVERS=http://host.docker.internal:11434

USER 1000:0
WORKDIR /data
VOLUME ["/data"]
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["python", "-c", "import urllib.request,sys; urllib.request.urlopen('http://127.0.0.1:8080/healthz', timeout=4); sys.exit(0)"]

STOPSIGNAL SIGTERM
ENTRYPOINT ["tini", "--", "terp"]
CMD ["serve"]
