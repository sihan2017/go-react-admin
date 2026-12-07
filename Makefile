.PHONY: help db-up db-down migrate seed dev-server dev-web build-web build-standalone test lint clean

APP_NAME := fde-server
SERVER_DIR := server
WEB_DIR := web/admin
EMBED_DIST := $(SERVER_DIR)/internal/platform/web/dist
COMPOSE_FILE := deploy/docker-compose.yml

help:
	@echo "Available targets:"
	@echo "  make db-up            Start PostgreSQL (dev) via docker compose"
	@echo "  make db-up-full       Start PostgreSQL + Redis + APISIX (distributed profile)"
	@echo "  make db-down          Stop docker compose services"
	@echo "  make migrate          Run database migrations (goose + river)"
	@echo "  make seed             Seed initial super_admin, orgs, OIDC clients, demo orgsync"
	@echo "  make seed-scale       Seed enterprise-scale dataset (600 orgs / 7 levels / 10000 users)"
	@echo "  make migrate-local-pg Cut over DSN, migrate and seed local PostgreSQL (127.0.0.1:5432)"
	@echo "  make dev-server       Run Go server in standalone dev mode"
	@echo "  make dev-web          Run Vite dev server (proxies /api, /oauth, /.well-known)"
	@echo "  make build-web        Build frontend and copy to go:embed dist directory"
	@echo "  make build-standalone Build frontend + single Go binary into bin/$(APP_NAME)"
	@echo "  make test             Run all Go unit and integration tests"

db-up:
	docker compose -f $(COMPOSE_FILE) up -d postgres

db-up-full:
	docker compose -f $(COMPOSE_FILE) --profile distributed up -d

db-down:
	docker compose -f $(COMPOSE_FILE) --profile distributed down

migrate:
	cd $(SERVER_DIR) && go run ./cmd/cli migrate

seed:
	cd $(SERVER_DIR) && go run ./cmd/cli seed

seed-scale:
	cd $(SERVER_DIR) && go run ./cmd/cli seed-scale

migrate-local-pg:
	bash scripts/migrate_to_local_pg.sh

dev-server:
	cd $(SERVER_DIR) && go run ./cmd/server

dev-web:
	cd $(WEB_DIR) && pnpm dev

build-web:
	cd $(WEB_DIR) && pnpm install --frozen-lockfile && pnpm build
	rm -rf $(EMBED_DIST)
	mkdir -p $(EMBED_DIST)
	cp -R $(WEB_DIR)/dist/. $(EMBED_DIST)/

build-standalone: build-web
	mkdir -p bin
	cd $(SERVER_DIR) && CGO_ENABLED=0 go build -o ../bin/$(APP_NAME) ./cmd/server

build-server:
	mkdir -p bin
	cd $(SERVER_DIR) && CGO_ENABLED=0 go build -o ../bin/$(APP_NAME) ./cmd/server

test:
	cd $(SERVER_DIR) && go test -v ./...

clean:
	rm -rf bin
	rm -rf $(EMBED_DIST)/*
	printf '<!doctype html><html><body><p>FDE Admin UI not built yet. Run make build-web.</p></body></html>\n' > $(EMBED_DIST)/index.html
