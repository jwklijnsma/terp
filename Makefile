# terp: common tasks. `make` or `make help` lists them.

PYTHON ?= python3
VENV   ?= .venv
IMAGE  ?= terp:dev
BUMP   ?= patch

.DEFAULT_GOAL := help
.PHONY: help install test test-go test-engines test-web lint web web-dev serve build docker docs release

help: ## show this list
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  make %-14s %s\n", $$1, $$2}'

install: ## Python venv with the engines, and the web UI's npm packages
	$(PYTHON) -m venv $(VENV)
	$(VENV)/bin/pip install -r engines/requirements-tools.txt -e "./engines[dev]"
	cd web && npm ci

test: test-go test-engines test-web ## every test suite

test-go: ## Go tests with the race detector, and the translation check
	go vet ./...
	go test -race -count=1 ./...
	go run . lang:check

test-engines: ## the Python adapters (against the real tools, offline)
	cd engines && ../$(VENV)/bin/python -m pytest -q

test-web: ## typecheck and test the UI
	cd web && npm run typecheck && npm test

lint: ## gofmt, ruff
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	cd engines && ../$(VENV)/bin/ruff check . && ../$(VENV)/bin/ruff format --check .

web: ## build the UI into public/dist (commit the result)
	cd web && npm ci && npm run build

web-dev: ## UI dev server with hot reload; run `make serve` next to it
	cd web && npm run dev

build: ## the terp binary
	go build -trimpath -ldflags "-X main.version=$$(git describe --tags --always 2>/dev/null || echo dev)" -o terp .

serve: build ## terp on :8080 without login, data in ./storage
	TERP_AUTH=none TERP_PYTHON=$(VENV)/bin/python PATH=$(CURDIR)/$(VENV)/bin:$$PATH ./terp serve

docker: ## build the image as terp:dev
	docker build -t $(IMAGE) .

docs: ## preview the docs site on :8000
	$(VENV)/bin/pip install -q -r requirements-docs.txt && $(VENV)/bin/zensical serve

release: ## start the release workflow on GitHub (BUMP=patch|minor|major)
	gh workflow run release.yml -f bump=$(BUMP)
