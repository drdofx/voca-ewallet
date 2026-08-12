package wallet

import (
	"strings"

	"github.com/shopspring/decimal"
)

var (
	minimumClientAmount = decimal.RequireFromString("0.01")
	maximumStoredAmount = decimal.RequireFromString("999999999999999999.99")
)

type Money struct {
	value decimal.Decimal
}

func ParseMoney(raw string) (Money, error) {
	value, err := parseExactDecimal(raw)
	if err != nil || value.LessThan(minimumClientAmount) {
		return Money{}, newDomainError(CodeInvalidAmount, "amount must be at least 0.01")
	}
	rounded := value.Round(2)
	if rounded.GreaterThan(maximumStoredAmount) {
		return Money{}, newDomainError(CodeAmountOutOfRange, "amount exceeds supported range")
	}
	return Money{value: rounded}, nil
}

func MoneyFromStored(raw string) (Money, error) {
	value, err := parseExactDecimal(raw)
	if err != nil {
		return Money{}, newDomainError(CodeInvalidAmount, "stored amount is invalid")
	}
	if value.Exponent() < -2 {
		return Money{}, newDomainError(CodeInvalidAmount, "stored amount has more than two decimal places")
	}
	if value.Abs().GreaterThan(maximumStoredAmount) {
		return Money{}, newDomainError(CodeAmountOutOfRange, "stored amount exceeds supported range")
	}
	return Money{value: value}, nil
}

func ZeroMoney() Money {
	return Money{value: decimal.Zero}
}

func (m Money) Add(other Money) Money {
	return Money{value: m.value.Add(other.value)}
}

func (m Money) Sub(other Money) Money {
	return Money{value: m.value.Sub(other.value)}
}

func (m Money) Negate() Money {
	return Money{value: m.value.Neg()}
}

func (m Money) Cmp(other Money) int {
	return m.value.Cmp(other.value)
}

func (m Money) String() string {
	return m.value.StringFixed(2)
}

func (m Money) fitsStorage() bool {
	return m.value.Abs().LessThanOrEqual(maximumStoredAmount)
}

func parseExactDecimal(raw string) (decimal.Decimal, error) {
	if raw == "" || strings.ContainsAny(raw, "eE") {
		return decimal.Decimal{}, newDomainError(CodeInvalidAmount, "amount must be a plain decimal string")
	}
	value, err := decimal.NewFromString(raw)
	if err != nil {
		return decimal.Decimal{}, err
	}
	return value, nil
}
