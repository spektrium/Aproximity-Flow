.PHONY: test vet build runner-help tidy integration web-typecheck web-lint web-test web-build web-preview check compose-up

GO ?= go
NPM ?= npm
COMPOSE ?= docker compose -f deployments/compose/compose.yaml

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

build:
	$(GO) build -o bin/aproximity-server ./cmd/server
	$(GO) build -o bin/aproximity-runner ./cmd/runner
	$(GO) build -o bin/flow ./cmd/flow

runner-help: build
	./bin/aproximity-runner --help

tidy:
	$(GO) mod tidy

integration:
	$(GO) test -tags=integration ./tests/integration

web-install:
	cd web && $(NPM) ci

web-typecheck:
	cd web && $(NPM) run typecheck

web-lint:
	cd web && $(NPM) run lint

web-test:
	cd web && $(NPM) run test

web-build:
	cd web && $(NPM) run build

web-preview:
	cd web && $(NPM) run build:preview

web-api:
	cd web && $(NPM) run generate:api

check: test vet web-typecheck web-lint web-test web-build

compose-up:
	$(COMPOSE) up --build
