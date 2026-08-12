package mysql

import (
	"context"
	"fmt"
	"strings"
	"time"

	application "github.com/drdofx/voca-ewallet/internal/application/wallet"
	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
)

const ledgerColumns = "id, operation_id, wallet_id, entry_type, amount, balance_after, currency, created_at"

type LedgerRepository struct {
	db DBTX
}

func NewLedgerRepository(db DBTX) *LedgerRepository {
	return &LedgerRepository{db: db}
}

func (r *LedgerRepository) Append(ctx context.Context, entries ...domain.LedgerEntry) error {
	if len(entries) == 0 {
		return nil
	}
	values := make([]string, 0, len(entries))
	args := make([]any, 0, len(entries)*8)
	for _, entry := range entries {
		values = append(values, "(?, ?, ?, ?, ?, ?, ?, ?)")
		args = append(args, entry.ID, entry.OperationID, entry.WalletID, string(entry.Type), entry.Amount.String(), entry.BalanceAfter.String(), entry.Currency.String(), entry.CreatedAt)
	}
	query := `INSERT INTO ledger_entries (id, operation_id, wallet_id, entry_type, amount, balance_after, currency, created_at) VALUES ` + strings.Join(values, ", ")
	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("append ledger entries: %w", err)
	}
	return nil
}

func (r *LedgerRepository) ListByWallet(ctx context.Context, walletID string, cursor application.LedgerCursor, limit int) ([]domain.LedgerEntry, error) {
	query := "SELECT " + ledgerColumns + " FROM ledger_entries WHERE wallet_id = ?"
	args := []any{walletID}
	if !cursor.CreatedAt.IsZero() && cursor.ID != "" {
		query += " AND (created_at < ? OR (created_at = ? AND id < ?))"
		args = append(args, cursor.CreatedAt, cursor.CreatedAt, cursor.ID)
	}
	query += " ORDER BY created_at DESC, id DESC LIMIT ?"
	args = append(args, limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list ledger entries: %w", err)
	}
	defer rows.Close()

	entries := make([]domain.LedgerEntry, 0, limit)
	for rows.Next() {
		entry, err := scanLedgerEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ledger entries: %w", err)
	}
	return entries, nil
}

func (r *LedgerRepository) SumByWallet(ctx context.Context, walletID string) (domain.Money, error) {
	var raw string
	if err := r.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount), 0.00) FROM ledger_entries WHERE wallet_id = ?`, walletID).Scan(&raw); err != nil {
		return domain.Money{}, fmt.Errorf("sum wallet ledger: %w", err)
	}
	sum, err := domain.MoneyFromStored(raw)
	if err != nil {
		return domain.Money{}, fmt.Errorf("parse wallet ledger sum: %w", err)
	}
	return sum, nil
}

func scanLedgerEntry(row rowScanner) (domain.LedgerEntry, error) {
	var id, operationID, walletID, entryTypeRaw, amountRaw, balanceRaw, currencyRaw string
	var createdAt time.Time
	if err := row.Scan(&id, &operationID, &walletID, &entryTypeRaw, &amountRaw, &balanceRaw, &currencyRaw, &createdAt); err != nil {
		return domain.LedgerEntry{}, fmt.Errorf("scan ledger entry: %w", err)
	}
	amount, err := domain.MoneyFromStored(amountRaw)
	if err != nil {
		return domain.LedgerEntry{}, fmt.Errorf("parse ledger amount: %w", err)
	}
	balance, err := domain.MoneyFromStored(balanceRaw)
	if err != nil {
		return domain.LedgerEntry{}, fmt.Errorf("parse ledger balance: %w", err)
	}
	currency, err := domain.ParseCurrency(currencyRaw)
	if err != nil {
		return domain.LedgerEntry{}, fmt.Errorf("parse ledger currency: %w", err)
	}
	entry, err := domain.NewLedgerEntry(id, operationID, walletID, domain.LedgerEntryType(entryTypeRaw), amount, balance, currency, createdAt)
	if err != nil {
		return domain.LedgerEntry{}, fmt.Errorf("rehydrate ledger entry: %w", err)
	}
	return entry, nil
}
