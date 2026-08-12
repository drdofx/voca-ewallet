package wallet

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	domain "github.com/drdofx/voca-ewallet/internal/domain/wallet"
)

var ErrInvalidCursor = errors.New("invalid ledger cursor")
var ErrInvalidLimit = errors.New("ledger limit must be between 1 and 100")

type ledgerCursorPayload struct {
	Version int    `json:"v"`
	Time    string `json:"time"`
	ID      string `json:"id"`
}

type LedgerPage struct {
	Entries    []domain.LedgerEntry
	NextCursor string
}

type ListLedger struct {
	wallets WalletRepository
	ledger  LedgerRepository
}

func NewListLedger(wallets WalletRepository, ledger LedgerRepository) *ListLedger {
	return &ListLedger{wallets: wallets, ledger: ledger}
}

func (s *ListLedger) Execute(ctx context.Context, walletID, encodedCursor string, limit int) (LedgerPage, error) {
	if _, err := s.wallets.GetByID(ctx, walletID); err != nil {
		return LedgerPage{}, err
	}
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 100 {
		return LedgerPage{}, ErrInvalidLimit
	}
	var cursor LedgerCursor
	var err error
	if encodedCursor != "" {
		cursor, err = DecodeCursor(encodedCursor)
		if err != nil {
			return LedgerPage{}, err
		}
	}
	entries, err := s.ledger.ListByWallet(ctx, walletID, cursor, limit)
	if err != nil {
		return LedgerPage{}, err
	}
	page := LedgerPage{Entries: entries}
	if len(entries) == limit {
		last := entries[len(entries)-1]
		page.NextCursor = EncodeCursor(last.CreatedAt, last.ID)
	}
	return page, nil
}

func EncodeCursor(createdAt time.Time, id string) string {
	payload, _ := json.Marshal(ledgerCursorPayload{Version: 1, Time: createdAt.UTC().Format("2006-01-02T15:04:05.000000Z"), ID: id})
	return base64.RawURLEncoding.EncodeToString(payload)
}

func DecodeCursor(encoded string) (LedgerCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return LedgerCursor{}, ErrInvalidCursor
	}
	var payload ledgerCursorPayload
	if json.Unmarshal(raw, &payload) != nil || payload.Version != 1 || payload.ID == "" {
		return LedgerCursor{}, ErrInvalidCursor
	}
	createdAt, err := time.Parse("2006-01-02T15:04:05.000000Z", payload.Time)
	if err != nil {
		return LedgerCursor{}, ErrInvalidCursor
	}
	return LedgerCursor{CreatedAt: createdAt, ID: payload.ID}, nil
}
