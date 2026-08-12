package wallet

import (
	"context"
	"time"

	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
)

type AmountCommand struct {
	Meta     MutationMeta
	WalletID string
	Amount   domain.Money
}

type TopUp struct {
	executor *MutationExecutor
	newID    func() string
	now      func() time.Time
}

func NewTopUp(executor *MutationExecutor, newID func() string, now func() time.Time) *TopUp {
	return &TopUp{executor: executor, newID: newID, now: now}
}

func (s *TopUp) Execute(ctx context.Context, command AmountCommand) (StoredResponse, error) {
	return s.executor.Execute(ctx, command.Meta, func(ctx context.Context, repos RepositorySet, operationID string) (StoredResponse, error) {
		wallet, err := repos.Wallets().GetByIDForUpdate(ctx, command.WalletID)
		if err != nil {
			if response, ok := businessErrorResponse(err); ok {
				return response, nil
			}
			return StoredResponse{}, err
		}
		now := s.now().UTC()
		if err := wallet.TopUp(command.Amount, now); err != nil {
			if response, ok := businessErrorResponse(err); ok {
				return response, nil
			}
			return StoredResponse{}, err
		}
		if err := repos.Wallets().Save(ctx, wallet); err != nil {
			return StoredResponse{}, err
		}
		entry, err := domain.NewLedgerEntry(s.newID(), operationID, wallet.ID(), domain.EntryTopUp, command.Amount, wallet.Balance(), wallet.Currency(), now)
		if err != nil {
			return StoredResponse{}, err
		}
		if err := repos.Ledger().Append(ctx, entry); err != nil {
			return StoredResponse{}, err
		}
		return walletResponse(200, operationID, wallet), nil
	})
}
