package httpapi

import (
	"context"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func RequestID() fiber.Handler {
	return func(c fiber.Ctx) error {
		requestID := c.Get("X-Request-ID")
		if !validRequestID(requestID) {
			requestID = uuid.NewString()
		}
		c.Locals("request_id", requestID)
		c.Set("X-Request-ID", requestID)
		return c.Next()
	}
}

func Recovery(logger *zap.Logger) fiber.Handler {
	return func(c fiber.Ctx) (err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("panic recovered", zap.Any("panic", recovered), zap.String("request_id", requestIDFrom(c)), zap.Stack("stack"))
				err = writeError(c, 500, "INTERNAL_ERROR", "an internal error occurred")
			}
		}()
		return c.Next()
	}
}

func AccessLog(logger *zap.Logger) fiber.Handler {
	return func(c fiber.Ctx) (err error) {
		started := time.Now()
		defer func() {
			fields := []zap.Field{
				zap.String("request_id", requestIDFrom(c)),
				zap.String("method", c.Method()),
				zap.String("route", c.Route().Path),
				zap.Int("status", c.Response().StatusCode()),
				zap.Duration("latency", time.Since(started)),
			}
			if err != nil {
				fields = append(fields, zap.Error(err))
			}
			if operationID, ok := c.Locals("operation_id").(string); ok {
				fields = append(fields, zap.String("operation_id", operationID))
			}
			if errorCode, ok := c.Locals("error_code").(string); ok {
				fields = append(fields, zap.String("error_code", errorCode))
			}
			if internalErr, ok := c.Locals("internal_error").(error); ok {
				fields = append(fields, zap.Error(internalErr))
			}
			if c.Response().StatusCode() >= 500 || err != nil {
				logger.Error("request completed", fields...)
			} else {
				logger.Info("request completed", fields...)
			}
		}()
		err = c.Next()
		return err
	}
}

type Pinger interface{ PingContext(context.Context) error }

func RegisterHealth(app *fiber.App, pinger Pinger, timeout time.Duration) {
	app.Get("/health/live", func(c fiber.Ctx) error { return writeData(c, 200, fiber.Map{"status": "ok"}) })
	app.Get("/health/ready", func(c fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), timeout)
		defer cancel()
		if err := pinger.PingContext(ctx); err != nil {
			return writeError(c, 503, "NOT_READY", "database is unavailable")
		}
		return writeData(c, 200, fiber.Map{"status": "ready"})
	})
}

func validRequestID(value string) bool {
	if len(value) < 1 || len(value) > 128 {
		return false
	}
	for i := range value {
		if value[i] < 0x21 || value[i] > 0x7e {
			return false
		}
	}
	return true
}

func requestIDFrom(c fiber.Ctx) string { return fmt.Sprint(c.Locals("request_id")) }
