package wallet

import "context"

type Services struct {
	createWallet *CreateWallet
	topUp        *TopUp
	pay          *Pay
	transfer     *Transfer
	suspend      *SuspendWallet
	unsuspend    *UnsuspendWallet
	getWallet    *GetWallet
	listLedger   *ListLedger
}

func NewServices(createWallet *CreateWallet, topUp *TopUp, pay *Pay, transfer *Transfer, suspend *SuspendWallet, unsuspend *UnsuspendWallet, getWallet *GetWallet, listLedger *ListLedger) *Services {
	return &Services{createWallet: createWallet, topUp: topUp, pay: pay, transfer: transfer, suspend: suspend, unsuspend: unsuspend, getWallet: getWallet, listLedger: listLedger}
}

func (s *Services) CreateWallet(ctx context.Context, command CreateWalletCommand) (StoredResponse, error) {
	return s.createWallet.Execute(ctx, command)
}
func (s *Services) TopUp(ctx context.Context, command AmountCommand) (StoredResponse, error) {
	return s.topUp.Execute(ctx, command)
}
func (s *Services) Pay(ctx context.Context, command AmountCommand) (StoredResponse, error) {
	return s.pay.Execute(ctx, command)
}
func (s *Services) Transfer(ctx context.Context, command TransferCommand) (StoredResponse, error) {
	return s.transfer.Execute(ctx, command)
}
func (s *Services) Suspend(ctx context.Context, command WalletCommand) (StoredResponse, error) {
	return s.suspend.Execute(ctx, command)
}
func (s *Services) Unsuspend(ctx context.Context, command WalletCommand) (StoredResponse, error) {
	return s.unsuspend.Execute(ctx, command)
}
func (s *Services) GetWallet(ctx context.Context, id string) (WalletView, error) {
	return s.getWallet.Execute(ctx, id)
}
func (s *Services) ListLedger(ctx context.Context, id, cursor string, limit int) (LedgerPage, error) {
	return s.listLedger.Execute(ctx, id, cursor, limit)
}
