# Docker is the only requirement. Nothing here needs an API key except `make eval`.

GO_IMAGE   := golang:1.27
LINT_IMAGE := golangci/golangci-lint:v2.16.0
E2E        := smart-campaign-composer-e2e

# Git Bash on Windows would rewrite the paths inside the container.
export MSYS_NO_PATHCONV := 1

# Tests start their own Postgres and Valkey through the Docker socket. Testcontainers' reaper removes
# them, even when the run is interrupted.
GO_RUN := docker run --rm --init -v "$(CURDIR):/src" -w /src \
	-e GOCACHE=/src/.cache/build -e GOMODCACHE=/src/.cache/mod -e GOFLAGS=-buildvcs=false \
	-v /var/run/docker.sock:/var/run/docker.sock \
	--add-host=host.docker.internal:host-gateway -e TESTCONTAINERS_HOST_OVERRIDE=host.docker.internal

.PHONY: test test-go test-web test-e2e eval lint

test:
	@$(MAKE) --no-print-directory -j2 --output-sync=target test-go test-web

PKG ?= ./cmd/... ./internal/...
# Each test has its own database and sends in real time slots. A computer that runs too many of them at
# once misses the slots, and the exact order that some tests check changes.
PARALLEL ?= 12
test-go:
	$(GO_RUN) $(GO_IMAGE) go test -race -parallel $(PARALLEL) $(ARGS) $(PKG)

test-web:
	docker build -q --target test -t scc-web-test -f web/Dockerfile .
	docker run --rm --init scc-web-test

# AI_API_KEY is emptied, so the run never spends money.
test-e2e:
	@export AI_API_KEY= WEB_PORT=0 GRAFANA_PORT=0; \
	cleanup() { docker compose -p $(E2E) down -v --remove-orphans; }; \
	trap cleanup EXIT; trap 'exit 130' INT TERM; \
	docker compose -p $(E2E) up -d --build --wait && \
	$(GO_RUN) --network $(E2E)_default -e SCC_E2E_URL=http://web -e SCC_E2E_PROJECT=$(E2E) \
		$(GO_IMAGE) go test -count=1 -v ./internal/test/e2e

lint:
	docker run --rm -v "$(CURDIR):/src" -w /src -e GOFLAGS=-buildvcs=false \
		-e GOCACHE=/src/.cache/build -e GOMODCACHE=/src/.cache/mod -e GOLANGCI_LINT_CACHE=/src/.cache/lint \
		$(LINT_IMAGE) golangci-lint run ./cmd/... ./internal/...
