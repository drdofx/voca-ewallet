//go:build integration

package integration_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"

	mysqladapter "github.com/drdofx/voca-ewallet/internal/adapters/mysql"
	application "github.com/drdofx/voca-ewallet/internal/application/wallet"
	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func TestConcurrentSpendingNeverOverdrawsAndReconciles(t *testing.T) {
	db, services := setup(t)
	walletID := createWallet(t, services, "owner-spend", "create-spend")
	mutateAmount(t, services.TopUp, walletID, "100.00", "topup-spend", application.OperationTopUp)

	start := make(chan struct{})
	statuses := make(chan int, 20)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			amount, _ := domain.ParseMoney("10.00")
			response, err := services.Pay(context.Background(), application.AmountCommand{
				Meta: meta(application.OperationPayment, "pay-"+string(rune('a'+i))), WalletID: walletID, Amount: amount,
			})
			if err != nil {
				statuses <- 0
				return
			}
			statuses <- response.Status
		}(i)
	}
	close(start)
	wg.Wait()
	close(statuses)
	success, rejected := 0, 0
	for status := range statuses {
		if status == 200 {
			success++
		} else if status == 422 {
			rejected++
		}
	}
	if success != 10 || rejected != 10 {
		t.Fatalf("success=%d rejected=%d", success, rejected)
	}
	assertWalletState(t, db, walletID, "0.00", "0.00", 11)
}

func TestConcurrentDuplicateTopUpMutatesOnce(t *testing.T) {
	db, services := setup(t)
	walletID := createWallet(t, services, "owner-duplicate", "create-duplicate")
	start := make(chan struct{})
	var wg sync.WaitGroup
	statuses := make(chan int, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			amount, _ := domain.ParseMoney("10.00")
			response, err := services.TopUp(context.Background(), application.AmountCommand{Meta: meta(application.OperationTopUp, "same-topup-key"), WalletID: walletID, Amount: amount})
			if err != nil {
				statuses <- 0
			} else {
				statuses <- response.Status
			}
		}()
	}
	close(start)
	wg.Wait()
	close(statuses)
	for status := range statuses {
		if status != 200 {
			t.Fatalf("duplicate status=%d", status)
		}
	}
	assertWalletState(t, db, walletID, "10.00", "10.00", 1)
}

