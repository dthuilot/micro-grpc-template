# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
# Code generation (requires protoc on PATH: brew install protobuf on macOS)
make generate         # Generate Go from .proto files (also installs protoc plugins)

# Build
make build            # generate + tidy + compile both binaries to bin/
make tidy             # go mod tidy

# Test & lint
make test             # go test -race -coverprofile=coverage.txt ./...
make test-coverage    # open coverage report in browser
make lint             # golangci-lint run ./...

# Run a single test package
go test -race ./internal/serviceb/store/...

# Docker
make docker-up        # full stack (services + otel-collector + jaeger + prometheus)
make docker-up-detach # same, background
make docker-down
make docker-logs

make clean            # remove bin/ gen/ coverage.txt
```

### Running locally without Docker

Start observability stack first (optional):
```bash
docker compose up otel-collector jaeger prometheus -d
```

Service B (start first — gRPC server):
```bash
GRPC_PORT=50051 HTTP_PORT=8081 \
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317 OTEL_EXPORTER_OTLP_INSECURE=true \
./bin/service-b
```

Service A:
```bash
HTTP_PORT=8080 SERVICE_B_GRPC_ADDR=localhost:50051 \
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317 OTEL_EXPORTER_OTLP_INSECURE=true \
./bin/service-a
```

## Architecture

Two microservices in a mono-repo (`github.com/dthuilot/micro-grpc-template`):

```
HTTP client -> Service A (:8080) --gRPC--> Service B (:50051 gRPC / :8081 HTTP)
                   |                              |
                   +--------- OTLP gRPC ----------+
                                   |
                        OTel Collector -> Jaeger + Prometheus
```

**Service A** (`cmd/service-a`, `internal/servicea/`): HTTP server that accepts any JSON at `POST /forward`, injects `_service_version`, `_timestamp`, `_source` fields, then calls Service B via gRPC.

**Service B** (`cmd/service-b`, `internal/serviceb/`): gRPC server that stores the last 5 messages in a thread-safe circular buffer (`internal/serviceb/store/messages.go`) and exposes them via HTTP at `/` (HTML) and `/messages` (JSON).

**Proto** (`proto/message/v1/message.proto`): Single `MessageForwarder` service with one RPC `Forward(ForwardRequest) -> ForwardResponse`. Generated code goes into `gen/` (git-ignored); always run `make generate` before building.

**Telemetry** (`internal/telemetry/setup.go`): Shared OTel SDK init — traces, metrics, and logs all exported via OTLP gRPC. Uses `semconv/v1.26.0`.

**Dockerfiles** (`deployments/service-{a,b}/Dockerfile`): Multi-stage builds — proto-gen stage -> build stage -> distroless runtime. Use `GOFLAGS=-mod=mod` to handle stale go.sum.

## OTel version pinning — do not change

The OTel Go log SDK has a breaking API change between minor versions. These exact versions must stay consistent (see go.mod):
- `otel/log v0.7.0`, `sdk/log v0.7.0`, `otlploggrpc v0.7.0`
- `otel v1.31.0`, `sdk v1.31.0`, `sdk/metric v1.31.0`
- `contrib/bridges/otelslog v0.6.0`

Mixing `sdk/log v0.5.0` with `otel/log v0.7.0` causes an incompatible `Logger.Enabled` signature error.

## Proto changes

1. Edit `proto/message/v1/message.proto` (add fields with new field numbers — never reuse old ones).
2. `make generate`
3. Update `internal/servicea/server/http.go` and/or `internal/serviceb/server/grpc.go`.
4. CI enforces proto breaking-change detection via `buf` against the `main` branch.

## Linters

Enabled: `errcheck`, `govet`, `staticcheck`, `unused`, `gofmt`, `goimports`, `misspell`, `revive`, `bodyclose`, `noctx`, `exhaustive`. The `gen/` directory is excluded. Local import prefix for `goimports`: `github.com/dthuilot/micro-grpc-template`.
