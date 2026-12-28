# Makefile for isac-ml-anti-cheat (stats-processor API + Python inference sidecar)

GO              ?= go
BIN_DIR         ?= bin
PROCESSOR_BIN   ?= $(BIN_DIR)/stats-processor
COMPOSE_PROJECT ?= isac-ml-anti-cheat
CONTAINER_NAME  ?= isac-stats-processor
DOCKER_COMMAND  ?= /bin/sh
# Local sidecar endpoint used by the run targets (outside Docker).
SIDECAR_URL     ?= http://localhost:9877
# The Python interpreter with the sidecar deps (local dev, outside Docker).
PY              ?= python
VERSION         ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS         := -s -w -X main.version=$(VERSION)

.PHONY: help build run-processor sidecar-run api-key \
        tidy fmt vet test test-cover check clean \
        docker-build up down restart docker-scope docker-clean docker-purge \
        logs logs-processor logs-sidecar logs-ubi logs-redis ps console

help:
	@echo "isac-ml-anti-cheat - Available Commands"
	@echo "======================================="
	@echo "  make build           - Build the stats-processor binary into $(BIN_DIR)/"
	@echo "  make run-processor   - Run stats-processor from source (needs sidecar + ubi-go)"
	@echo "  make sidecar-run     - Run the Python inference sidecar on 127.0.0.1:9877"
	@echo ""
	@echo "API keys (for the Docker stack; append LOCAL=1 for make run-processor):"
	@echo "  make api-key add NAME=my-bot     - Create a key and print it"
	@echo "  make api-key remove NAME=my-bot  - Delete a key"
	@echo "  make api-key list                - Show every key"
	@echo ""
	@echo "  make fmt             - gofmt every package"
	@echo "  make vet             - go vet every package"
	@echo "  make test            - Run the test suite"
	@echo "  make test-cover      - Run tests and write coverage.html"
	@echo "  make check           - fmt + vet + test"
	@echo "  make tidy            - go mod tidy"
	@echo "  make clean           - Remove build output"
	@echo ""
	@echo "Docker:"
	@echo "  make docker-build    - Build all images"
	@echo "  make up              - Start the stack in the background"
	@echo "  make down            - Stop and remove containers (keeps images/volumes)"
	@echo "  make restart         - Restart the stack"
	@echo "  make docker-scope    - List what belongs to this project (safe, read-only)"
	@echo "  make docker-clean    - down + remove images this project built"
	@echo "  make docker-purge    - docker-clean + the redis-data volume (keeps API keys)"
	@echo "  make logs            - Follow all service logs"
	@echo "  make logs-processor  - Follow the public stats-processor logs"
	@echo "  make ps              - Show container status"
	@echo "  make console         - Shell into the stats-processor container"

## -------- local (no containers) --------

build:
	@mkdir -p $(BIN_DIR)
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o $(PROCESSOR_BIN) ./cmd/stats-processor
	@echo "Built $(PROCESSOR_BIN) (version $(VERSION))"

run-processor:
	ISAC_AI_SERVICE_URL=$(SIDECAR_URL) UBI_GO_URL=localhost $(GO) run ./cmd/stats-processor

sidecar-run:
	cd isac-ai-sidecar && ISAC_AI_MODEL_DIR=../isac-ai $(PY) -m uvicorn app:app --host 127.0.0.1 --port 9877

# make api-key add NAME=my-bot | make api-key remove NAME=my-bot | make api-key list
# Works on the Docker stack's keys, or on ./data (used by run-processor) with LOCAL=1.
ifeq ($(firstword $(MAKECMDGOALS)),api-key)
API_KEY_ACTION := $(wordlist 2,$(words $(MAKECMDGOALS)),$(MAKECMDGOALS))
# Only from the command line: some systems set NAME in the environment.
API_KEY_NAME   := $(if $(filter command,$(firstword $(origin NAME))),$(NAME))
ifeq ($(filter add remove list,$(API_KEY_ACTION)),)
$(error usage: make api-key add NAME=my-bot | make api-key remove NAME=my-bot | make api-key list)
endif
ifneq ($(words $(API_KEY_ACTION)),1)
$(error give one action and pass the name as NAME=my-bot)
endif
ifneq ($(API_KEY_ACTION),list)
ifeq ($(strip $(API_KEY_NAME)),)
$(error which key? make api-key $(API_KEY_ACTION) NAME=my-bot)
endif
endif
# The action is an argument, not a target of its own.
.PHONY: $(API_KEY_ACTION)
$(API_KEY_ACTION):
	@:
endif

# "run --rm" instead of "exec", so it also works while the stack is down.
api-key:
	@$(if $(LOCAL),$(GO) run ./cmd/stats-processor,docker compose run --rm --no-deps stats-processor stats-processor) \
		api-key $(API_KEY_ACTION) $(if $(filter add remove,$(API_KEY_ACTION)),"$(API_KEY_NAME)")

tidy:
	$(GO) mod tidy

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

test-cover:
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report written to coverage.html"

check: fmt vet test

clean:
	@rm -rf $(BIN_DIR) coverage.out coverage.html
	@echo "Build output removed"

## -------- docker --------

docker-build:
	docker compose build

up:
	docker compose up -d

down:
	docker compose down

restart:
	docker compose restart

# Read-only: shows exactly what this compose project owns before any teardown.
docker-scope:
	@echo "== containers =="
	@docker ps -a --filter label=com.docker.compose.project=$(COMPOSE_PROJECT) \
		--format 'table {{.Names}}\t{{.Image}}\t{{.Status}}'
	@echo ""
	@echo "== images =="
	@docker compose images
	@echo ""
	@echo "== volumes =="
	@docker volume ls --filter label=com.docker.compose.project=$(COMPOSE_PROJECT)

# As down, plus the images this project built. Use after a Dockerfile change.
docker-clean:
	docker compose down --rmi local --remove-orphans

# As docker-clean, plus the redis-data volume. This DELETES the cached responses
# and the saved Ubisoft session. The volume is named instead of using
# "down --volumes", which would delete the API keys too.
docker-purge: docker-clean
	-docker volume rm $(COMPOSE_PROJECT)_redis-data

logs:
	docker compose logs -f --tail=100

logs-processor:
	docker compose logs -f --tail=100 stats-processor

logs-sidecar:
	docker compose logs -f --tail=100 isac-ai-sidecar

logs-ubi:
	docker compose logs -f --tail=100 ubi-go

logs-redis:
	docker compose logs -f --tail=100 redis

ps:
	docker compose ps

console:
	docker exec -it $(CONTAINER_NAME) $(DOCKER_COMMAND)

.DEFAULT_GOAL := help
