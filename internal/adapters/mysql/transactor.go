package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	application "github.com/drdofx/voca-ewallet/internal/application/wallet"
	"go.uber.org/zap"
)

var ErrTransactionRetryExhausted = errors.New("transaction retry exhausted")

type RepositorySet = application.RepositorySet

type Transactor struct {
	db          *sql.DB
	maxAttempts int
	timeout     time.Duration
	logger      *zap.Logger
	factory     func(DBTX) RepositorySet
	sleep       func(context.Context, time.Duration) error
}

func NewTransactor(db *sql.DB, maxAttempts int, timeout time.Duration, logger *zap.Logger) *Transactor {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Transactor{
		db:          db,
		maxAttempts: maxAttempts,
		timeout:     timeout,
		logger:      logger,
		factory:     NewRepositorySet,
		sleep:       sleepWithContext,
	}
}

func (t *Transactor) WithinTransaction(ctx context.Context, fn func(RepositorySet) error) error {
	for attempt := 1; attempt <= t.maxAttempts; attempt++ {
		err := t.runAttempt(ctx, fn)
		if err == nil {
			return nil
		}
		if !isTransientTransactionError(err) {
			return err
		}
		if attempt == t.maxAttempts {
			return fmt.Errorf("%w: %v", ErrTransactionRetryExhausted, err)
		}
		t.logger.Warn("retrying transient transaction failure", zap.Int("attempt", attempt), zap.Error(err))
		if err := t.sleep(ctx, retryDelay(attempt)); err != nil {
			return err
		}
	}
	return ErrTransactionRetryExhausted
}

func (t *Transactor) runAttempt(parent context.Context, fn func(RepositorySet) error) error {
	ctx, cancel := context.WithTimeout(parent, t.timeout)
	defer cancel()

	tx, err := t.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	if err := fn(t.factory(tx)); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			return errors.Join(err, fmt.Errorf("rollback transaction: %w", rollbackErr))
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return nil
}

func retryDelay(attempt int) time.Duration {
	base := time.Duration(attempt*10) * time.Millisecond
	return base + time.Duration(rand.IntN(10))*time.Millisecond
}

func sleepWithContext(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
