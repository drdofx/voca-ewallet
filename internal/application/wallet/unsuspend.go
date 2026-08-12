package wallet

import (
	"context"
	"time"

	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
)

type UnsuspendWallet struct {
	executor *MutationExecutor
	now      func() time.Time
}

func NewUnsuspendWallet(executor *MutationExecutor, now func() time.Time) *UnsuspendWallet {
	return &UnsuspendWallet{executor: executor, now: now}
}

func (s *UnsuspendWallet) Execute(ctx context.Context, command WalletCommand) (StoredResponse, error) {
	return s.executor.Execute(ctx, command.Meta, func(ctx context.Context, repos RepositorySet, operationID string) (StoredResponse, error) {
		wallet, err := repos.Wallets().GetByIDForUpdate(ctx, command.WalletID)
		if err != nil {
			if response, ok := businessErrorResponse(err); ok {
				return response, nil
			}
			return StoredResponse{}, err
		}
		wasActive := wallet.Status() == domain.StatusActive
		if err := wallet.Unsuspend(s.now().UTC()); err != nil {
			return StoredResponse{}, err
		}
		if !wasActive {
			if err := repos.Wallets().Save(ctx, wallet); err != nil {
				return StoredResponse{}, err
			}
		}
		return walletResponse(200, operationID, wallet), nil
	})
}
