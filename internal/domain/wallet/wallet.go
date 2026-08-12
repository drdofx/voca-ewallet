package wallet

import (
	"strings"
	"time"
)

type Status string

const (
	StatusActive    Status = "ACTIVE"
	StatusSuspended Status = "SUSPENDED"
)

type Wallet struct {
	id        string
	ownerID   string
	currency  Currency
	balance   Money
	status    Status
	createdAt time.Time
	updatedAt time.Time
}

func New(id, ownerID string, currency Currency, now time.Time) (*Wallet, error) {
	return Rehydrate(id, ownerID, currency, ZeroMoney(), StatusActive, now, now)
}

func Rehydrate(
	id, ownerID string,
	currency Currency,
	balance Money,
	status Status,
	createdAt, updatedAt time.Time,
) (*Wallet, error) {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(ownerID) == "" || currency.String() == "" {
		return nil, newDomainError(CodeInvalidWallet, "wallet identity is invalid")
	}
	if status != StatusActive && status != StatusSuspended {
		return nil, newDomainError(CodeInvalidWallet, "wallet status is invalid")
	}
	if balance.Cmp(ZeroMoney()) < 0 || !balance.fitsStorage() {
		return nil, newDomainError(CodeInvalidWallet, "wallet balance is invalid")
	}
	if createdAt.IsZero() || updatedAt.IsZero() || updatedAt.Before(createdAt) {
		return nil, newDomainError(CodeInvalidWallet, "wallet timestamps are invalid")
	}
	return &Wallet{
		id:        id,
		ownerID:   ownerID,
		currency:  currency,
		balance:   balance,
		status:    status,
		createdAt: createdAt,
		updatedAt: updatedAt,
	}, nil
}

func (w *Wallet) ID() string           { return w.id }
func (w *Wallet) OwnerID() string      { return w.ownerID }
func (w *Wallet) Currency() Currency   { return w.currency }
func (w *Wallet) Balance() Money       { return w.balance }
func (w *Wallet) Status() Status       { return w.status }
func (w *Wallet) CreatedAt() time.Time { return w.createdAt }
func (w *Wallet) UpdatedAt() time.Time { return w.updatedAt }

func (w *Wallet) TopUp(amount Money, at time.Time) error {
	if err := w.ensureActive(); err != nil {
		return err
	}
	if err := ensurePositiveAmount(amount); err != nil {
		return err
	}
	next := w.balance.Add(amount)
	if !next.fitsStorage() {
		return newDomainError(CodeAmountOutOfRange, "wallet balance exceeds supported range")
	}
	w.balance = next
	w.updatedAt = at
	return nil
}

func (w *Wallet) Pay(amount Money, at time.Time) error {
	return w.debit(amount, at)
}

func (w *Wallet) CreditTransfer(amount Money, at time.Time) error {
	return w.TopUp(amount, at)
}

func (w *Wallet) DebitTransfer(amount Money, at time.Time) error {
	return w.debit(amount, at)
}

func (w *Wallet) Suspend(at time.Time) error {
	if w.status == StatusSuspended {
		return nil
	}
	w.status = StatusSuspended
	w.updatedAt = at
	return nil
}

func (w *Wallet) Unsuspend(at time.Time) error {
	if w.status == StatusActive {
		return nil
	}
	w.status = StatusActive
	w.updatedAt = at
	return nil
}

func (w *Wallet) debit(amount Money, at time.Time) error {
	if err := w.ensureActive(); err != nil {
		return err
	}
	if err := ensurePositiveAmount(amount); err != nil {
		return err
	}
	if w.balance.Cmp(amount) < 0 {
		return newDomainError(CodeInsufficientFunds, "wallet balance is insufficient")
	}
	w.balance = w.balance.Sub(amount)
	w.updatedAt = at
	return nil
}

func (w *Wallet) ensureActive() error {
	if w.status != StatusActive {
		return newDomainError(CodeWalletSuspended, "wallet is suspended")
	}
	return nil
}

func ensurePositiveAmount(amount Money) error {
	if amount.Cmp(ZeroMoney()) <= 0 {
		return newDomainError(CodeInvalidAmount, "amount must be positive")
	}
	return nil
}
