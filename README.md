# micro-grpc-template

A production-ready mono-repo template for two Go microservices communicating over gRPC, with full OpenTelemetry observability (traces, metrics, logs).

```
HTTP client
    │  POST /forward  (any JSON)
    ▼
┌──────────────┐   gRPC (Forward RPC)   ┌──────────────┐
│  Service A   │ ─────────────────────▶ │  Service B   │
│  :8080       │                        │  :50051 gRPC │
└──────────────┘                        │  :8081 HTTP  │
        │                               └──────────────┘
        │  OTLP gRPC                            │  OTLP gRPC
        ▼                                       ▼
┌──────────────────────────────────────────────────────┐
│              OpenTelemetry Collector                 │
│   → Jaeger (traces)   → Prometheus (metrics)        │
└──────────────────────────────────────────────────────┘
```

## Features

| Feature | Details |
|---|---|
| **Service A** | HTTP server — receives any JSON, injects `_service_version`, `_timestamp`, `_source`, then forwards to Service B via gRPC |
| **Service B** | gRPC server — stores the last 5 messages; HTTP UI at `/` to browse them (manual refresh) |
| **Observability** | Distributed traces, metrics, and structured logs via OpenTelemetry (OTLP gRPC) |
| **Containerised** | Multi-stage Dockerfiles; `docker compose up` spins the full stack |
| **CI** | GitHub Actions — proto lint, Go tests (matrix), golangci-lint, Docker build |
| **Release** | Tag a `v*.*.*` commit → images pushed to GHCR automatically |

---

## Quick start (Docker Compose)

> Requires: **Docker** with Compose v2

```bash
git clone https://github.com/dthuilot/micro-grpc-template.git
cd micro-grpc-template
docker compose up --build
```

| Service | URL |
|---|---|
| Service A (forward endpoint) | http://localhost:8080/forward |
| Service B (last messages UI) | http://localhost:8081 |
| Service B (last messages JSON) | http://localhost:8081/messages |
| Jaeger UI | http://localhost:16686 |
| Prometheus UI | http://localhost:9090 |

Send a test message:

```bash
curl -s -X POST http://localhost:8080/forward \
  -H 'Content-Type: application/json' \
  -d '{"user":"alice","event":"login","ip":"1.2.3.4"}' | jq
```

Then open http://localhost:8081 and click **Refresh** to see it appear.

---

## Local development

### Prerequisites

| Tool | Purpose |
|---|---|
| Go 1.22+ | Build & test |
| `protoc` | Proto code generation |
| `golangci-lint` | Linting |

Install `protoc` on macOS: `brew install protobuf`
Install `golangci-lint`: see https://golangci-lint.run/usage/install/

### Setup

```bash
# Generate Go code from .proto files and download dependencies
make generate
go mod tidy        # first time only — generates go.sum

# Build both binaries
make build

# Run tests
make test

# Lint
make lint
```

### Running locally (without Docker)

Start the OTel collector (optional, services work without it):

```bash
docker compose up otel-collector jaeger prometheus -d
```

Terminal 1 — Service B:

```bash
GRPC_PORT=50051 \
HTTP_PORT=8081 \
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317 \
OTEL_EXPORTER_OTLP_INSECURE=true \
./bin/service-b
```

Terminal 2 — Service A:

```bash
HTTP_PORT=8080 \
SERVICE_B_GRPC_ADDR=localhost:50051 \
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317 \
OTEL_EXPORTER_OTLP_INSECURE=true \
./bin/service-a
```

---

## API reference

### Service A

| Method | Path | Body | Description |
|---|---|---|---|
| `POST` | `/forward` | Any JSON object | Enriches and forwards to Service B |
| `GET` | `/healthz` | — | Health check |

**Injected fields** (added to every forwarded payload):

| Field | Example |
|---|---|
| `_service_version` | `"v1.2.0"` |
| `_timestamp` | `"2024-06-01T12:00:00.000Z"` |
| `_source` | `"service-a"` |

**Response** `202 Accepted`:

```json
{"id": "a3f9b2c1d4e5f607", "status": "ok"}
```

### Service B

| Method | Path | Description |
|---|---|---|
| `GET` | `/` | HTML page — last 5 messages (manual refresh) |
| `GET` | `/messages` | JSON array of last 5 messages |
| `GET` | `/healthz` | Health check |

---

## Configuration (environment variables)

### Service A

| Variable | Default | Description |
|---|---|---|
| `HTTP_PORT` | `8080` | Inbound HTTP port |
| `SERVICE_B_GRPC_ADDR` | `localhost:50051` | Service B gRPC address |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `localhost:4317` | OTel collector gRPC endpoint |
| `OTEL_EXPORTER_OTLP_INSECURE` | `false` | Skip TLS for OTLP |

### Service B

| Variable | Default | Description |
|---|---|---|
| `GRPC_PORT` | `50051` | gRPC listen port |
| `HTTP_PORT` | `8081` | HTTP listen port |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `localhost:4317` | OTel collector gRPC endpoint |
| `OTEL_EXPORTER_OTLP_INSECURE` | `false` | Skip TLS for OTLP |

---

## Repository structure

```
.
├── cmd/
│   ├── service-a/main.go        # Service A entrypoint
│   └── service-b/main.go        # Service B entrypoint
├── internal/
│   ├── servicea/
│   │   ├── forwarder/           # gRPC client (forwards to Service B)
│   │   └── server/              # HTTP server (inbound JSON)
│   ├── serviceb/
│   │   ├── server/              # gRPC + HTTP servers
│   │   └── store/               # In-memory circular buffer (last 5 msgs)
│   └── telemetry/               # OTel SDK setup (traces, metrics, logs)
├── proto/message/v1/            # Protobuf service definition
├── gen/                         # Generated Go code (git-ignored; run make generate)
├── deployments/
│   ├── service-a/Dockerfile
│   └── service-b/Dockerfile
├── otel-collector/config.yaml   # OTel Collector pipeline config
├── prometheus/prometheus.yml    # Prometheus scrape config
├── docker-compose.yml
├── Makefile
└── .github/workflows/
    ├── ci.yml                   # PR checks
    └── release.yml              # Tag → GHCR push
```

---

## Makefile targets

```
make generate        Generate Go code from .proto files
make build           Build both binaries (runs generate first)
make test            Run tests with race detector and coverage
make lint            Run golangci-lint
make docker-build    Build Docker images
make docker-up       Start full stack (foreground)
make docker-up-detach Start full stack (background)
make docker-down     Stop and remove containers
make docker-logs     Tail container logs
make clean           Remove gen/ and bin/
```

---

## Adding a new field to the proto

1. Edit `proto/message/v1/message.proto` — add fields using new field numbers.
2. Run `make generate`.
3. Update `internal/servicea/server/http.go` and/or `internal/serviceb/server/grpc.go`.
4. Run `make test` and open a PR — the proto breaking-change lint will catch backwards-incompatible modifications automatically.