func TestOpposingTransfersPreserveCombinedBalance(t *testing.T) {
	db, services := setup(t)
	a := createWallet(t, services, "owner-a", "create-a")
	b := createWallet(t, services, "owner-b", "create-b")
	mutateAmount(t, services.TopUp, a, "100.00", "topup-a", application.OperationTopUp)
	mutateAmount(t, services.TopUp, b, "100.00", "topup-b", application.OperationTopUp)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			source, destination := a, b
			if i%2 == 1 {
				source, destination = b, a
			}
			amount, _ := domain.ParseMoney("1.00")
			response, err := services.Transfer(context.Background(), application.TransferCommand{Meta: meta(application.OperationTransfer, "transfer-"+string(rune('a'+i))), SourceWalletID: source, DestinationWalletID: destination, Amount: amount})
			if err != nil || response.Status != 200 {
				t.Errorf("transfer %d status=%d err=%v", i, response.Status, err)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	var combined string
	if err := db.QueryRow(`SELECT CAST(SUM(balance) AS CHAR) FROM wallets WHERE id IN (?, ?)`, a, b).Scan(&combined); err != nil {
		t.Fatal(err)
	}
	if combined != "200.00" {
		t.Fatalf("combined balance=%s", combined)
	}
	assertReconciled(t, db, a)
	assertReconciled(t, db, b)
}

func TestTransactionRollsBackPartialDebit(t *testing.T) {
	db, services := setup(t)
	sourceID := createWallet(t, services, "owner-source", "create-source")
	destinationID := createWallet(t, services, "owner-destination", "create-destination")
	mutateAmount(t, services.TopUp, sourceID, "50.00", "topup-source", application.OperationTopUp)
	transactor := mysqladapter.NewTransactor(db, 3, 2*time.Second, zap.NewNop())
	sentinel := errors.New("fail after source save")
	err := transactor.WithinTransaction(context.Background(), func(repos application.RepositorySet) error {
		wallets, err := repos.Wallets().GetManyByIDForUpdate(context.Background(), []string{destinationID, sourceID})
		if err != nil {
			return err
		}
		amount, _ := domain.ParseMoney("10.00")
		if err := wallets[sourceID].DebitTransfer(amount, time.Now().UTC()); err != nil {
			return err
		}
		if err := repos.Wallets().Save(context.Background(), wallets[sourceID]); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("transaction error=%v", err)
	}
	assertWalletState(t, db, sourceID, "50.00", "50.00", 1)
}

func TestUnsuspendIsAuditedIdempotentAndRestoresMutations(t *testing.T) {
	db, services := setup(t)
	walletID := createWallet(t, services, "owner-unsuspend", "create-unsuspend")
	suspendCommand := application.WalletCommand{Meta: meta(application.OperationSuspend, "suspend-wallet"), WalletID: walletID}
	if response, err := services.Suspend(context.Background(), suspendCommand); err != nil || response.Status != 200 {
		t.Fatalf("suspend status=%d err=%v", response.Status, err)
	}

	unsuspendCommand := application.WalletCommand{Meta: meta(application.OperationUnsuspend, "unsuspend-wallet"), WalletID: walletID}
	first, err := services.Unsuspend(context.Background(), unsuspendCommand)
	if err != nil || first.Status != 200 || first.Replayed {
		t.Fatalf("first unsuspend=%+v err=%v", first, err)
	}
	replay, err := services.Unsuspend(context.Background(), unsuspendCommand)
	if err != nil || replay.Status != 200 || !replay.Replayed {
		t.Fatalf("replayed unsuspend=%+v err=%v", replay, err)
	}

	view, err := services.GetWallet(context.Background(), walletID)
	if err != nil || view.Status != string(domain.StatusActive) || view.Balance != "0.00" {
		t.Fatalf("wallet=%+v err=%v", view, err)
	}
	var operationCount, ledgerCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM operations WHERE operation_type = 'UNSUSPEND'`).Scan(&operationCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM ledger_entries WHERE wallet_id = ?`, walletID).Scan(&ledgerCount); err != nil {
		t.Fatal(err)
	}
	if operationCount != 1 || ledgerCount != 0 {
		t.Fatalf("unsuspend operations=%d ledger entries=%d", operationCount, ledgerCount)
	}

	mutateAmount(t, services.TopUp, walletID, "1.00", "topup-after-unsuspend", application.OperationTopUp)
	assertWalletState(t, db, walletID, "1.00", "1.00", 1)
}

func setup(t *testing.T) (*sql.DB, *application.Services) {
	t.Helper()
	dsn, enabled, err := testDatabaseDSNFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if !enabled {
		t.Skip("MYSQL_TEST_DATABASE is not set; integration tests are destructive and require an explicit test database")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	resetSchema(t, db)
	repos := mysqladapter.NewRepositorySet(db)
	transactor := mysqladapter.NewTransactor(db, 3, 3*time.Second, zap.NewNop())
	executor := application.NewMutationExecutor(transactor, uuid.NewString, time.Now)
	return db, application.NewServices(
		application.NewCreateWallet(executor, uuid.NewString, time.Now),
		application.NewTopUp(executor, uuid.NewString, time.Now),
		application.NewPay(executor, uuid.NewString, time.Now),
		application.NewTransfer(executor, uuid.NewString, time.Now),
		application.NewSuspendWallet(executor, time.Now),
		application.NewUnsuspendWallet(executor, time.Now),
		application.NewGetWallet(repos.Wallets()), application.NewListLedger(repos.Wallets(), repos.Ledger()),
	)
}

func resetSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, table := range []string{"ledger_entries", "operations", "wallets", "schema_migrations"} {
		_, _ = db.Exec("DROP TABLE IF EXISTS " + table)
	}
	files, err := filepath.Glob(filepath.Join("..", "..", "migrations", "*.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("apply %s: %v", file, err)
		}
	}
}

func createWallet(t *testing.T, services *application.Services, owner, key string) string {
	t.Helper()
	currency, _ := domain.ParseCurrency("USD")
	response, err := services.CreateWallet(context.Background(), application.CreateWalletCommand{Meta: meta(application.OperationCreateWallet, key), OwnerID: owner, Currency: currency})
	if err != nil || response.Status != 201 {
		t.Fatalf("create response=%s status=%d err=%v", response.Body, response.Status, err)
	}
	var body struct {
		Data struct {
			WalletID string `json:"wallet_id"`
		} `json:"data"`
	}
	if json.Unmarshal(response.Body, &body) != nil {
		t.Fatal("invalid create response")
	}
	return body.Data.WalletID
}

func mutateAmount(t *testing.T, execute func(context.Context, application.AmountCommand) (application.StoredResponse, error), walletID, raw, key string, operationType application.OperationType) {
	t.Helper()
	amount, _ := domain.ParseMoney(raw)
	response, err := execute(context.Background(), application.AmountCommand{Meta: meta(operationType, key), WalletID: walletID, Amount: amount})
	if err != nil || response.Status != 200 {
		t.Fatalf("mutation status=%d err=%v body=%s", response.Status, err, response.Body)
	}
}

func meta(operationType application.OperationType, key string) application.MutationMeta {
	return application.MutationMeta{IdempotencyKey: key, RequestHash: sha256.Sum256([]byte(string(operationType) + ":" + key)), OperationType: operationType}
}

func assertWalletState(t *testing.T, db *sql.DB, walletID, wantBalance, wantSum string, wantEntries int) {
	t.Helper()
	var balance, sum string
	var count int
	if err := db.QueryRow(`SELECT CAST(balance AS CHAR) FROM wallets WHERE id = ?`, walletID).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT CAST(COALESCE(SUM(amount), 0.00) AS CHAR), COUNT(*) FROM ledger_entries WHERE wallet_id = ?`, walletID).Scan(&sum, &count); err != nil {
		t.Fatal(err)
	}
	if balance != wantBalance || sum != wantSum || count != wantEntries {
		t.Fatalf("balance=%s sum=%s entries=%d", balance, sum, count)
	}
}

func assertReconciled(t *testing.T, db *sql.DB, walletID string) {
	t.Helper()
	var mismatch int
	if err := db.QueryRow(`SELECT balance <> (SELECT COALESCE(SUM(amount), 0.00) FROM ledger_entries WHERE wallet_id = wallets.id) FROM wallets WHERE id = ?`, walletID).Scan(&mismatch); err != nil {
		t.Fatal(err)
	}
	if mismatch != 0 {
		t.Fatalf("wallet %s does not reconcile", walletID)
	}
}
