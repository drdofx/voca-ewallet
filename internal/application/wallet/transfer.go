package wallet

import (
	"context"
	"time"

	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
)

type TransferCommand struct {
	Meta                MutationMeta
	SourceWalletID      string
	DestinationWalletID string
	Amount              domain.Money
}

type Transfer struct {
	executor *MutationExecutor
	newID    func() string
	now      func() time.Time
}

func NewTransfer(executor *MutationExecutor, newID func() string, now func() time.Time) *Transfer {
	return &Transfer{executor: executor, newID: newID, now: now}
}

func (s *Transfer) Execute(ctx context.Context, command TransferCommand) (StoredResponse, error) {
	if command.SourceWalletID == command.DestinationWalletID {
		return s.executor.Execute(ctx, command.Meta, func(context.Context, RepositorySet, string) (StoredResponse, error) {
			return errorResponse(422, domain.CodeSameWalletTransfer, "source and destination wallets must differ"), nil
		})
	}
	return s.executor.Execute(ctx, command.Meta, func(ctx context.Context, repos RepositorySet, operationID string) (StoredResponse, error) {
		wallets, err := repos.Wallets().GetManyByIDForUpdate(ctx, []string{command.SourceWalletID, command.DestinationWalletID})
		if err != nil {
			if response, ok := businessErrorResponse(err); ok {
				return response, nil
			}
			return StoredResponse{}, err
		}
		source, sourceOK := wallets[command.SourceWalletID]
		destination, destinationOK := wallets[command.DestinationWalletID]
		if !sourceOK || !destinationOK {
			return errorResponse(404, "WALLET_NOT_FOUND", "source or destination wallet was not found"), nil
		}
		if source.Currency() != destination.Currency() {
			return errorResponse(422, domain.CodeCurrencyMismatch, "wallet currencies do not match"), nil
		}
		// Validate destination activity before mutating source.
		if destination.Status() != domain.StatusActive {
			return errorResponse(422, domain.CodeWalletSuspended, "wallet is suspended"), nil
		}
		now := s.now().UTC()
		if err := source.DebitTransfer(command.Amount, now); err != nil {
			if response, ok := businessErrorResponse(err); ok {
				return response, nil
			}
			return StoredResponse{}, err
		}
		if err := destination.CreditTransfer(command.Amount, now); err != nil {
			return StoredResponse{}, err
		}
		if err := repos.Wallets().Save(ctx, source); err != nil {
			return StoredResponse{}, err
		}
		if err := repos.Wallets().Save(ctx, destination); err != nil {
			return StoredResponse{}, err
		}
		out, err := domain.NewLedgerEntry(s.newID(), operationID, source.ID(), domain.EntryTransferOut, command.Amount.Negate(), source.Balance(), source.Currency(), now)
		if err != nil {
			return StoredResponse{}, err
		}
		in, err := domain.NewLedgerEntry(s.newID(), operationID, destination.ID(), domain.EntryTransferIn, command.Amount, destination.Balance(), destination.Currency(), now)
		if err != nil {
			return StoredResponse{}, err
		}
		if err := repos.Ledger().Append(ctx, out, in); err != nil {
			return StoredResponse{}, err
		}
		return jsonResponse(200, map[string]any{"data": map[string]string{
			"operation_id":          operationID,
			"source_wallet_id":      source.ID(),
			"source_balance":        source.Balance().String(),
			"destination_wallet_id": destination.ID(),
			"destination_balance":   destination.Balance().String(),
			"currency":              source.Currency().String(),
		}}), nil
	})
}
