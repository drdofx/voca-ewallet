package wallet

import (
	"context"
)

type WalletView struct {
	WalletID string `json:"wallet_id"`
	OwnerID  string `json:"owner_id"`
	Balance  string `json:"balance"`
	Currency string `json:"currency"`
	Status   string `json:"status"`
}

type GetWallet struct{ wallets WalletRepository }

func NewGetWallet(wallets WalletRepository) *GetWallet { return &GetWallet{wallets: wallets} }

func (s *GetWallet) Execute(ctx context.Context, id string) (WalletView, error) {
	wallet, err := s.wallets.GetByID(ctx, id)
	if err != nil {
		return WalletView{}, err
	}
	return WalletView{WalletID: wallet.ID(), OwnerID: wallet.OwnerID(), Balance: wallet.Balance().String(), Currency: wallet.Currency().String(), Status: string(wallet.Status())}, nil
}
