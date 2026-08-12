package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"

	application "github.com/drdofx/voca-ewallet/internal/application/wallet"
	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
	drivermysql "github.com/go-sql-driver/mysql"
)

const walletSelect = "SELECT id, owner_id, currency, balance, status, created_at, updated_at FROM wallets WHERE id = ?"

type WalletRepository struct {
	db DBTX
}

func NewWalletRepository(db DBTX) *WalletRepository {
	return &WalletRepository{db: db}
}

func (r *WalletRepository) Create(ctx context.Context, wallet *domain.Wallet) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO wallets (id, owner_id, currency, balance, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		wallet.ID(), wallet.OwnerID(), wallet.Currency().String(), wallet.Balance().String(), string(wallet.Status()), wallet.CreatedAt(), wallet.UpdatedAt())
	if isDuplicateKey(err) {
		return application.ErrWalletAlreadyExists
	}
	if err != nil {
		return fmt.Errorf("insert wallet: %w", err)
	}
	return nil
}

func (r *WalletRepository) GetByID(ctx context.Context, id string) (*domain.Wallet, error) {
	return scanWallet(r.db.QueryRowContext(ctx, walletSelect, id))
}

func (r *WalletRepository) GetByIDForUpdate(ctx context.Context, id string) (*domain.Wallet, error) {
	return scanWallet(r.db.QueryRowContext(ctx, walletSelect+" FOR UPDATE", id))
}

func (r *WalletRepository) GetManyByIDForUpdate(ctx context.Context, ids []string) (map[string]*domain.Wallet, error) {
	ordered := append([]string(nil), ids...)
	sort.Strings(ordered)
	wallets := make(map[string]*domain.Wallet, len(ordered))
	for _, id := range ordered {
		if _, exists := wallets[id]; exists {
			continue
		}
		wallet, err := r.GetByIDForUpdate(ctx, id)
		if err != nil {
			return nil, err
		}
		wallets[id] = wallet
	}
	return wallets, nil
}

func (r *WalletRepository) Save(ctx context.Context, wallet *domain.Wallet) error {
	result, err := r.db.ExecContext(ctx, `UPDATE wallets SET balance = ?, status = ?, updated_at = ? WHERE id = ?`,
		wallet.Balance().String(), string(wallet.Status()), wallet.UpdatedAt(), wallet.ID())
	if err != nil {
		return fmt.Errorf("update wallet: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read wallet update result: %w", err)
	}
	if affected != 1 {
		return application.ErrWalletNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(...any) error
}

func scanWallet(row rowScanner) (*domain.Wallet, error) {
	var id, ownerID, currencyRaw, balanceRaw, statusRaw string
	var createdAt, updatedAt sql.NullTime
	if err := row.Scan(&id, &ownerID, &currencyRaw, &balanceRaw, &statusRaw, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, application.ErrWalletNotFound
		}
		return nil, fmt.Errorf("scan wallet: %w", err)
	}
	currency, err := domain.ParseCurrency(currencyRaw)
	if err != nil {
		return nil, fmt.Errorf("rehydrate wallet currency: %w", err)
	}
	balance, err := domain.MoneyFromStored(balanceRaw)
	if err != nil {
		return nil, fmt.Errorf("rehydrate wallet balance: %w", err)
	}
	wallet, err := domain.Rehydrate(id, ownerID, currency, balance, domain.Status(statusRaw), createdAt.Time, updatedAt.Time)
	if err != nil {
		return nil, fmt.Errorf("rehydrate wallet: %w", err)
	}
	return wallet, nil
}

func isDuplicateKey(err error) bool {
	var mysqlErr *drivermysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
