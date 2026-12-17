# Local release build. Credentials are environment variables, never stored here.
VERSION ?= dev
REVISION ?= $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
CHANNEL ?= dev
SOURCE ?= https://github.com/spektrium/Aproximity-Flow
LICENSE ?= AGPL-3.0-only
TARGET_ARCH ?= amd64
TARGET_PLATFORMS ?= linux/amd64
REGISTRY ?=
IMAGE_NAMESPACE ?= aproximity
ARTIFACTORY_URL ?=
DEBIAN_REPOSITORY ?= debian-local
GENERIC_REPOSITORY ?= flow-generic
RELEASE_CHANNEL ?= stable
RELEASE_BASE_URL ?=
BUILD_CA_FILE ?=
comma := ,
BUILD_CA_ARG = $(if $(BUILD_CA_FILE),--secret "id=build-ca$(comma)src=$(BUILD_CA_FILE)")
GO ?= go
NPM ?= npm

CREATED ?=
LDFLAGS := -s -w -X aproximity.dev/flow/internal/platform/buildinfo.Version=$(VERSION) -X aproximity.dev/flow/internal/platform/buildinfo.Revision=$(REVISION) -X aproximity.dev/flow/internal/platform/buildinfo.Channel=$(CHANNEL) -X aproximity.dev/flow/internal/platform/buildinfo.Source=$(SOURCE) $(if $(CREATED),-X aproximity.dev/flow/internal/platform/buildinfo.Created=$(CREATED),)

.PHONY: help test vet lint build build-server build-runner runner-help tidy binaries deb images release verify-release publish-deb publish-images publish-release publish clean web-install web-typecheck web-lint web-test web-build web-preview web-api check compose-up integration sbom keys release-policy

help:
	@printf '%s\n' \
		'make test              Go tests and vet' \
		'make lint              Go vet and frontend lint' \
		'make check             Go tests, vet, and the frontend checks' \
		'make web-install       Install frontend dependencies' \
		'make build             Local server, runner, and flow binaries' \
		'make build-server      Server binary for this machine' \
		'make build-runner      Runner binary for this machine' \
		'make binaries          Linux amd64 and arm64 runner binaries' \
		'make deb               Debian packages for the built runner binaries' \
		'make images            Local single-platform images, no push' \
		'make release           Binaries, packages, checksums, SBOM, and manifest' \
		'make verify-release    Check checksums and the manifest signature' \
		'make publish-deb       Upload packages to a Debian Artifactory repository' \
		'make publish-images    Build and push images with buildx' \
		'make publish-release   Upload the generic release and channel pointer' \
		'make publish           publish-images, publish-deb, and publish-release' \
		'make clean             Remove bin/ and dist/' \
		'make release-policy    Version, workflow graph, and publication policy tests'

test:
	$(GO) test ./...
	$(GO) vet ./...

vet:
	$(GO) vet ./...

lint: test web-lint

check: test web-typecheck web-lint web-test web-build

tidy:
	$(GO) mod tidy

runner-help: build
	./bin/aproximity-runner --help

compose-up:
	docker compose -f deploy/development/compose.yaml up --build

build: build-server build-runner build-cli

.PHONY: build-cli
build-cli:
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o bin/flow ./cmd/flow

build-server:
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o bin/aproximity-server ./cmd/server

build-runner:
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o bin/aproximity-runner ./cmd/runner

binaries:
	mkdir -p dist/release/binaries/linux-amd64 dist/release/binaries/linux-arm64
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o dist/release/binaries/linux-amd64/aproximity-runner ./cmd/runner
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o dist/release/binaries/linux-arm64/aproximity-runner ./cmd/runner

deb: binaries
	VERSION=$(VERSION) TARGET_ARCH=amd64 BINARY=$(CURDIR)/dist/release/binaries/linux-amd64/aproximity-runner sh scripts/build-deb.sh
	VERSION=$(VERSION) TARGET_ARCH=arm64 BINARY=$(CURDIR)/dist/release/binaries/linux-arm64/aproximity-runner sh scripts/build-deb.sh

images:
	docker build $(BUILD_CA_ARG) --file deploy/server/Dockerfile --build-arg VERSION=$(VERSION) --build-arg REVISION=$(REVISION) --build-arg CHANNEL=$(CHANNEL) --build-arg CREATED=$(CREATED) --build-arg SOURCE=$(SOURCE) --build-arg LICENSE=$(LICENSE) --tag $(IMAGE_NAMESPACE)/server:$(VERSION) .
	docker build $(BUILD_CA_ARG) --file deploy/runner/Dockerfile --build-arg VERSION=$(VERSION) --build-arg REVISION=$(REVISION) --build-arg CHANNEL=$(CHANNEL) --build-arg CREATED=$(CREATED) --build-arg SOURCE=$(SOURCE) --build-arg LICENSE=$(LICENSE) --tag $(IMAGE_NAMESPACE)/runner:$(VERSION) .

sbom:
	$(GO) run ./cmd/release sbom --version $(VERSION) --revision $(REVISION) --out dist/release/sbom.spdx.json

release:
	$(MAKE) deb CHANNEL=$(RELEASE_CHANNEL) VERSION=$(VERSION) REVISION=$(REVISION)
	$(MAKE) sbom VERSION=$(VERSION) REVISION=$(REVISION)
	$(GO) run ./cmd/release manifest --module-abi 1 --version $(VERSION) --channel $(RELEASE_CHANNEL) --commit $(REVISION) --base-url $(RELEASE_BASE_URL) --root dist/release --out dist/release $(if $(RELEASE_SIGNING_KEY_FILE),--key $(RELEASE_SIGNING_KEY_FILE),)

verify-release:
	GO=$(GO) VERSION=$(VERSION) REGISTRY=$(REGISTRY) IMAGE_NAMESPACE=$(IMAGE_NAMESPACE) sh scripts/verify-release.sh

publish-deb:
	VERSION=$(VERSION) ARTIFACTORY_URL=$(ARTIFACTORY_URL) DEBIAN_REPOSITORY=$(DEBIAN_REPOSITORY) sh scripts/publish-deb.sh

publish-images:
	VERSION=$(VERSION) REVISION=$(REVISION) REGISTRY=$(REGISTRY) IMAGE_NAMESPACE=$(IMAGE_NAMESPACE) TARGET_PLATFORMS=$(TARGET_PLATFORMS) RELEASE_CHANNEL=$(RELEASE_CHANNEL) SOURCE=$(SOURCE) LICENSE=$(LICENSE) sh scripts/publish-images.sh

publish-release:
	GO=$(GO) VERSION=$(VERSION) ARTIFACTORY_URL=$(ARTIFACTORY_URL) GENERIC_REPOSITORY=$(GENERIC_REPOSITORY) RELEASE_CHANNEL=$(RELEASE_CHANNEL) sh scripts/publish-generic.sh

publish:
	RELEASE_VERIFY_VERSION=$(VERSION) RELEASE_VERIFY_CHANNEL=$(RELEASE_CHANNEL) $(MAKE) verify-release
	$(MAKE) publish-images
	$(MAKE) publish-deb
	$(MAKE) publish-release

release-policy:
	bash scripts/github/test.sh

clean:
	rm -rf bin dist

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

integration:
	$(GO) test -tags=integration ./tests/integration

keys:
	$(GO) run ./cmd/release keygen --out keys
