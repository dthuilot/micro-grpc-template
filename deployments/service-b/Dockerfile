# syntax=docker/dockerfile:1

# ─── Stage 1: Proto code generation ───────────────────────────────────────────
FROM golang:1.22-alpine AS proto-gen

RUN apk add --no-cache protobuf

# Install protoc plugins
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.34.2 && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.4.0

WORKDIR /workspace
COPY proto ./proto

RUN mkdir -p gen/proto/message/v1 && \
    protoc \
      --go_out=gen \
      --go_opt=paths=source_relative \
      --go-grpc_out=gen \
      --go-grpc_opt=paths=source_relative \
      proto/message/v1/message.proto

# ─── Stage 2: Build ───────────────────────────────────────────────────────────
FROM golang:1.22-alpine AS builder

ARG SERVICE_VERSION=dev
ENV CGO_ENABLED=0 GOOS=linux GOFLAGS=-mod=mod

WORKDIR /app

# Download dependencies first (layer-cached separately from source)
COPY go.mod ./
RUN go mod download

# Copy source and generated proto
COPY . .
COPY --from=proto-gen /workspace/gen ./gen

RUN go build \
      -ldflags="-w -s -X main.version=${SERVICE_VERSION}" \
      -o /bin/service-b \
      ./cmd/service-b

# ─── Stage 3: Runtime ─────────────────────────────────────────────────────────
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /bin/service-b /bin/service-b

EXPOSE 8081 50051

ENTRYPOINT ["/bin/service-b"]
