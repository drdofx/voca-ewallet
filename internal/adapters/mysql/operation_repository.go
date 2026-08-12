package mysql

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	application "github.com/drdofx/voca-ewallet/internal/application/wallet"
)

type OperationRepository struct {
	db DBTX
}

func NewOperationRepository(db DBTX) *OperationRepository {
	return &OperationRepository{db: db}
}

func (r *OperationRepository) Reserve(ctx context.Context, operation application.Operation) (application.Reservation, error) {
	_, err := r.db.ExecContext(ctx, `INSERT INTO operations (id, idempotency_key, request_hash, operation_type, created_at) VALUES (?, ?, ?, ?, ?)`,
		operation.ID, operation.IdempotencyKey, operation.RequestHash[:], string(operation.Type), operation.CreatedAt)
	if err == nil {
		return application.Reservation{State: application.ReservationNew}, nil
	}
	if !isDuplicateKey(err) {
		return application.Reservation{}, fmt.Errorf("insert operation: %w", err)
	}

	var storedHash []byte
	var status sql.NullInt64
	var body []byte
	err = r.db.QueryRowContext(ctx, `SELECT request_hash, response_status, response_body FROM operations WHERE idempotency_key = ?`, operation.IdempotencyKey).
		Scan(&storedHash, &status, &body)
	if err != nil {
		return application.Reservation{}, fmt.Errorf("read existing operation: %w", err)
	}
	if !bytes.Equal(storedHash, operation.RequestHash[:]) {
		return application.Reservation{State: application.ReservationExistingConflict}, nil
	}
	if !status.Valid || !json.Valid(body) {
		return application.Reservation{}, errors.New("existing operation is not finalized")
	}
	return application.Reservation{
		State:    application.ReservationExistingSameRequest,
		Response: application.StoredResponse{Status: int(status.Int64), Body: append(json.RawMessage(nil), body...)},
	}, nil
}

func (r *OperationRepository) Finalize(ctx context.Context, id string, response application.StoredResponse) error {
	if response.Status < 100 || response.Status > 599 || !json.Valid(response.Body) {
		return errors.New("operation response is invalid")
	}
	result, err := r.db.ExecContext(ctx, `UPDATE operations SET response_status = ?, response_body = ? WHERE id = ? AND response_status IS NULL`,
		response.Status, []byte(response.Body), id)
	if err != nil {
		return fmt.Errorf("update operation response: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read operation update result: %w", err)
	}
	if affected != 1 {
		return errors.New("operation was not finalized exactly once")
	}
	return nil
}
