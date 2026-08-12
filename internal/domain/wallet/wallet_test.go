package wallet

import (
	"testing"
	"time"
)

func TestWalletNewStartsActiveAtZero(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 12, 1, 2, 3, 0, time.UTC)
	usd, _ := ParseCurrency("USD")
	w, err := New("wallet-1", "owner-1", usd, now)
	if err != nil {
		t.Fatal(err)
	}
	if w.Balance().String() != "0.00" || w.Status() != StatusActive {
		t.Fatalf("new wallet = balance %s status %s", w.Balance(), w.Status())
	}
	if w.ID() != "wallet-1" || w.OwnerID() != "owner-1" || w.Currency() != usd {
		t.Fatal("new wallet did not retain identity")
	}
}

func TestWalletTopUpAndPayExactly(t *testing.T) {
	t.Parallel()
	w := activeTestWallet(t, "10.10")
	topup, _ := ParseMoney("0.20")
	paid, _ := ParseMoney("10.30")
	changed := time.Now().UTC()
	if err := w.TopUp(topup, changed); err != nil {
		t.Fatal(err)
	}
	if got := w.Balance().String(); got != "10.30" {
		t.Fatalf("balance after topup = %s", got)
	}
	if err := w.Pay(paid, changed.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := w.Balance().String(); got != "0.00" {
		t.Fatalf("balance after exact payment = %s", got)
	}
}

func TestWalletInsufficientBalanceLeavesStateUnchanged(t *testing.T) {
	t.Parallel()
	w := activeTestWallet(t, "1.00")
	beforeBalance, beforeUpdated := w.Balance(), w.UpdatedAt()
	amount, _ := ParseMoney("1.01")
	if err := w.Pay(amount, beforeUpdated.Add(time.Hour)); !IsCode(err, CodeInsufficientFunds) {
		t.Fatalf("Pay error = %v", err)
	}
	if w.Balance().Cmp(beforeBalance) != 0 || !w.UpdatedAt().Equal(beforeUpdated) {
		t.Fatal("failed payment changed wallet state")
	}
}

func TestWalletSuspendedRejectsEveryMoneyMutation(t *testing.T) {
	t.Parallel()
	amount, _ := ParseMoney("1.00")
	mutations := map[string]func(*Wallet) error{
		"topup":  func(w *Wallet) error { return w.TopUp(amount, time.Now()) },
		"pay":    func(w *Wallet) error { return w.Pay(amount, time.Now()) },
		"credit": func(w *Wallet) error { return w.CreditTransfer(amount, time.Now()) },
		"debit":  func(w *Wallet) error { return w.DebitTransfer(amount, time.Now()) },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			w := activeTestWallet(t, "10.00")
			_ = w.Suspend(time.Now())
			beforeBalance, beforeUpdated := w.Balance(), w.UpdatedAt()
			if err := mutate(w); !IsCode(err, CodeWalletSuspended) {
				t.Fatalf("mutation error = %v", err)
			}
			if w.Balance().Cmp(beforeBalance) != 0 || !w.UpdatedAt().Equal(beforeUpdated) {
				t.Fatal("rejected mutation changed suspended wallet")
			}
		})
	}
}

func TestWalletSuspendIsIdempotent(t *testing.T) {
	t.Parallel()
	w := activeTestWallet(t, "0.00")
	first := time.Now().UTC()
	if err := w.Suspend(first); err != nil {
		t.Fatal(err)
	}
	if err := w.Suspend(first.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !w.UpdatedAt().Equal(first) {
		t.Fatal("second suspend changed updated timestamp")
	}
}

func TestWalletUnsuspendReactivatesWallet(t *testing.T) {
	t.Parallel()
	w := activeTestWallet(t, "10.00")
	suspendedAt := w.UpdatedAt().Add(time.Hour)
	if err := w.Suspend(suspendedAt); err != nil {
		t.Fatal(err)
	}
	unsuspendedAt := suspendedAt.Add(time.Hour)
	if err := w.Unsuspend(unsuspendedAt); err != nil {
		t.Fatal(err)
	}
	if w.Status() != StatusActive || !w.UpdatedAt().Equal(unsuspendedAt) || w.Balance().String() != "10.00" {
		t.Fatalf("unsuspended wallet status=%s updated=%s balance=%s", w.Status(), w.UpdatedAt(), w.Balance())
	}
}

func TestWalletUnsuspendIsIdempotent(t *testing.T) {
	t.Parallel()
	w := activeTestWallet(t, "10.00")
	before := w.UpdatedAt()
	if err := w.Unsuspend(before.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if w.Status() != StatusActive || !w.UpdatedAt().Equal(before) {
		t.Fatalf("active wallet changed status=%s updated=%s", w.Status(), w.UpdatedAt())
	}
}

func TestWalletRehydrateRetainsCurrencyAndState(t *testing.T) {
	t.Parallel()
	eur, _ := ParseCurrency("EUR")
	balance, _ := MoneyFromStored("42.50")
	created := time.Now().UTC().Add(-time.Hour)
	updated := created.Add(time.Minute)
	w, err := Rehydrate("wallet-2", "owner-2", eur, balance, StatusSuspended, created, updated)
	if err != nil {
		t.Fatal(err)
	}
	if w.Currency() != eur || w.Balance().String() != "42.50" || w.Status() != StatusSuspended {
		t.Fatal("rehydrated wallet state mismatch")
	}
}

func TestWalletRejectsBalanceOverflow(t *testing.T) {
	t.Parallel()
	w := activeTestWallet(t, "999999999999999999.99")
	amount, _ := ParseMoney("0.01")
	if err := w.TopUp(amount, time.Now()); !IsCode(err, CodeAmountOutOfRange) {
		t.Fatalf("TopUp error = %v, want overflow", err)
	}
}

func activeTestWallet(t *testing.T, rawBalance string) *Wallet {
	t.Helper()
	usd, _ := ParseCurrency("USD")
	balance, err := MoneyFromStored(rawBalance)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC)
	w, err := Rehydrate("wallet-1", "owner-1", usd, balance, StatusActive, now, now)
	if err != nil {
		t.Fatal(err)
	}
	return w
}
