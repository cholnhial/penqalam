# Penqalam — local workflows. Run `make help` for a list.
SHELL   := /bin/bash
VERSION ?= dev

.DEFAULT_GOAL := help
.PHONY: help install dev dev-api dev-web web build run test check clean

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[32m%-10s\033[0m %s\n",$$1,$$2}'

install: ## Install frontend dependencies
	cd web && npm ci

dev: ## Go API on :8080 + Vite dev server on :5173 (open http://localhost:5173)
	@trap 'kill 0' EXIT; $(MAKE) -s dev-api & $(MAKE) -s dev-web & wait

# The browser talks to Vite on :5173, so links in (logged) emails and the allowed Origin use it.
dev-api:
	APP_BASE_URL=http://localhost:5173 go run .

dev-web:
	cd web && npm run dev

web: ## Build the frontend into web/dist
	cd web && npm run build

build: web ## Build the single binary with the frontend embedded → ./penqalam
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o penqalam .

run: build ## Build and run the binary → http://localhost:8080
	APP_BASE_URL=http://localhost:8080 ./penqalam

test: ## Go vet + tests
	go vet ./...
	go test ./...

check: test ## Go tests + Svelte/TypeScript check
	cd web && npm run check

clean: ## Remove build output
	rm -f penqalam
	find web/dist -mindepth 1 ! -name .gitkeep -delete
