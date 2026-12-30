# Docker is the only requirement. Nothing here needs an API key except `make eval`.

GO_IMAGE   := golang:1.27
LINT_IMAGE := golangci/golangci-lint:v2.16.0
E2E        := smart-campaign-composer-e2e

# Git Bash on Windows would rewrite the paths inside the container.
export MSYS_NO_PATHCONV := 1

# Tests start their own Postgres and Valkey through the Docker socket. Testcontainers' reaper removes
# them, even when the run is interrupted.
GO_RUN := docker run --rm --init -v "$(CURDIR)/backend:/src" -v "$(CURDIR)/compose.yaml:/compose.yaml:ro" -w /src \
	-e GOCACHE=/src/.cache/build -e GOMODCACHE=/src/.cache/mod -e GOFLAGS=-buildvcs=false \
	-v /var/run/docker.sock:/var/run/docker.sock \
	--add-host=host.docker.internal:host-gateway -e TESTCONTAINERS_HOST_OVERRIDE=host.docker.internal

# Each group has its own Compose project, because a scenario run needs a system without other campaigns.
# The last group takes every test that no other group names, so none can be forgotten.
E2E_TESTS     := $(addprefix test-e2e-,outage clock dashboard rest)
e2e_outage    := -run '^TestOutage'
e2e_clock     := -run '^TestClock'
e2e_dashboard := -run '^TestDashboard'
e2e_rest      := -skip '^(TestOutage|TestClock|TestDashboard)'

.PHONY: test lint test-go test-web test-e2e e2e-images $(E2E_TESTS) eval

# Everything that has to pass, side by side. Each part also runs alone.
SIDE_BY_SIDE := --no-print-directory -j7 -k --output-sync=target
test:
	@$(MAKE) $(SIDE_BY_SIDE) lint test-go test-web $(E2E_TESTS)

test-e2e:
	@$(MAKE) $(SIDE_BY_SIDE) $(E2E_TESTS)

PKG ?= ./cmd/... ./internal/...
# Each test has its own database and sends in real time slots. A computer that runs too many of them at
# once misses the slots, and the exact order that some tests check changes. 24 was measured on 24 cores.
PARALLEL ?= 24
test-go:
	$(GO_RUN) $(GO_IMAGE) go test -race -parallel $(PARALLEL) $(ARGS) $(PKG)

test-web:
	docker build -q --target test -t scc-web-test -f web/Dockerfile .
	docker run --rm --init scc-web-test

e2e-images:
	docker compose -p $(E2E) build -q

# The AI settings of .env are emptied, so the run never spends money and does not depend on them.
$(E2E_TESTS): test-e2e-%: e2e-images
	@export AI_API_KEY= SCC_AI_PROVIDER= SCC_AI_MODEL= WEB_PORT=0 GRAFANA_PORT=0; \
	cleanup() { docker compose -p $(E2E)-$* down -v --remove-orphans; }; \
	trap cleanup EXIT; trap 'exit 130' INT TERM; \
	docker compose -p $(E2E)-$* up -d --no-build --wait && \
	$(GO_RUN) --network $(E2E)-$*_default -e SCC_E2E_URL=http://web -e SCC_E2E_GRAFANA=http://otel-lgtm:3000 -e SCC_E2E_PROJECT=$(E2E)-$* \
		-e SCC_E2E_PROVIDER=http://mock-provider:8091 -e "SCC_E2E_DATABASE=postgres://scc:scc@postgres:5432/scc?sslmode=disable" \
		$(GO_IMAGE) go test -count=1 -timeout 15m -v $(e2e_$*) ./internal/test/e2e

# Costs money: shows the estimate first and goes on only after "e". ONAY=e answers in advance.
# PROVIDER and MODEL choose the service and the model. The key comes from the environment or from .env.
EVAL := $(GO_RUN) $(if $(wildcard .env),--env-file .env) $(if $(AI_API_KEY),-e AI_API_KEY) $(if $(PROVIDER),-e SCC_AI_PROVIDER=$(PROVIDER)) $(if $(MODEL),-e SCC_AI_MODEL=$(MODEL))
EVAL_TEST := $(GO_IMAGE) go test -count=1 -timeout 60m -v -run TestEval_RealAI ./internal/test
eval:
	@$(EVAL) -e SCC_EVAL=estimate $(EVAL_TEST)
	@answer="$(ONAY)"; if [ -z "$$answer" ]; then printf 'Devam edilsin mi? [e/H] '; read -r answer || true; fi; \
	[ "$$answer" = e ] || { echo 'Eval calistirilmadi.'; exit 1; }
	@$(EVAL) -e SCC_EVAL=run $(EVAL_TEST)

lint:
	docker run --rm -v "$(CURDIR)/backend:/src" -w /src -e GOFLAGS=-buildvcs=false \
		-e GOCACHE=/src/.cache/build -e GOMODCACHE=/src/.cache/mod -e GOLANGCI_LINT_CACHE=/src/.cache/lint \
		$(LINT_IMAGE) golangci-lint run ./cmd/... ./internal/...
