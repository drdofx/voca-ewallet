package wallet

import "testing"

func TestParseMoney(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		want     string
		wantCode string
	}{
		{name: "rounds half up", input: "12.345", want: "12.35"},
		{name: "rounds down", input: "12.344", want: "12.34"},
		{name: "accepts minimum unit", input: "0.01", want: "0.01"},
		{name: "rejects amount rounded to a cent", input: "0.009", wantCode: CodeInvalidAmount},
		{name: "rejects sub-cent", input: "0.001", wantCode: CodeInvalidAmount},
		{name: "rejects zero", input: "0.00", wantCode: CodeInvalidAmount},
		{name: "rejects negative", input: "-1.00", wantCode: CodeInvalidAmount},
		{name: "rejects exponent notation", input: "1e3", wantCode: CodeInvalidAmount},
		{name: "rejects malformed", input: "abc", wantCode: CodeInvalidAmount},
		{name: "accepts maximum", input: "999999999999999999.99", want: "999999999999999999.99"},
		{name: "rounds into maximum", input: "999999999999999999.991", want: "999999999999999999.99"},
		{name: "rejects overflow", input: "1000000000000000000.00", wantCode: CodeAmountOutOfRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseMoney(tt.input)
			if tt.wantCode != "" {
				if !IsCode(err, tt.wantCode) {
					t.Fatalf("ParseMoney(%q) error = %v, want code %s", tt.input, err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseMoney(%q) error = %v", tt.input, err)
			}
			if got.String() != tt.want {
				t.Fatalf("ParseMoney(%q) = %s, want %s", tt.input, got.String(), tt.want)
			}
		})
	}
}

func TestMoneyFromStored(t *testing.T) {
	t.Parallel()

	for input, want := range map[string]string{
		"0.00":  "0.00",
		"12.34": "12.34",
		"-0.01": "-0.01",
	} {
		got, err := MoneyFromStored(input)
		if err != nil {
			t.Fatalf("MoneyFromStored(%q) error = %v", input, err)
		}
		if got.String() != want {
			t.Fatalf("MoneyFromStored(%q) = %s, want %s", input, got.String(), want)
		}
	}

	for _, input := range []string{"1.001", "1e3", "1000000000000000000.00", "-1000000000000000000.00"} {
		if _, err := MoneyFromStored(input); !IsCode(err, CodeAmountOutOfRange) && !IsCode(err, CodeInvalidAmount) {
			t.Fatalf("MoneyFromStored(%q) error = %v, want validation error", input, err)
		}
	}
}

func TestMoneyArithmetic(t *testing.T) {
	t.Parallel()

	a, _ := MoneyFromStored("10.10")
	b, _ := MoneyFromStored("0.20")

	if got := a.Add(b).String(); got != "10.30" {
		t.Fatalf("Add = %s, want 10.30", got)
	}
	if got := a.Sub(b).String(); got != "9.90" {
		t.Fatalf("Sub = %s, want 9.90", got)
	}
	if got := b.Negate().String(); got != "-0.20" {
		t.Fatalf("Negate = %s, want -0.20", got)
	}
	if got := ZeroMoney().String(); got != "0.00" {
		t.Fatalf("ZeroMoney = %s, want 0.00", got)
	}
	if a.Cmp(b) <= 0 {
		t.Fatal("Cmp should report 10.10 greater than 0.20")
	}
}
