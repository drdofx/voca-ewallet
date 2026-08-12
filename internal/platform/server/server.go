package server

import (
	"context"
	"errors"
	"fmt"

	"github.com/drdofx/voca-ewallet/internal/platform/config"
	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"
)

func FiberConfig(cfg config.Config) fiber.Config {
	return fiber.Config{ReadTimeout: cfg.ReadTimeout, WriteTimeout: cfg.WriteTimeout, IdleTimeout: cfg.IdleTimeout}
}

func Run(ctx context.Context, app *fiber.App, cfg config.Config, logger *zap.Logger) error {
	listenErrors := make(chan error, 1)
	go func() { listenErrors <- app.Listen(cfg.HTTPAddress, fiber.ListenConfig{DisableStartupMessage: true}) }()
	select {
	case err := <-listenErrors:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
		logger.Info("shutting down HTTP server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := app.ShutdownWithContext(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		err := <-listenErrors
		if err != nil && !errors.Is(err, fiber.ErrNotRunning) {
			return fmt.Errorf("listen after shutdown: %w", err)
		}
		return nil
	}
}
