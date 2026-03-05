// Package main is the entrypoint for Service B.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"

	messagev1 "github.com/dthuilot/micro-grpc-template/gen/proto/message/v1"
	grpcsrv "github.com/dthuilot/micro-grpc-template/internal/serviceb/server"
	"github.com/dthuilot/micro-grpc-template/internal/serviceb/store"
	"github.com/dthuilot/micro-grpc-template/internal/telemetry"
)

// version is injected at build time via -ldflags="-X main.version=<tag>".
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	grpcPort := getEnv("GRPC_PORT", "50051")
	httpPort := getEnv("HTTP_PORT", "8081")

	// --- Telemetry ---
	shutdown, err := telemetry.Setup(ctx, "service-b", version)
	if err != nil {
		slog.Error("telemetry setup failed — continuing without OTel", "error", err)
	}

	logger := otelslog.NewLogger("service-b")
	slog.SetDefault(logger)

	if shutdown != nil {
		defer func() {
			shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := shutdown(shutCtx); err != nil {
				logger.Error("telemetry shutdown error", slog.String("error", err.Error()))
			}
		}()
	}

	// --- Shared store ---
	msgStore := store.New()

	// --- gRPC server ---
	grpcImpl, err := grpcsrv.NewGRPCServer(msgStore, logger)
	if err != nil {
		logger.Error("failed to create gRPC server impl", slog.String("error", err.Error()))
		os.Exit(1)
	}

	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
	)
	messagev1.RegisterMessageForwarderServiceServer(grpcServer, grpcImpl)

	lis, err := (&net.ListenConfig{}).Listen(ctx, "tcp", ":"+grpcPort)
	if err != nil {
		logger.Error("failed to listen on gRPC port", slog.String("error", err.Error()))
		os.Exit(1)
	}

	go func() {
		logger.Info("service-b gRPC server listening", slog.String("addr", lis.Addr().String()), slog.String("version", version))
		if err := grpcServer.Serve(lis); err != nil {
			logger.Error("gRPC server error", slog.String("error", err.Error()))
			stop()
		}
	}()

	// --- HTTP server ---
	httpSrv := grpcsrv.NewHTTPServer(msgStore, logger)

	srv := &http.Server{
		Addr:         ":" + httpPort,
		Handler:      httpSrv.Handler(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Info("service-b HTTP server listening", slog.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server error", slog.String("error", err.Error()))
			stop()
		}
	}()

	// Block until signal.
	<-ctx.Done()
	logger.Info("shutting down service-b")

	grpcServer.GracefulStop()

	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		logger.Error("HTTP server shutdown error", slog.String("error", err.Error()))
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
