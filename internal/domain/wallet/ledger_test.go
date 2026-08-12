package wallet

import (
	"testing"
	"time"
)

func TestNewLedgerEntryAcceptsValidSignedMovements(t *testing.T) {
	t.Parallel()
	usd, _ := ParseCurrency("USD")
	positive, _ := MoneyFromStored("10.00")
	negative := positive.Negate()
	balance, _ := MoneyFromStored("90.00")
	now := time.Now().UTC()

	tests := []struct {
		entryType LedgerEntryType
		amount    Money
	}{
		{EntryTopUp, positive},
		{EntryTransferIn, positive},
		{EntryPayment, negative},
		{EntryTransferOut, negative},
	}
	for _, tt := range tests {
		entry, err := NewLedgerEntry("entry-1", "operation-1", "wallet-1", tt.entryType, tt.amount, balance, usd, now)
		if err != nil {
			t.Fatalf("NewLedgerEntry(%s) error = %v", tt.entryType, err)
		}
		if entry.Amount.String() != tt.amount.String() || entry.Type != tt.entryType || entry.Currency != usd {
			t.Fatalf("entry mismatch: %+v", entry)
		}
	}
}

func TestNewLedgerEntryRejectsInvalidMovement(t *testing.T) {
	t.Parallel()
	usd, _ := ParseCurrency("USD")
	positive, _ := MoneyFromStored("1.00")
	negative := positive.Negate()
	zero := ZeroMoney()
	now := time.Now().UTC()

	tests := []struct {
		name      string
		entryType LedgerEntryType
		amount    Money
		balance   Money
		currency  Currency
	}{
		{name: "zero amount", entryType: EntryTopUp, amount: zero, balance: positive, currency: usd},
		{name: "positive payment", entryType: EntryPayment, amount: positive, balance: zero, currency: usd},
		{name: "negative topup", entryType: EntryTopUp, amount: negative, balance: zero, currency: usd},
		{name: "negative balance", entryType: EntryPayment, amount: negative, balance: negative, currency: usd},
		{name: "empty currency", entryType: EntryTopUp, amount: positive, balance: positive, currency: Currency{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewLedgerEntry("entry", "op", "wallet", tt.entryType, tt.amount, tt.balance, tt.currency, now); !IsCode(err, CodeInvalidLedgerEntry) {
				t.Fatalf("error = %v, want %s", err, CodeInvalidLedgerEntry)
			}
		})
	}
}
