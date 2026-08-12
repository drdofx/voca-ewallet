package httpapi

import (
	"context"
	"errors"

	mysqladapter "github.com/drdofx/voca-ewallet/internal/adapters/mysql"
	application "github.com/drdofx/voca-ewallet/internal/application/wallet"
	"github.com/gofiber/fiber/v3"
)

func writeApplicationError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, application.ErrWalletNotFound):
		return writeError(c, 404, "WALLET_NOT_FOUND", "wallet was not found")
	case errors.Is(err, application.ErrWalletAlreadyExists):
		return writeError(c, 409, "WALLET_ALREADY_EXISTS", "wallet already exists for owner and currency")
	case errors.Is(err, application.ErrIdempotencyKeyConflict):
		return writeError(c, 409, "IDEMPOTENCY_KEY_REUSED", "idempotency key was used with a different request")
	case errors.Is(err, application.ErrInvalidCursor):
		return writeError(c, 400, "INVALID_CURSOR", "ledger cursor is invalid")
	case errors.Is(err, application.ErrInvalidLimit):
		return writeError(c, 400, "INVALID_LIMIT", "ledger limit must be between 1 and 100")
	case errors.Is(err, mysqladapter.ErrTransactionRetryExhausted):
		c.Locals("internal_error", err)
		return writeError(c, 503, "TRANSACTION_RETRY_EXHAUSTED", "transaction could not be completed")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		c.Locals("internal_error", err)
		return writeError(c, 503, "SERVICE_UNAVAILABLE", "request could not be completed")
	default:
		c.Locals("internal_error", err)
		return writeError(c, 500, "INTERNAL_ERROR", "an internal error occurred")
	}
}
