// Package app runs a service's main function: it stops it on SIGTERM or SIGINT, and logs a failure to start or run
// at "fatal" before exiting with status 1, for Docker or Kubernetes to restart the process.
package app

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/logging"
)

// Environment is APP_ENV: "production" hardens the service (no API docs, secure cookies, no gRPC reflection), and
// "development" gives a terminal pretty logs.
type Environment string

const (
	Production  Environment = "production"
	Development Environment = "development"
)

// IsProduction is whether the service runs in production.
func (e Environment) IsProduction() bool { return e == Production }

// IsDevelopment is whether the service runs on a developer's machine.
func (e Environment) IsDevelopment() bool { return e == Development }

// Run calls run with a context that ends on SIGTERM or SIGINT, and exits with status 1 if it fails.
func Run(logger *slog.Logger, run func(ctx context.Context) error) {
	if err := runUntilSignal(run); err != nil {
		logger.Log(context.Background(), logging.LevelFatal, "Service failed", logging.Err(err))
		os.Exit(1)
	}

	logger.Info("Service stopped")
}

// runUntilSignal calls run with a context that ends on SIGTERM or SIGINT.
func runUntilSignal(run func(ctx context.Context) error) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}

	return nil
}
