package wallet

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
)

func TestTransferMovesFundsAndCreatesTwoEntries(t *testing.T) {
	source := activeNamedWallet(t, "source", "USD", "100.00")
	destination := activeNamedWallet(t, "destination", "USD", "20.00")
	repos := newMutationRepos()
	repos.wallet.many = map[string]*domain.Wallet{"source": source, "destination": destination}
	executor := NewMutationExecutor(&fakeTransactor{repos: repos}, sequenceIDs("operation"), fixedNow)
	service := NewTransfer(executor, sequenceIDs("out", "in"), fixedNow)
	amount, _ := domain.ParseMoney("30.00")
	got, err := service.Execute(context.Background(), TransferCommand{Meta: mutationMetaFor(OperationTransfer), SourceWalletID: "source", DestinationWalletID: "destination", Amount: amount})
	if err != nil || got.Status != 200 || source.Balance().String() != "70.00" || destination.Balance().String() != "50.00" {
		t.Fatalf("Execute=%+v err=%v source=%s destination=%s", got, err, source.Balance(), destination.Balance())
	}
	if len(repos.ledger.entries) != 2 || repos.ledger.entries[0].Type != domain.EntryTransferOut || repos.ledger.entries[1].Type != domain.EntryTransferIn {
		t.Fatalf("ledger=%+v", repos.ledger.entries)
	}
}

func TestTransferRejectsInvalidBusinessStatesBeforeMutation(t *testing.T) {
	tests := []struct {
		name                    string
		source, destination     *domain.Wallet
		sourceID, destinationID string
		wantCode                string
	}{
		{name: "same wallet", sourceID: "same", destinationID: "same", wantCode: domain.CodeSameWalletTransfer},
		{name: "currency mismatch", source: activeNamedWallet(t, "source", "USD", "10.00"), destination: activeNamedWallet(t, "destination", "EUR", "10.00"), sourceID: "source", destinationID: "destination", wantCode: domain.CodeCurrencyMismatch},
		{name: "source suspended", source: suspendedNamedWallet(t, "source", "USD", "10.00"), destination: activeNamedWallet(t, "destination", "USD", "10.00"), sourceID: "source", destinationID: "destination", wantCode: domain.CodeWalletSuspended},
		{name: "destination suspended", source: activeNamedWallet(t, "source", "USD", "10.00"), destination: suspendedNamedWallet(t, "destination", "USD", "10.00"), sourceID: "source", destinationID: "destination", wantCode: domain.CodeWalletSuspended},
		{name: "insufficient", source: activeNamedWallet(t, "source", "USD", "1.00"), destination: activeNamedWallet(t, "destination", "USD", "10.00"), sourceID: "source", destinationID: "destination", wantCode: domain.CodeInsufficientFunds},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repos := newMutationRepos()
			if tt.source != nil {
				repos.wallet.many = map[string]*domain.Wallet{tt.sourceID: tt.source, tt.destinationID: tt.destination}
			}
			executor := NewMutationExecutor(&fakeTransactor{repos: repos}, sequenceIDs("operation"), fixedNow)
			service := NewTransfer(executor, sequenceIDs("out", "in"), fixedNow)
			amount, _ := domain.ParseMoney("10.00")
			got, err := service.Execute(context.Background(), TransferCommand{Meta: mutationMetaFor(OperationTransfer), SourceWalletID: tt.sourceID, DestinationWalletID: tt.destinationID, Amount: amount})
			if err != nil || got.Status != 422 || responseErrorCode(t, got) != tt.wantCode || len(repos.ledger.entries) != 0 {
				t.Fatalf("Execute=%+v err=%v code=%s", got, err, responseErrorCode(t, got))
			}
		})
	}
}

func TestGetWalletReturnsExactView(t *testing.T) {
	repo := &fakeWalletRepository{current: activeTestApplicationWallet(t, "42.50")}
	got, err := NewGetWallet(repo).Execute(context.Background(), "wallet")
	if err != nil || got.Balance != "42.50" || got.Currency != "USD" {
		t.Fatalf("Execute=%+v err=%v", got, err)
	}
}

func TestCursorRoundTripAndValidation(t *testing.T) {
	want := LedgerCursor{CreatedAt: time.Date(2026, 8, 12, 1, 2, 3, 456000000, time.UTC), ID: "entry"}
	encoded := EncodeCursor(want.CreatedAt, want.ID)
	got, err := DecodeCursor(encoded)
	if err != nil || !got.CreatedAt.Equal(want.CreatedAt) || got.ID != want.ID {
		t.Fatalf("round trip=%+v err=%v", got, err)
	}
	if _, err := DecodeCursor("not-base64"); err == nil {
		t.Fatal("invalid cursor accepted")
	}
}

func TestListLedgerUsesDefaultAndRejectsOversizeLimit(t *testing.T) {
	wallets := &fakeWalletRepository{current: activeTestApplicationWallet(t, "0.00")}
	repo := &fakeLedgerRepository{}
	service := NewListLedger(wallets, repo)
	if _, err := service.Execute(context.Background(), "wallet", "", 0); err != nil || repo.lastLimit != 20 {
		t.Fatalf("default limit=%d err=%v", repo.lastLimit, err)
	}
	if _, err := service.Execute(context.Background(), "wallet", "", 101); err == nil {
		t.Fatal("limit over 100 accepted")
	}
}

func TestListLedgerRejectsMissingWallet(t *testing.T) {
	service := NewListLedger(&fakeWalletRepository{}, &fakeLedgerRepository{})
	if _, err := service.Execute(context.Background(), "missing", "", 20); !errors.Is(err, ErrWalletNotFound) {
		t.Fatalf("Execute error=%v", err)
	}
}

func activeNamedWallet(t *testing.T, id, currencyRaw, balanceRaw string) *domain.Wallet {
	t.Helper()
	currency, _ := domain.ParseCurrency(currencyRaw)
	balance, _ := domain.MoneyFromStored(balanceRaw)
	w, err := domain.Rehydrate(id, "owner-"+id, currency, balance, domain.StatusActive, fixedNow(), fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func suspendedNamedWallet(t *testing.T, id, currencyRaw, balanceRaw string) *domain.Wallet {
	t.Helper()
	w := activeNamedWallet(t, id, currencyRaw, balanceRaw)
	_ = w.Suspend(fixedNow())
	return w
}
