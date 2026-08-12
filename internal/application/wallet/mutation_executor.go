package wallet

import (
	"context"
	"fmt"
	"time"
)

type MutationMeta struct {
	IdempotencyKey string
	RequestHash    [32]byte
	OperationType  OperationType
}

type MutationCallback func(context.Context, RepositorySet, string) (StoredResponse, error)

type MutationExecutor struct {
	transactor Transactor
	newID      func() string
	now        func() time.Time
}

func NewMutationExecutor(transactor Transactor, newID func() string, now func() time.Time) *MutationExecutor {
	return &MutationExecutor{transactor: transactor, newID: newID, now: now}
}

func (e *MutationExecutor) Execute(ctx context.Context, meta MutationMeta, callback MutationCallback) (StoredResponse, error) {
	var response StoredResponse
	err := e.transactor.WithinTransaction(ctx, func(repos RepositorySet) error {
		operation := Operation{
			ID:             e.newID(),
			IdempotencyKey: meta.IdempotencyKey,
			RequestHash:    meta.RequestHash,
			Type:           meta.OperationType,
			CreatedAt:      e.now().UTC(),
		}
		reservation, err := repos.Operations().Reserve(ctx, operation)
		if err != nil {
			return fmt.Errorf("reserve idempotency key: %w", err)
		}
		switch reservation.State {
		case ReservationExistingSameRequest:
			response = reservation.Response
			response.Replayed = true
			return nil
		case ReservationExistingConflict:
			return ErrIdempotencyKeyConflict
		case ReservationNew:
		default:
			return fmt.Errorf("unknown reservation state %d", reservation.State)
		}

		response, err = callback(ctx, repos, operation.ID)
		if err != nil {
			return err
		}
		if err := repos.Operations().Finalize(ctx, operation.ID, response); err != nil {
			return fmt.Errorf("finalize operation: %w", err)
		}
		return nil
	})
	if err != nil {
		return StoredResponse{}, err
	}
	return response, nil
}
