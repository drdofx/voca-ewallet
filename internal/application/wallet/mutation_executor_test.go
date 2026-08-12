package wallet

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestMutationExecutorNewRequestFinalizesCallbackResponse(t *testing.T) {
	repos := &fakeRepositorySet{operations: &fakeOperationRepository{reservation: Reservation{State: ReservationNew}}}
	executor := NewMutationExecutor(&fakeTransactor{repos: repos}, func() string { return "operation-1" }, fixedNow)
	called := 0
	want := StoredResponse{Status: 201, Body: json.RawMessage(`{"data":"created"}`)}
	got, err := executor.Execute(context.Background(), mutationMeta(), func(context.Context, RepositorySet, string) (StoredResponse, error) {
		called++
		return want, nil
	})
	if err != nil || got.Status != want.Status || string(got.Body) != string(want.Body) || called != 1 {
		t.Fatalf("Execute = %+v, %v; callback calls=%d", got, err, called)
	}
	if repos.operations.finalizedID != "operation-1" || repos.operations.finalized.Status != 201 {
		t.Fatalf("finalized = %s %+v", repos.operations.finalizedID, repos.operations.finalized)
	}
}

func TestMutationExecutorReplaysSameRequestWithoutCallback(t *testing.T) {
	cached := StoredResponse{Status: 200, Body: json.RawMessage(`{"data":"cached"}`)}
	repos := &fakeRepositorySet{operations: &fakeOperationRepository{reservation: Reservation{State: ReservationExistingSameRequest, Response: cached}}}
	executor := NewMutationExecutor(&fakeTransactor{repos: repos}, func() string { return "unused" }, fixedNow)
	got, err := executor.Execute(context.Background(), mutationMeta(), func(context.Context, RepositorySet, string) (StoredResponse, error) {
		t.Fatal("callback must not run")
		return StoredResponse{}, nil
	})
	if err != nil || string(got.Body) != string(cached.Body) || !got.Replayed {
		t.Fatalf("Execute = %+v, %v", got, err)
	}
}

func TestMutationExecutorRejectsConflictingKey(t *testing.T) {
	repos := &fakeRepositorySet{operations: &fakeOperationRepository{reservation: Reservation{State: ReservationExistingConflict}}}
	executor := NewMutationExecutor(&fakeTransactor{repos: repos}, func() string { return "unused" }, fixedNow)
	_, err := executor.Execute(context.Background(), mutationMeta(), func(context.Context, RepositorySet, string) (StoredResponse, error) {
		t.Fatal("callback must not run")
		return StoredResponse{}, nil
	})
	if !errors.Is(err, ErrIdempotencyKeyConflict) {
		t.Fatalf("Execute error = %v", err)
	}
}

func TestMutationExecutorCommitsBusinessRejection(t *testing.T) {
	repos := &fakeRepositorySet{operations: &fakeOperationRepository{reservation: Reservation{State: ReservationNew}}}
	executor := NewMutationExecutor(&fakeTransactor{repos: repos}, func() string { return "operation" }, fixedNow)
	want := StoredResponse{Status: 422, Body: json.RawMessage(`{"error":"INSUFFICIENT_BALANCE"}`)}
	got, err := executor.Execute(context.Background(), mutationMeta(), func(context.Context, RepositorySet, string) (StoredResponse, error) { return want, nil })
	if err != nil || got.Status != 422 || repos.operations.finalized.Status != 422 {
		t.Fatalf("Execute = %+v, %v; finalized=%+v", got, err, repos.operations.finalized)
	}
}

func TestMutationExecutorRollsBackInfrastructureFailure(t *testing.T) {
	repos := &fakeRepositorySet{operations: &fakeOperationRepository{reservation: Reservation{State: ReservationNew}}}
	want := errors.New("database unavailable")
	tx := &fakeTransactor{repos: repos}
	executor := NewMutationExecutor(tx, func() string { return "operation" }, fixedNow)
	_, err := executor.Execute(context.Background(), mutationMeta(), func(context.Context, RepositorySet, string) (StoredResponse, error) {
		return StoredResponse{}, want
	})
	if !errors.Is(err, want) || !tx.rolledBack || repos.operations.finalizedID != "" {
		t.Fatalf("Execute error=%v rolledBack=%v finalized=%q", err, tx.rolledBack, repos.operations.finalizedID)
	}
}

func mutationMeta() MutationMeta {
	return MutationMeta{IdempotencyKey: "key", RequestHash: [32]byte{1}, OperationType: OperationTopUp}
}

func fixedNow() time.Time { return time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC) }

type fakeTransactor struct {
	repos      RepositorySet
	rolledBack bool
}

func (f *fakeTransactor) WithinTransaction(ctx context.Context, fn func(RepositorySet) error) error {
	err := fn(f.repos)
	f.rolledBack = err != nil
	return err
}

type fakeRepositorySet struct {
	operations *fakeOperationRepository
}

func (f *fakeRepositorySet) Wallets() WalletRepository       { return nil }
func (f *fakeRepositorySet) Operations() OperationRepository { return f.operations }
func (f *fakeRepositorySet) Ledger() LedgerRepository        { return nil }

type fakeOperationRepository struct {
	reservation Reservation
	reserveErr  error
	finalizeErr error
	finalizedID string
	finalized   StoredResponse
}

func (f *fakeOperationRepository) Reserve(context.Context, Operation) (Reservation, error) {
	return f.reservation, f.reserveErr
}

func (f *fakeOperationRepository) Finalize(_ context.Context, id string, response StoredResponse) error {
	f.finalizedID, f.finalized = id, response
	return f.finalizeErr
}
