.PHONY: backend frontend run migrate obscura

ROOT := $(abspath .)
export DATABASE_URL ?= postgres://postgres:postgres@127.0.0.1:5432/media_hub?sslmode=disable
export OBSCURA_PATH ?= $(ROOT)/data/bin/obscura
export OBSCURA_IDENTITIES_DIR ?= $(ROOT)/data/identities

backend:
	cd backend && go build -o ../bin/server ./cmd/server

run: backend
	./bin/server

frontend:
	cd frontend && npm run dev

obscura:
	@mkdir -p data/bin
	@test -x data/bin/obscura || (echo "请将 obscura 二进制放到 data/bin/obscura"; exit 1)
	data/bin/obscura --version || true
