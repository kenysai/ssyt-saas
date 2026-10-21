package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dgt-saas/backend/internal/app"
	"github.com/dgt-saas/backend/internal/infra/config"
	"github.com/dgt-saas/backend/internal/infra/logger"
	"go.uber.org/zap"
)

func main() {
	// Load config
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Initialize logger
	log := logger.New(cfg.Env)
	defer log.Sync()
	// Make zap.L() (used by middleware/response/services) write to the real logger.
	zap.ReplaceGlobals(log)

	// Bootstrap application
	application, err := app.Bootstrap(cfg, log)
	if err != nil {
		log.Fatal("Failed to bootstrap application", zap.Error(err))
	}

	// Create HTTP server. These timeouts suit ordinary JSON requests. Routes that take a long upload or stream a
	// long answer (resume intake, SSE) replace them per request: middleware.UploadLimits for the read and
	// write deadline, sse.Open for the write deadline of each frame.
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Port),
		Handler:      application.Router.Engine,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 120 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		log.Info("Starting server", zap.Int("port", cfg.Port), zap.String("env", cfg.Env))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("Server failed", zap.Error(err))
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info("Shutting down server...")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Error("Server forced to shutdown", zap.Error(err))
	}

	// Close connections
	if err := application.Close(); err != nil {
		log.Error("Failed to close connections", zap.Error(err))
	}

	log.Info("Server exited")
}
