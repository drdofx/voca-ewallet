package wallet

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
)

func TestCreateWalletCreatesActiveZeroWallet(t *testing.T) {
	repos := newMutationRepos()
	executor := NewMutationExecutor(&fakeTransactor{repos: repos}, sequenceIDs("operation", "wallet"), fixedNow)
	service := NewCreateWallet(executor, sequenceIDs("wallet"), fixedNow)
	usd, _ := domain.ParseCurrency("USD")
	got, err := service.Execute(context.Background(), CreateWalletCommand{Meta: mutationMetaFor(OperationCreateWallet), OwnerID: "owner", Currency: usd})
	if err != nil || got.Status != 201 || repos.wallet.created == nil {
		t.Fatalf("Execute = %+v, %v, created=%v", got, err, repos.wallet.created)
	}
	if repos.wallet.created.Balance().String() != "0.00" || repos.wallet.created.Status() != domain.StatusActive || len(repos.ledger.entries) != 0 {
		t.Fatal("created wallet state or ledger is invalid")
	}
}

func TestTopUpCreatesPositiveLedgerAndRoundsExactly(t *testing.T) {
	repos := newMutationRepos()
	repos.wallet.current = activeTestApplicationWallet(t, "10.00")
	executor := NewMutationExecutor(&fakeTransactor{repos: repos}, sequenceIDs("operation"), fixedNow)
	service := NewTopUp(executor, sequenceIDs("ledger"), fixedNow)
	amount, _ := domain.ParseMoney("12.345")
	got, err := service.Execute(context.Background(), AmountCommand{Meta: mutationMetaFor(OperationTopUp), WalletID: "wallet", Amount: amount})
	if err != nil || got.Status != 200 || repos.wallet.current.Balance().String() != "22.35" {
		t.Fatalf("Execute = %+v, %v balance=%s", got, err, repos.wallet.current.Balance())
	}
	if len(repos.ledger.entries) != 1 || repos.ledger.entries[0].Type != domain.EntryTopUp || repos.ledger.entries[0].Amount.String() != "12.35" {
		t.Fatalf("ledger = %+v", repos.ledger.entries)
	}
}

func TestPayCreatesNegativeLedgerAndCanReachZero(t *testing.T) {
	repos := newMutationRepos()
	repos.wallet.current = activeTestApplicationWallet(t, "10.00")
	executor := NewMutationExecutor(&fakeTransactor{repos: repos}, sequenceIDs("operation"), fixedNow)
	service := NewPay(executor, sequenceIDs("ledger"), fixedNow)
	amount, _ := domain.ParseMoney("10.00")
	got, err := service.Execute(context.Background(), AmountCommand{Meta: mutationMetaFor(OperationPayment), WalletID: "wallet", Amount: amount})
	if err != nil || got.Status != 200 || repos.wallet.current.Balance().String() != "0.00" {
		t.Fatalf("Execute = %+v, %v balance=%s", got, err, repos.wallet.current.Balance())
	}
	if repos.ledger.entries[0].Amount.String() != "-10.00" || repos.ledger.entries[0].Type != domain.EntryPayment {
		t.Fatalf("ledger = %+v", repos.ledger.entries)
	}
}

func TestPayBusinessRejectionsAreStoredWithoutLedger(t *testing.T) {
	for name, wallet := range map[string]*domain.Wallet{
		"insufficient": activeTestApplicationWallet(t, "1.00"),
		"suspended":    suspendedTestApplicationWallet(t, "10.00"),
	} {
		t.Run(name, func(t *testing.T) {
			repos := newMutationRepos()
			repos.wallet.current = wallet
			executor := NewMutationExecutor(&fakeTransactor{repos: repos}, sequenceIDs("operation"), fixedNow)
			service := NewPay(executor, sequenceIDs("ledger"), fixedNow)
			amount, _ := domain.ParseMoney("10.00")
			got, err := service.Execute(context.Background(), AmountCommand{Meta: mutationMetaFor(OperationPayment), WalletID: "wallet", Amount: amount})
			if err != nil || got.Status != 422 || len(repos.ledger.entries) != 0 || repos.operations.finalized.Status != 422 {
				t.Fatalf("Execute = %+v, %v ledger=%d finalized=%d", got, err, len(repos.ledger.entries), repos.operations.finalized.Status)
			}
		})
	}
}

func TestSuspendIsIdempotent(t *testing.T) {
	repos := newMutationRepos()
	repos.wallet.current = suspendedTestApplicationWallet(t, "0.00")
	executor := NewMutationExecutor(&fakeTransactor{repos: repos}, sequenceIDs("operation"), fixedNow)
	service := NewSuspendWallet(executor, fixedNow)
	got, err := service.Execute(context.Background(), WalletCommand{Meta: mutationMetaFor(OperationSuspend), WalletID: "wallet"})
	if err != nil || got.Status != 200 || repos.wallet.saveCalls != 0 {
		t.Fatalf("Execute = %+v, %v saveCalls=%d", got, err, repos.wallet.saveCalls)
	}
}

func TestUnsuspendReactivatesWithoutLedgerEntry(t *testing.T) {
	repos := newMutationRepos()
	repos.wallet.current = suspendedTestApplicationWallet(t, "10.00")
	executor := NewMutationExecutor(&fakeTransactor{repos: repos}, sequenceIDs("operation"), fixedNow)
	service := NewUnsuspendWallet(executor, fixedNow)
	got, err := service.Execute(context.Background(), WalletCommand{Meta: mutationMetaFor(OperationUnsuspend), WalletID: "wallet"})
	if err != nil || got.Status != 200 || repos.wallet.current.Status() != domain.StatusActive || repos.wallet.saveCalls != 1 {
		t.Fatalf("Execute = %+v, %v status=%s saveCalls=%d", got, err, repos.wallet.current.Status(), repos.wallet.saveCalls)
	}
	if len(repos.ledger.entries) != 0 || repos.operations.finalized.Status != 200 {
		t.Fatalf("ledger=%d finalized=%d", len(repos.ledger.entries), repos.operations.finalized.Status)
	}
}

