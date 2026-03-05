.DEFAULT_GOAL := help

# ─── Variables ────────────────────────────────────────────────────────────────
MODULE        := github.com/dthuilot/micro-grpc-template
GOFLAGS       ?=
SERVICE_VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS_A     := -ldflags="-w -s -X main.version=$(SERVICE_VERSION)"
LDFLAGS_B     := -ldflags="-w -s -X main.version=$(SERVICE_VERSION)"

GOPATH        := $(shell go env GOPATH)
export PATH   := $(GOPATH)/bin:$(PATH)

PROTO_FILES   := $(shell find proto -name '*.proto')
GEN_DIR       := gen

PROTOC_GEN_GO_VERSION      := v1.34.2
PROTOC_GEN_GO_GRPC_VERSION := v1.4.0

# ─── Help ─────────────────────────────────────────────────────────────────────
.PHONY: help
help: ## Show this help message
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
	  awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

# ─── Code generation ──────────────────────────────────────────────────────────
.PHONY: install-tools
install-tools: ## Install protoc plugins (requires protoc on PATH)
	go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VERSION)

.PHONY: generate
generate: install-tools ## Generate Go code from .proto files
	@mkdir -p $(GEN_DIR)
	protoc \
	  --go_out=$(GEN_DIR) \
	  --go_opt=paths=source_relative \
	  --go-grpc_out=$(GEN_DIR) \
	  --go-grpc_opt=paths=source_relative \
	  $(PROTO_FILES)
	@echo "Proto generation done → $(GEN_DIR)/"

# ─── Build ────────────────────────────────────────────────────────────────────
.PHONY: build
build: generate tidy ## Build both service binaries into ./bin/
	@mkdir -p bin
	go build $(LDFLAGS_A) -o bin/service-a ./cmd/service-a
	go build $(LDFLAGS_B) -o bin/service-b ./cmd/service-b
	@echo "Binaries: bin/service-a  bin/service-b"

.PHONY: tidy
tidy: ## Run go mod tidy
	go mod tidy

# ─── Test & Lint ──────────────────────────────────────────────────────────────
.PHONY: test
test: generate ## Run all unit tests
	go test -race -coverprofile=coverage.txt -covermode=atomic ./...

.PHONY: test-coverage
test-coverage: test ## Open the coverage report in the browser
	go tool cover -html=coverage.txt

.PHONY: lint
lint: generate ## Run golangci-lint (install separately: https://golangci-lint.run)
	golangci-lint run ./...

# ─── Docker ───────────────────────────────────────────────────────────────────
.PHONY: docker-build
docker-build: ## Build Docker images for both services
	docker compose build --build-arg SERVICE_VERSION=$(SERVICE_VERSION)

.PHONY: docker-up
docker-up: ## Start the full stack (services + observability)
	SERVICE_VERSION=$(SERVICE_VERSION) docker compose up --build

.PHONY: docker-up-detach
docker-up-detach: ## Start the full stack in the background
	SERVICE_VERSION=$(SERVICE_VERSION) docker compose up --build -d

.PHONY: docker-down
docker-down: ## Stop and remove containers
	docker compose down

.PHONY: docker-logs
docker-logs: ## Tail logs from all containers
	docker compose logs -f

# ─── Clean ────────────────────────────────────────────────────────────────────
.PHONY: clean
clean: ## Remove generated code and binaries
	rm -rf bin/ $(GEN_DIR)/ coverage.txt
