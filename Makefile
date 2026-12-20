SHELL := /usr/bin/env bash
.DEFAULT_GOAL := help

GO    ?= go
GOFMT ?= gofmt
NPM   ?= npm
OUT   ?= bin/event-seats
IMAGE ?= event-seats:latest

GO_VERSION            := $(shell awk '/^go /{print $$2; exit}' api/go.mod)
NODE_VERSION          := $(shell tr -d '[:space:]' < .nvmrc)
GOLANGCI_LINT_VERSION := $(shell tr -d '[:space:]' < .golangci-lint-version)

PORT             ?= 8080
DEV_DB_CONTAINER ?= event-seats-dev-db
DEV_DB_PORT      ?= 15432
DEV_DATABASE_URL := postgres://postgres:pw@127.0.0.1:$(DEV_DB_PORT)/seats?sslmode=disable

WEB_STAMP := web/node_modules/.npm-ci.stamp

.PHONY: help smoke check-versions check-node dev seed build build-web embed-web build-api docker lint lint-api lint-golangci lint-web test test-api db-down clean

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  make %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

check-versions: ## Verify Dockerfile ARG defaults match .nvmrc and api/go.mod
	@df_node="$$(awk -F= '/^ARG NODE_VERSION=/{print $$2; exit}' Dockerfile)"; \
	df_go="$$(awk -F= '/^ARG GO_VERSION=/{print $$2; exit}' Dockerfile)"; \
	ok=0; \
	if [ "$$df_node" != "$(NODE_VERSION)" ]; then \
		echo "Version mismatch: Dockerfile ARG NODE_VERSION=$$df_node != .nvmrc ($(NODE_VERSION))" >&2; ok=1; \
	fi; \
	if [ "$$df_go" != "$(GO_VERSION)" ]; then \
		echo "Version mismatch: Dockerfile ARG GO_VERSION=$$df_go != api/go.mod ($(GO_VERSION))" >&2; ok=1; \
	fi; \
	exit $$ok

check-node: ## Verify local Node major version matches .nvmrc
	@actual="$$(node -p 'process.versions.node.split(".")[0]' 2>/dev/null || true)"; \
	if [ -z "$$actual" ]; then \
		echo "Error: node not found in PATH (expected Node $(NODE_VERSION) from .nvmrc)" >&2; exit 1; \
	fi; \
	if [ "$$actual" != "$(NODE_VERSION)" ]; then \
		echo "Error: Node major version mismatch: found Node $$actual, expected Node $(NODE_VERSION) (from .nvmrc)" >&2; exit 1; \
	fi

$(WEB_STAMP): web/package-lock.json | check-node
	cd web && $(NPM) ci
	@touch $@

build-web: check-node $(WEB_STAMP) ## Build the Vue frontend into web/dist
	cd web && $(NPM) run build

embed-web: build-web ## Copy web/dist into api/internal/webui/dist for go:embed
	@find api/internal/webui/dist -mindepth 1 ! -name '.gitkeep' -delete
	@cp -R web/dist/. api/internal/webui/dist/

build-api: ## Build the single Go binary (uses already-embedded web assets)
	@mkdir -p $(dir $(OUT))
	cd api && CGO_ENABLED=0 $(GO) build -o $(abspath $(OUT)) ./cmd/api

build: embed-web build-api ## Build web UI, embed it, and build the Go binary

docker: check-versions ## Build the container image with versions from .nvmrc and api/go.mod
	@if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then \
		CTR=docker; \
	elif command -v podman >/dev/null 2>&1; then \
		CTR=podman; \
	else \
		echo "Error: neither docker nor podman is available" >&2; exit 1; \
	fi; \
	$$CTR build \
		--build-arg NODE_VERSION="$(NODE_VERSION)" \
		--build-arg GO_VERSION="$(GO_VERSION)" \
		-t "$(IMAGE)" .

lint-api: ## Check Go formatting and run go vet
	@cd api && unformatted="$$($(GOFMT) -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted Go files:"; echo "$$unformatted"; exit 1; \
	fi
	cd api && $(GO) vet ./...