func TestUnsuspendIsIdempotentForActiveWallet(t *testing.T) {
	repos := newMutationRepos()
	repos.wallet.current = activeTestApplicationWallet(t, "10.00")
	executor := NewMutationExecutor(&fakeTransactor{repos: repos}, sequenceIDs("operation"), fixedNow)
	service := NewUnsuspendWallet(executor, fixedNow)
	got, err := service.Execute(context.Background(), WalletCommand{Meta: mutationMetaFor(OperationUnsuspend), WalletID: "wallet"})
	if err != nil || got.Status != 200 || repos.wallet.saveCalls != 0 {
		t.Fatalf("Execute = %+v, %v saveCalls=%d", got, err, repos.wallet.saveCalls)
	}
}

func TestMutationPersistenceFailureRollsBack(t *testing.T) {
	repos := newMutationRepos()
	repos.wallet.current = activeTestApplicationWallet(t, "10.00")
	repos.ledger.err = errors.New("insert failed")
	tx := &fakeTransactor{repos: repos}
	executor := NewMutationExecutor(tx, sequenceIDs("operation"), fixedNow)
	service := NewTopUp(executor, sequenceIDs("ledger"), fixedNow)
	amount, _ := domain.ParseMoney("1.00")
	_, err := service.Execute(context.Background(), AmountCommand{Meta: mutationMetaFor(OperationTopUp), WalletID: "wallet", Amount: amount})
	if err == nil || !tx.rolledBack || repos.operations.finalizedID != "" {
		t.Fatalf("error=%v rolledBack=%v finalized=%q", err, tx.rolledBack, repos.operations.finalizedID)
	}
}

func mutationMetaFor(operationType OperationType) MutationMeta {
	return MutationMeta{IdempotencyKey: "key", RequestHash: [32]byte{1}, OperationType: operationType}
}

func sequenceIDs(ids ...string) func() string {
	i := 0
	return func() string {
		if i >= len(ids) {
			return "generated"
		}
		id := ids[i]
		i++
		return id
	}
}

func activeTestApplicationWallet(t *testing.T, balance string) *domain.Wallet {
	t.Helper()
	usd, _ := domain.ParseCurrency("USD")
	money, _ := domain.MoneyFromStored(balance)
	w, err := domain.Rehydrate("wallet", "owner", usd, money, domain.StatusActive, fixedNow(), fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func suspendedTestApplicationWallet(t *testing.T, balance string) *domain.Wallet {
	t.Helper()
	w := activeTestApplicationWallet(t, balance)
	_ = w.Suspend(fixedNow())
	return w
}

type mutationRepos struct {
	wallet     *fakeWalletRepository
	operations *fakeOperationRepository
	ledger     *fakeLedgerRepository
}

func newMutationRepos() *mutationRepos {
	return &mutationRepos{wallet: &fakeWalletRepository{}, operations: &fakeOperationRepository{reservation: Reservation{State: ReservationNew}}, ledger: &fakeLedgerRepository{}}
}

func (r *mutationRepos) Wallets() WalletRepository       { return r.wallet }
func (r *mutationRepos) Operations() OperationRepository { return r.operations }
func (r *mutationRepos) Ledger() LedgerRepository        { return r.ledger }

type fakeWalletRepository struct {
	current   *domain.Wallet
	created   *domain.Wallet
	many      map[string]*domain.Wallet
	err       error
	saveCalls int
}

func (r *fakeWalletRepository) Create(_ context.Context, w *domain.Wallet) error {
	r.created = w
	return r.err
}
func (r *fakeWalletRepository) GetByID(context.Context, string) (*domain.Wallet, error) {
	if r.current == nil {
		return nil, ErrWalletNotFound
	}
	return r.current, r.err
}
func (r *fakeWalletRepository) GetByIDForUpdate(context.Context, string) (*domain.Wallet, error) {
	if r.current == nil {
		return nil, ErrWalletNotFound
	}
	return r.current, r.err
}
func (r *fakeWalletRepository) GetManyByIDForUpdate(context.Context, []string) (map[string]*domain.Wallet, error) {
	return r.many, r.err
}
func (r *fakeWalletRepository) Save(context.Context, *domain.Wallet) error {
	r.saveCalls++
	return r.err
}

type fakeLedgerRepository struct {
	entries   []domain.LedgerEntry
	err       error
	lastLimit int
}

func (r *fakeLedgerRepository) Append(_ context.Context, entries ...domain.LedgerEntry) error {
	if r.err != nil {
		return r.err
	}
	r.entries = append(r.entries, entries...)
	return nil
}
func (r *fakeLedgerRepository) ListByWallet(_ context.Context, _ string, _ LedgerCursor, limit int) ([]domain.LedgerEntry, error) {
	r.lastLimit = limit
	return r.entries, r.err
}
func (r *fakeLedgerRepository) SumByWallet(context.Context, string) (domain.Money, error) {
	return domain.ZeroMoney(), r.err
}

func responseErrorCode(t *testing.T, response StoredResponse) string {
	t.Helper()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(response.Body, &body); err != nil {
		t.Fatal(err)
	}
	return body.Error.Code
}
