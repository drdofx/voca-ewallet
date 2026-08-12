package mysql

import application "github.com/drdofx/voca-ewallet/internal/application/wallet"

type repositorySet struct {
	wallets    application.WalletRepository
	operations application.OperationRepository
	ledger     application.LedgerRepository
}

func NewRepositorySet(db DBTX) application.RepositorySet {
	return &repositorySet{
		wallets:    NewWalletRepository(db),
		operations: NewOperationRepository(db),
		ledger:     NewLedgerRepository(db),
	}
}

func (r *repositorySet) Wallets() application.WalletRepository       { return r.wallets }
func (r *repositorySet) Operations() application.OperationRepository { return r.operations }
func (r *repositorySet) Ledger() application.LedgerRepository        { return r.ledger }
