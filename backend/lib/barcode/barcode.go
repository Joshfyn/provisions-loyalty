package barcode

import (
	"errors"
	"regexp"
	"strings"
)

var (
	ErrInvalidBarcode = errors.New("barcode must be 8, 12, 13 or 14 digits")
	ErrCheckDigit     = errors.New("barcode check digit is wrong")
	ErrInvalidPLU     = errors.New("PLU must be 4 or 5 digits")

	gtinDigits = regexp.MustCompile(`^(\d{8}|\d{12}|\d{13}|\d{14})$`)
	pluDigits  = regexp.MustCompile(`^\d{4,5}$`)
)

// Normalize validates a GS1 barcode (EAN-8, UPC-A, EAN-13 or GTIN-14) and returns it as 14 digits,
// so the same code scanned with or without leading zeros is one value.
func Normalize(raw string) (string, error) {
	code := strings.TrimSpace(raw)
	if !gtinDigits.MatchString(code) {
		return "", ErrInvalidBarcode
	}
	if !validCheckDigit(code) {
		return "", ErrCheckDigit
	}
	return strings.Repeat("0", 14-len(code)) + code, nil
}

func NormalizePLU(raw string) (string, error) {
	plu := strings.TrimSpace(raw)
	if !pluDigits.MatchString(plu) {
		return "", ErrInvalidPLU
	}
	return plu, nil
}

func validCheckDigit(code string) bool {
	return CheckDigit(code[:len(code)-1]) == code[len(code)-1]-'0'
}

// CheckDigit returns the GS1 mod-10 check digit for the digits before it.
func CheckDigit(body string) byte {
	sum := 0
	for i := len(body) - 1; i >= 0; i-- {
		d := int(body[i] - '0')
		if (len(body)-1-i)%2 == 0 {
			d *= 3
		}
		sum += d
	}
	return byte((10 - sum%10) % 10)
}
