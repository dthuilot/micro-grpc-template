// Package forwarder provides a gRPC client that forwards enriched payloads to Service B.
package forwarder

import (
	"context"
	"fmt"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	messagev1 "github.com/dthuilot/micro-grpc-template/gen/proto/message/v1"
)

// Forwarder wraps the MessageForwarderService gRPC client.
type Forwarder struct {
	conn   *grpc.ClientConn
	client messagev1.MessageForwarderServiceClient
}

// New dials Service B at addr and returns a Forwarder.
// The connection is instrumented with OpenTelemetry.
// Call Close when done.
func New(addr string) (*Forwarder, error) {
	conn, err := grpc.NewClient(
		addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("dialing service-b at %s: %w", addr, err)
	}

	return &Forwarder{
		conn:   conn,
		client: messagev1.NewMessageForwarderServiceClient(conn),
	}, nil
}

// Forward sends a JSON payload to Service B.
func (f *Forwarder) Forward(ctx context.Context, payload []byte) (*messagev1.ForwardResponse, error) {
	return f.client.Forward(ctx, &messagev1.ForwardRequest{Payload: payload})
}

// Close releases the underlying gRPC connection.
func (f *Forwarder) Close() error {
	return f.conn.Close()
}
