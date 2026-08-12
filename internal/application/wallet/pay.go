package wallet

import (
	"context"
	"time"

	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
)

type Pay struct {
	executor *MutationExecutor
	newID    func() string
	now      func() time.Time
}

func NewPay(executor *MutationExecutor, newID func() string, now func() time.Time) *Pay {
	return &Pay{executor: executor, newID: newID, now: now}
}

func (s *Pay) Execute(ctx context.Context, command AmountCommand) (StoredResponse, error) {
	return s.executor.Execute(ctx, command.Meta, func(ctx context.Context, repos RepositorySet, operationID string) (StoredResponse, error) {
		wallet, err := repos.Wallets().GetByIDForUpdate(ctx, command.WalletID)
		if err != nil {
			if response, ok := businessErrorResponse(err); ok {
				return response, nil
			}
			return StoredResponse{}, err
		}
		now := s.now().UTC()
		if err := wallet.Pay(command.Amount, now); err != nil {
			if response, ok := businessErrorResponse(err); ok {
				return response, nil
			}
			return StoredResponse{}, err
		}
		if err := repos.Wallets().Save(ctx, wallet); err != nil {
			return StoredResponse{}, err
		}
		entry, err := domain.NewLedgerEntry(s.newID(), operationID, wallet.ID(), domain.EntryPayment, command.Amount.Negate(), wallet.Balance(), wallet.Currency(), now)
		if err != nil {
			return StoredResponse{}, err
		}
		if err := repos.Ledger().Append(ctx, entry); err != nil {
			return StoredResponse{}, err
		}
		return walletResponse(200, operationID, wallet), nil
	})
}
