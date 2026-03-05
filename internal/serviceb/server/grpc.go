// Package server contains the gRPC and HTTP servers for Service B.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	messagev1 "github.com/dthuilot/micro-grpc-template/gen/proto/message/v1"
	"github.com/dthuilot/micro-grpc-template/internal/serviceb/store"
)

// GRPCServer implements the MessageForwarderService gRPC service.
type GRPCServer struct {
	messagev1.UnimplementedMessageForwarderServiceServer
	store           *store.Store
	logger          *slog.Logger
	messagesCounter metric.Int64Counter
}

// NewGRPCServer creates a GRPCServer wired to the given store and logger.
func NewGRPCServer(s *store.Store, logger *slog.Logger) (*GRPCServer, error) {
	meter := otel.Meter("service-b")

	counter, err := meter.Int64Counter(
		"service_b.messages_received_total",
		metric.WithDescription("Total number of messages forwarded and received by Service B"),
		metric.WithUnit("{message}"),
	)
	if err != nil {
		return nil, fmt.Errorf("creating messages_received counter: %w", err)
	}

	return &GRPCServer{
		store:           s,
		logger:          logger,
		messagesCounter: counter,
	}, nil
}

// Forward implements MessageForwarderService.Forward.
func (s *GRPCServer) Forward(ctx context.Context, req *messagev1.ForwardRequest) (*messagev1.ForwardResponse, error) {
	if !json.Valid(req.Payload) {
		return nil, status.Error(codes.InvalidArgument, "payload must be valid JSON")
	}

	msg := s.store.Add(req.Payload)

	s.messagesCounter.Add(ctx, 1,
		metric.WithAttributes(attribute.String("service", "service-b")),
	)

	s.logger.InfoContext(ctx, "message received",
		slog.String("message_id", msg.ID),
		slog.Int("payload_bytes", len(req.Payload)),
	)

	return &messagev1.ForwardResponse{
		Id:     msg.ID,
		Status: "ok",
	}, nil
}
