package wallet

import "testing"

func TestParseCurrency(t *testing.T) {
	t.Parallel()

	for input, want := range map[string]string{
		"USD": "USD",
		"idr": "IDR",
		"Eur": "EUR",
		"GBP": "GBP",
	} {
		got, err := ParseCurrency(input)
		if err != nil {
			t.Fatalf("ParseCurrency(%q) error = %v", input, err)
		}
		if got.String() != want {
			t.Fatalf("ParseCurrency(%q) = %q, want %q", input, got.String(), want)
		}
	}

	for _, input := range []string{"", "US", "USDD", "U1D", " USD", "US ", "€UR"} {
		if _, err := ParseCurrency(input); !IsCode(err, CodeInvalidCurrency) {
			t.Fatalf("ParseCurrency(%q) error = %v, want %s", input, err, CodeInvalidCurrency)
		}
	}
}