lint-golangci: ## Run golangci-lint pinned by .golangci-lint-version
	cd api && $(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run

lint-web: check-node $(WEB_STAMP) ## Run ESLint and vue-tsc typecheck
	cd web && $(NPM) run lint
	cd web && $(NPM) run typecheck

lint: lint-api lint-golangci lint-web ## Run all API and web lint checks (matches CI)

test-api: ## Run Go tests (set DATABASE_URL to include Postgres tests)
	cd api && $(GO) test -race ./...

test: test-api ## Run all tests (matches CI)

dev: check-node $(WEB_STAMP) ## Start local Postgres (if needed), Go API, and Vite dev server
	@set -euo pipefail; \
	pg_reachable() { \
		local url="$$1"; \
		[ -n "$$url" ] || return 1; \
		if [[ "$$url" == *"host=/"* ]]; then \
			local sock="$${url#*host=}"; sock="$${sock%%&*}"; \
			[ -S "$${sock}/.s.PGSQL.5432" ]; return $$?; \
		fi; \
		local auth="$${url#*://}"; auth="$${auth%%/*}"; auth="$${auth%%\?*}"; auth="$${auth##*@}"; \
		local host="$${auth%%:*}"; local port="$${auth#*:}"; \
		[ "$$port" = "$$auth" ] && port=5432; \
		[ -n "$$host" ] || return 1; \
		(exec 3<>"/dev/tcp/$${host}/$${port}") 2>/dev/null; \
	}; \
	DB_URL="$${DATABASE_URL:-}"; \
	if ! pg_reachable "$$DB_URL"; then \
		if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then \
			CTR=docker; \
		elif command -v podman >/dev/null 2>&1; then \
			CTR=podman; \
		else \
			echo "DATABASE_URL is not reachable and neither docker nor podman is available" >&2; \
			exit 1; \
		fi; \
		if $$CTR container inspect "$(DEV_DB_CONTAINER)" >/dev/null 2>&1; then \
			$$CTR start "$(DEV_DB_CONTAINER)" >/dev/null; \
		else \
			$$CTR run -d --name "$(DEV_DB_CONTAINER)" \
				-p "127.0.0.1:$(DEV_DB_PORT):5432" \
				-e POSTGRES_USER=postgres \
				-e POSTGRES_PASSWORD=pw \
				-e POSTGRES_DB=seats \
				postgres:16 >/dev/null; \
		fi; \
		echo "Waiting for $(DEV_DB_CONTAINER) on 127.0.0.1:$(DEV_DB_PORT)..."; \
		for _ in $$(seq 1 30); do \
			$$CTR exec "$(DEV_DB_CONTAINER)" pg_isready -U postgres -d seats >/dev/null 2>&1 && break; \
			sleep 0.5; \
		done; \
		DB_URL="$(DEV_DATABASE_URL)"; \
	fi; \
	mkdir -p bin; \
	(cd api && $(GO) build -o "$(abspath bin/event-seats-dev)" ./cmd/api); \
	API_PID=""; WEB_PID=""; \
	cleanup() { \
		kill $$API_PID $$WEB_PID 2>/dev/null || true; \
		wait $$API_PID $$WEB_PID 2>/dev/null || true; \
	}; \
	trap cleanup INT TERM EXIT; \
	PORT="$(PORT)" DATABASE_URL="$$DB_URL" "$(abspath bin/event-seats-dev)" & \
	API_PID=$$!; \
	(cd web && exec ./node_modules/.bin/vite --host 127.0.0.1) & \
	WEB_PID=$$!; \
	wait -n $$API_PID $$WEB_PID

seed: ## Load demo events (safe to run twice). Uses DATABASE_URL, else the make dev database
	cd api && DATABASE_URL="$${DATABASE_URL:-$(DEV_DATABASE_URL)}" $(GO) run ./cmd/api seed

db-down: ## Stop and remove the local dev Postgres container
	@if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then \
		docker rm -f "$(DEV_DB_CONTAINER)" 2>/dev/null || true; \
	elif command -v podman >/dev/null 2>&1; then \
		podman rm -f "$(DEV_DB_CONTAINER)" 2>/dev/null || true; \
	fi

clean: ## Remove build outputs and embedded web assets
	rm -rf bin web/dist
	@find api/internal/webui/dist -mindepth 1 ! -name '.gitkeep' -delete

smoke: ## Smoke-test a deployed instance (env: SMOKE_BASE_URL, optional SMOKE_ADMIN_PASSWORD, SMOKE_WRITE, SMOKE_MAILPIT_*)
	cd api && go test -count=1 -v -run TestSmokeRemote ./internal/smoke/
