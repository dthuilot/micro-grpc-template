// Package server provides the HTTP server for Service A.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	messagev1 "github.com/dthuilot/micro-grpc-template/gen/proto/message/v1"
)

const maxBodyBytes = 1 << 20 // 1 MiB

// Forwarder is the interface used to send the enriched payload to Service B.
type Forwarder interface {
	Forward(ctx context.Context, payload []byte) (*messagev1.ForwardResponse, error)
}

// HTTPServer is Service A's inbound HTTP server.
type HTTPServer struct {
	version    string
	forwarder  Forwarder
	logger     *slog.Logger
	mux        *http.ServeMux
	fwdCounter metric.Int64Counter
}

// NewHTTPServer creates and wires the HTTP server.
func NewHTTPServer(version string, fwd Forwarder, logger *slog.Logger) (*HTTPServer, error) {
	meter := otel.Meter("service-a")

	counter, err := meter.Int64Counter(
		"service_a.messages_forwarded_total",
		metric.WithDescription("Total number of messages forwarded to Service B"),
		metric.WithUnit("{message}"),
	)
	if err != nil {
		return nil, fmt.Errorf("creating forwarded counter: %w", err)
	}

	s := &HTTPServer{
		version:    version,
		forwarder:  fwd,
		logger:     logger,
		mux:        http.NewServeMux(),
		fwdCounter: counter,
	}

	s.mux.Handle("POST /forward", otelhttp.NewHandler(http.HandlerFunc(s.handleForward), "POST /forward"))
	s.mux.Handle("GET /healthz", http.HandlerFunc(s.handleHealth))

	return s, nil
}

// Handler returns the http.Handler to pass to http.Server.
func (s *HTTPServer) Handler() http.Handler {
	return s.mux
}

// handleForward receives arbitrary JSON, enriches it, and forwards to Service B.
func (s *HTTPServer) handleForward(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
	if err != nil {
		http.Error(w, "failed to read request body", http.StatusBadRequest)
		return
	}

	// Validate: body must be a JSON object so we can inject fields.
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(w, "request body must be a valid JSON object", http.StatusBadRequest)
		return
	}

	// Inject metadata fields.
	payload["_service_version"] = s.version
	payload["_timestamp"] = time.Now().UTC().Format(time.RFC3339Nano)
	payload["_source"] = "service-a"

	enriched, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "failed to encode enriched payload", http.StatusInternalServerError)
		return
	}

	resp, err := s.forwarder.Forward(ctx, enriched)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to forward message", slog.String("error", err.Error()))
		http.Error(w, "failed to forward message to service-b", http.StatusBadGateway)
		return
	}

	s.fwdCounter.Add(ctx, 1,
		metric.WithAttributes(attribute.String("status", resp.Status)),
	)

	s.logger.InfoContext(ctx, "message forwarded",
		slog.String("message_id", resp.Id),
		slog.Int("original_bytes", len(body)),
		slog.Int("enriched_bytes", len(enriched)),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"id":     resp.Id,
		"status": resp.Status,
	})
}

func (s *HTTPServer) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
