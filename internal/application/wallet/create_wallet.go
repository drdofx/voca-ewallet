package wallet

import (
	"context"
	"time"

	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
)

type CreateWalletCommand struct {
	Meta     MutationMeta
	OwnerID  string
	Currency domain.Currency
}

type CreateWallet struct {
	executor *MutationExecutor
	newID    func() string
	now      func() time.Time
}

func NewCreateWallet(executor *MutationExecutor, newID func() string, now func() time.Time) *CreateWallet {
	return &CreateWallet{executor: executor, newID: newID, now: now}
}

func (s *CreateWallet) Execute(ctx context.Context, command CreateWalletCommand) (StoredResponse, error) {
	return s.executor.Execute(ctx, command.Meta, func(ctx context.Context, repos RepositorySet, operationID string) (StoredResponse, error) {
		wallet, err := domain.New(s.newID(), command.OwnerID, command.Currency, s.now().UTC())
		if err != nil {
			if response, ok := businessErrorResponse(err); ok {
				return response, nil
			}
			return StoredResponse{}, err
		}
		if err := repos.Wallets().Create(ctx, wallet); err != nil {
			if response, ok := businessErrorResponse(err); ok {
				return response, nil
			}
			return StoredResponse{}, err
		}
		return walletResponse(201, operationID, wallet), nil
	})
}
