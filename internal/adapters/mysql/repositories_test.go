package mysql

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	application "github.com/drdofx/voca-ewallet/internal/application/wallet"
	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
	drivermysql "github.com/go-sql-driver/mysql"
)

var walletColumns = []string{"id", "owner_id", "currency", "balance", "status", "created_at", "updated_at"}

func TestWalletRepositoryCreatesAndReadsExactDecimal(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	repo := NewWalletRepository(db)
	w := testDomainWallet(t, "wallet-1", "12.50", domain.StatusActive)
	mock.ExpectExec("INSERT INTO wallets").WithArgs(
		"wallet-1", "owner-wallet-1", "USD", "12.50", "ACTIVE", w.CreatedAt(), w.UpdatedAt(),
	).WillReturnResult(sqlmock.NewResult(1, 1))
	if err := repo.Create(context.Background(), w); err != nil {
		t.Fatal(err)
	}

	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, owner_id, currency, balance, status, created_at, updated_at FROM wallets WHERE id = ?")).
		WithArgs("wallet-1").WillReturnRows(sqlmock.NewRows(walletColumns).AddRow(
		"wallet-1", "owner-wallet-1", "USD", "12.50", "ACTIVE", w.CreatedAt(), w.UpdatedAt(),
	))
	got, err := repo.GetByID(context.Background(), "wallet-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Balance().String() != "12.50" || got.Currency().String() != "USD" {
		t.Fatalf("wallet = balance %s currency %s", got.Balance(), got.Currency())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWalletRepositoryMapsNotFoundAndDuplicate(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	repo := NewWalletRepository(db)
	mock.ExpectQuery("SELECT .* FROM wallets WHERE id = \\?").WithArgs("missing").WillReturnRows(sqlmock.NewRows(walletColumns))
	if _, err := repo.GetByID(context.Background(), "missing"); !errors.Is(err, application.ErrWalletNotFound) {
		t.Fatalf("GetByID error = %v", err)
	}
	w := testDomainWallet(t, "duplicate", "0.00", domain.StatusActive)
	mock.ExpectExec("INSERT INTO wallets").WillReturnError(&drivermysql.MySQLError{Number: 1062, Message: "duplicate"})
	if err := repo.Create(context.Background(), w); !errors.Is(err, application.ErrWalletAlreadyExists) {
		t.Fatalf("Create error = %v", err)
	}
}

func TestWalletRepositoryLocksManyInSortedOrder(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	repo := NewWalletRepository(db)
	for _, id := range []string{"wallet-a", "wallet-b"} {
		w := testDomainWallet(t, id, "1.00", domain.StatusActive)
		mock.ExpectQuery("SELECT .* FROM wallets WHERE id = \\? FOR UPDATE").WithArgs(id).
			WillReturnRows(sqlmock.NewRows(walletColumns).AddRow(id, w.OwnerID(), "USD", "1.00", "ACTIVE", w.CreatedAt(), w.UpdatedAt()))
	}
	got, err := repo.GetManyByIDForUpdate(context.Background(), []string{"wallet-b", "wallet-a"})
	if err != nil || len(got) != 2 {
		t.Fatalf("GetManyByIDForUpdate = %v, %v", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWalletRepositorySavesOneRow(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	repo := NewWalletRepository(db)
	w := testDomainWallet(t, "wallet-1", "9.00", domain.StatusSuspended)
	mock.ExpectExec("UPDATE wallets SET balance = \\?, status = \\?, updated_at = \\? WHERE id = \\?").
		WithArgs("9.00", "SUSPENDED", w.UpdatedAt(), "wallet-1").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.Save(context.Background(), w); err != nil {
		t.Fatal(err)
	}
}

func TestLedgerRepositoryAppendsListsAndSums(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	repo := NewLedgerRepository(db)
	usd, _ := domain.ParseCurrency("USD")
	amount, _ := domain.MoneyFromStored("10.00")
	balance, _ := domain.MoneyFromStored("10.00")
	now := time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC)
	in, _ := domain.NewLedgerEntry("entry-in", "operation", "wallet-b", domain.EntryTransferIn, amount, balance, usd, now)
	out, _ := domain.NewLedgerEntry("entry-out", "operation", "wallet-a", domain.EntryTransferOut, amount.Negate(), domain.ZeroMoney(), usd, now)
	mock.ExpectExec("INSERT INTO ledger_entries").WithArgs(
		"entry-out", "operation", "wallet-a", "TRANSFER_OUT", "-10.00", "0.00", "USD", now,
		"entry-in", "operation", "wallet-b", "TRANSFER_IN", "10.00", "10.00", "USD", now,
	).WillReturnResult(sqlmock.NewResult(1, 2))
	if err := repo.Append(context.Background(), out, in); err != nil {
		t.Fatal(err)
	}

	mock.ExpectQuery("SELECT .* FROM ledger_entries WHERE wallet_id = \\? ORDER BY created_at DESC, id DESC LIMIT \\?").
		WithArgs("wallet-b", 20).WillReturnRows(sqlmock.NewRows([]string{"id", "operation_id", "wallet_id", "entry_type", "amount", "balance_after", "currency", "created_at"}).
		AddRow("entry-in", "operation", "wallet-b", "TRANSFER_IN", "10.00", "10.00", "USD", now))
	entries, err := repo.ListByWallet(context.Background(), "wallet-b", application.LedgerCursor{}, 20)
	if err != nil || len(entries) != 1 || entries[0].Amount.String() != "10.00" {
		t.Fatalf("ListByWallet = %+v, %v", entries, err)
	}

	mock.ExpectQuery("SELECT COALESCE\\(SUM\\(amount\\), 0.00\\) FROM ledger_entries WHERE wallet_id = \\?").
		WithArgs("wallet-b").WillReturnRows(sqlmock.NewRows([]string{"sum"}).AddRow("10.00"))
	sum, err := repo.SumByWallet(context.Background(), "wallet-b")
	if err != nil || sum.String() != "10.00" {
		t.Fatalf("SumByWallet = %s, %v", sum, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLedgerRepositoryUsesStableCursor(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	repo := NewLedgerRepository(db)
	at := time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery("SELECT .*created_at < \\? OR \\(created_at = \\? AND id < \\?\\).*ORDER BY created_at DESC, id DESC LIMIT \\?").
		WithArgs("wallet", at, at, "entry-2", 10).
		WillReturnRows(sqlmock.NewRows([]string{"id", "operation_id", "wallet_id", "entry_type", "amount", "balance_after", "currency", "created_at"}))
	if _, err := repo.ListByWallet(context.Background(), "wallet", application.LedgerCursor{CreatedAt: at, ID: "entry-2"}, 10); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOperationRepositoryReservesFinalizesAndReplays(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	repo := NewOperationRepository(db)
	hash := [32]byte{1, 2, 3}
	op := application.Operation{ID: "operation", IdempotencyKey: "key", RequestHash: hash, Type: application.OperationTopUp, CreatedAt: time.Now().UTC()}
	mock.ExpectExec("INSERT INTO operations").WithArgs("operation", "key", hash[:], "TOPUP", op.CreatedAt).
		WillReturnResult(sqlmock.NewResult(1, 1))
	reservation, err := repo.Reserve(context.Background(), op)
	if err != nil || reservation.State != application.ReservationNew {
		t.Fatalf("Reserve = %+v, %v", reservation, err)
	}
	body := json.RawMessage(`{"data":"ok"}`)
	mock.ExpectExec("UPDATE operations SET response_status").WithArgs(200, []byte(body), "operation").
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.Finalize(context.Background(), "operation", application.StoredResponse{Status: 200, Body: body}); err != nil {
		t.Fatal(err)
	}

	mock.ExpectExec("INSERT INTO operations").WillReturnError(&drivermysql.MySQLError{Number: 1062, Message: "duplicate"})
	mock.ExpectQuery("SELECT request_hash, response_status, response_body FROM operations WHERE idempotency_key = \\?").
		WithArgs("key").WillReturnRows(sqlmock.NewRows([]string{"request_hash", "response_status", "response_body"}).AddRow(hash[:], 200, []byte(body)))
	reservation, err = repo.Reserve(context.Background(), op)
	if err != nil || reservation.State != application.ReservationExistingSameRequest || string(reservation.Response.Body) != string(body) {
		t.Fatalf("replay Reserve = %+v, %v", reservation, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOperationRepositoryDetectsConflictingHash(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	repo := NewOperationRepository(db)
	op := application.Operation{ID: "operation", IdempotencyKey: "key", RequestHash: [32]byte{1}, Type: application.OperationTopUp, CreatedAt: time.Now().UTC()}
	mock.ExpectExec("INSERT INTO operations").WillReturnError(&drivermysql.MySQLError{Number: 1062, Message: "duplicate"})
	mock.ExpectQuery("SELECT request_hash, response_status, response_body FROM operations WHERE idempotency_key = \\?").
		WithArgs("key").WillReturnRows(sqlmock.NewRows([]string{"request_hash", "response_status", "response_body"}).AddRow(make([]byte, 32), 200, []byte(`{"data":"old"}`)))
	reservation, err := repo.Reserve(context.Background(), op)
	if err != nil || reservation.State != application.ReservationExistingConflict {
		t.Fatalf("Reserve = %+v, %v", reservation, err)
	}
}

func testDomainWallet(t *testing.T, id, rawBalance string, status domain.Status) *domain.Wallet {
	t.Helper()
	usd, _ := domain.ParseCurrency("USD")
	balance, _ := domain.MoneyFromStored(rawBalance)
	now := time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC)
	w, err := domain.Rehydrate(id, "owner-"+id, usd, balance, status, now, now)
	if err != nil {
		t.Fatal(err)
	}
	return w
}
