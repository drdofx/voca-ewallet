package mysql

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	drivermysql "github.com/go-sql-driver/mysql"
	"go.uber.org/zap"
)

func TestTransactorRollsBackCallbackError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectRollback()

	want := errors.New("stop")
	tx := NewTransactor(db, 3, time.Second, zap.NewNop())
	err = tx.WithinTransaction(context.Background(), func(RepositorySet) error { return want })
	if !errors.Is(err, want) {
		t.Fatalf("WithinTransaction error = %v, want %v", err, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTransactorCommitsSuccessfulCallback(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectCommit()

	tx := NewTransactor(db, 3, time.Second, zap.NewNop())
	if err := tx.WithinTransaction(context.Background(), func(RepositorySet) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTransactorCancelsCallbackPastTimeout(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectRollback()

	tx := NewTransactor(db, 3, time.Millisecond, zap.NewNop())
	err := tx.WithinTransaction(context.Background(), func(_ RepositorySet) error {
		time.Sleep(10 * time.Millisecond)
		return nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("WithinTransaction error = %v, want deadline exceeded", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTransactorRetriesDeadlock(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectRollback()
	mock.ExpectBegin()
	mock.ExpectCommit()

	attempts := 0
	tx := NewTransactor(db, 3, time.Second, zap.NewNop())
	tx.sleep = func(context.Context, time.Duration) error { return nil }
	err := tx.WithinTransaction(context.Background(), func(RepositorySet) error {
		attempts++
		if attempts == 1 {
			return &drivermysql.MySQLError{Number: 1213, Message: "deadlock"}
		}
		return nil
	})
	if err != nil || attempts != 2 {
		t.Fatalf("WithinTransaction error = %v, attempts = %d", err, attempts)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTransactorReturnsExhaustedAfterThreeLockTimeouts(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	for range 3 {
		mock.ExpectBegin()
		mock.ExpectRollback()
	}

	attempts := 0
	tx := NewTransactor(db, 3, time.Second, zap.NewNop())
	tx.sleep = func(context.Context, time.Duration) error { return nil }
	err := tx.WithinTransaction(context.Background(), func(RepositorySet) error {
		attempts++
		return &drivermysql.MySQLError{Number: 1205, Message: "lock wait timeout"}
	})
	if !errors.Is(err, ErrTransactionRetryExhausted) || attempts != 3 {
		t.Fatalf("WithinTransaction error = %v, attempts = %d", err, attempts)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
