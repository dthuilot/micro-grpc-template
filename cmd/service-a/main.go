// Package main is the entrypoint for Service A.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"

	"github.com/dthuilot/micro-grpc-template/internal/servicea/forwarder"
	"github.com/dthuilot/micro-grpc-template/internal/servicea/server"
	"github.com/dthuilot/micro-grpc-template/internal/telemetry"
)

// version is injected at build time via -ldflags="-X main.version=<tag>".
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	httpPort := getEnv("HTTP_PORT", "8080")
	serviceBAddr := getEnv("SERVICE_B_GRPC_ADDR", "localhost:50051")

	// --- Telemetry ---
	shutdown, err := telemetry.Setup(ctx, "service-a", version)
	if err != nil {
		slog.Error("telemetry setup failed — continuing without OTel", "error", err)
	}

	logger := otelslog.NewLogger("service-a")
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

	// --- gRPC client (Forwarder) ---
	fwd, err := forwarder.New(serviceBAddr)
	if err != nil {
		logger.Error("failed to create gRPC forwarder", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer func() { _ = fwd.Close() }()

	// --- HTTP server ---
	httpSrv, err := server.NewHTTPServer(version, fwd, logger)
	if err != nil {
		logger.Error("failed to create HTTP server", slog.String("error", err.Error()))
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:         ":" + httpPort,
		Handler:      httpSrv.Handler(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Info("service-a HTTP server listening", slog.String("addr", srv.Addr), slog.String("version", version))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server error", slog.String("error", err.Error()))
			stop()
		}
	}()

	// Block until signal.
	<-ctx.Done()
	logger.Info("shutting down service-a")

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
