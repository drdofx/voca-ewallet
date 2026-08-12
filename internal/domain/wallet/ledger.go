package wallet

import (
	"strings"
	"time"
)

type LedgerEntryType string

const (
	EntryTopUp       LedgerEntryType = "TOPUP"
	EntryPayment     LedgerEntryType = "PAYMENT"
	EntryTransferOut LedgerEntryType = "TRANSFER_OUT"
	EntryTransferIn  LedgerEntryType = "TRANSFER_IN"
)

type LedgerEntry struct {
	ID           string
	OperationID  string
	WalletID     string
	Type         LedgerEntryType
	Amount       Money
	BalanceAfter Money
	Currency     Currency
	CreatedAt    time.Time
}

func NewLedgerEntry(
	id, operationID, walletID string,
	entryType LedgerEntryType,
	amount, balanceAfter Money,
	walletCurrency Currency,
	createdAt time.Time,
) (LedgerEntry, error) {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(operationID) == "" || strings.TrimSpace(walletID) == "" {
		return LedgerEntry{}, invalidLedgerEntry("ledger identity is invalid")
	}
	if walletCurrency.String() == "" || createdAt.IsZero() || balanceAfter.Cmp(ZeroMoney()) < 0 || !balanceAfter.fitsStorage() {
		return LedgerEntry{}, invalidLedgerEntry("ledger state is invalid")
	}
	if !validEntryAmount(entryType, amount) || !amount.fitsStorage() {
		return LedgerEntry{}, invalidLedgerEntry("ledger amount has the wrong sign")
	}
	return LedgerEntry{
		ID:           id,
		OperationID:  operationID,
		WalletID:     walletID,
		Type:         entryType,
		Amount:       amount,
		BalanceAfter: balanceAfter,
		Currency:     walletCurrency,
		CreatedAt:    createdAt,
	}, nil
}

func validEntryAmount(entryType LedgerEntryType, amount Money) bool {
	sign := amount.Cmp(ZeroMoney())
	switch entryType {
	case EntryTopUp, EntryTransferIn:
		return sign > 0
	case EntryPayment, EntryTransferOut:
		return sign < 0
	default:
		return false
	}
}

func invalidLedgerEntry(message string) error {
	return newDomainError(CodeInvalidLedgerEntry, message)
}
