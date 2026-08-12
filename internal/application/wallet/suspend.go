package wallet

import (
	"context"
	"time"
)

type WalletCommand struct {
	Meta     MutationMeta
	WalletID string
}

type SuspendWallet struct {
	executor *MutationExecutor
	now      func() time.Time
}

func NewSuspendWallet(executor *MutationExecutor, now func() time.Time) *SuspendWallet {
	return &SuspendWallet{executor: executor, now: now}
}

func (s *SuspendWallet) Execute(ctx context.Context, command WalletCommand) (StoredResponse, error) {
	return s.executor.Execute(ctx, command.Meta, func(ctx context.Context, repos RepositorySet, operationID string) (StoredResponse, error) {
		wallet, err := repos.Wallets().GetByIDForUpdate(ctx, command.WalletID)
		if err != nil {
			if response, ok := businessErrorResponse(err); ok {
				return response, nil
			}
			return StoredResponse{}, err
		}
		wasSuspended := wallet.Status() == "SUSPENDED"
		if err := wallet.Suspend(s.now().UTC()); err != nil {
			return StoredResponse{}, err
		}
		if !wasSuspended {
			if err := repos.Wallets().Save(ctx, wallet); err != nil {
				return StoredResponse{}, err
			}
		}
		return walletResponse(200, operationID, wallet), nil
	})
}
