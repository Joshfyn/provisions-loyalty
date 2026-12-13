package barcode

import (
	"errors"
	"testing"
)

func TestNormalize(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"ean-13", "4006381333931", "04006381333931"},
		{"upc-a and its ean-13 form match", "036000291452", "00036000291452"},
		{"same upc-a with leading zero", "0036000291452", "00036000291452"},
		{"ean-8", "96385074", "00000096385074"},
		{"gtin-14 case code", "10036000291459", "10036000291459"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Normalize(tc.raw)
			if err != nil || got != tc.want {
				t.Fatalf("Normalize(%q) = %q %v, want %q", tc.raw, got, err, tc.want)
			}
		})
	}
}

func TestNormalizeRejects(t *testing.T) {
	if _, err := Normalize("4006381333932"); !errors.Is(err, ErrCheckDigit) {
		t.Errorf("bad check digit err = %v", err)
	}
	if _, err := Normalize("12345"); !errors.Is(err, ErrInvalidBarcode) {
		t.Errorf("short code err = %v", err)
	}
	if _, err := NormalizePLU("123"); !errors.Is(err, ErrInvalidPLU) {
		t.Errorf("short PLU err = %v", err)
	}
}
