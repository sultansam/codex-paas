SHELL := /bin/sh

.PHONY: dev-db api worker router web

dev-db:
	docker compose -f infra/docker-compose.yml up -d postgres redis

api:
	cd apps/api && go run ./cmd/api

worker:
	cd apps/worker && go run ./cmd/worker

router:
	cd apps/router && go run ./cmd/router

web:
	cd apps/web && npm run dev
