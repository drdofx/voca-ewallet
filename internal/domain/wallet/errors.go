package wallet

import "errors"

const (
	CodeInvalidAmount      = "INVALID_AMOUNT"
	CodeAmountOutOfRange   = "AMOUNT_OUT_OF_RANGE"
	CodeInvalidCurrency    = "INVALID_CURRENCY"
	CodeInvalidWallet      = "INVALID_WALLET"
	CodeInvalidLedgerEntry = "INVALID_LEDGER_ENTRY"
	CodeInsufficientFunds  = "INSUFFICIENT_BALANCE"
	CodeWalletSuspended    = "WALLET_SUSPENDED"
	CodeCurrencyMismatch   = "CURRENCY_MISMATCH"
	CodeSameWalletTransfer = "SAME_WALLET_TRANSFER"
)

type DomainError struct {
	Code    string
	Message string
}

func (e *DomainError) Error() string {
	return e.Message
}

func IsCode(err error, code string) bool {
	var domainErr *DomainError
	return errors.As(err, &domainErr) && domainErr.Code == code
}

func newDomainError(code, message string) error {
	return &DomainError{Code: code, Message: message}
}
