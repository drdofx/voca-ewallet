package wallet

import (
	"context"
	"errors"

	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
)

var (
	ErrWalletNotFound         = errors.New("wallet not found")
	ErrWalletAlreadyExists    = errors.New("wallet already exists")
	ErrIdempotencyKeyConflict = errors.New("idempotency key reused with a different request")
)

type RepositorySet interface {
	Wallets() WalletRepository
	Operations() OperationRepository
	Ledger() LedgerRepository
}

type Transactor interface {
	WithinTransaction(context.Context, func(RepositorySet) error) error
}

type WalletRepository interface {
	Create(context.Context, *domain.Wallet) error
	GetByID(context.Context, string) (*domain.Wallet, error)
	GetByIDForUpdate(context.Context, string) (*domain.Wallet, error)
	GetManyByIDForUpdate(context.Context, []string) (map[string]*domain.Wallet, error)
	Save(context.Context, *domain.Wallet) error
}

type OperationRepository interface {
	Reserve(context.Context, Operation) (Reservation, error)
	Finalize(context.Context, string, StoredResponse) error
}

type LedgerRepository interface {
	Append(context.Context, ...domain.LedgerEntry) error
	ListByWallet(context.Context, string, LedgerCursor, int) ([]domain.LedgerEntry, error)
	SumByWallet(context.Context, string) (domain.Money, error)
}
