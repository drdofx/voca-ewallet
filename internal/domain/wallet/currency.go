package wallet

import "strings"

type Currency struct {
	code string
}

func ParseCurrency(raw string) (Currency, error) {
	if len(raw) != 3 {
		return Currency{}, newDomainError(CodeInvalidCurrency, "currency must be a three-letter code")
	}
	for i := range raw {
		if raw[i] < 'A' || raw[i] > 'Z' {
			if raw[i] < 'a' || raw[i] > 'z' {
				return Currency{}, newDomainError(CodeInvalidCurrency, "currency must contain only ASCII letters")
			}
		}
	}
	return Currency{code: strings.ToUpper(raw)}, nil
}

func (c Currency) String() string {
	return c.code
}
