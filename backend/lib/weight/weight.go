package weight

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidKg is returned when a kilogram value is not a plain non-negative decimal.
var ErrInvalidKg = errors.New("weight must be a number of kg, such as 12.5")

// maxKgDigits keeps whole kilograms well inside int64 grams.
const maxKgDigits = 9

// KgToGrams turns a decimal kg string into whole grams, rounding half up, without floats.
func KgToGrams(kg string) (int64, error) {
	whole, frac, _ := strings.Cut(strings.TrimSpace(kg), ".")
	if whole == "" {
		whole = "0"
	}
	if len(whole) > maxKgDigits || !digits(whole) || !digits(frac) || (frac == "" && strings.HasSuffix(kg, ".")) {
		return 0, ErrInvalidKg
	}

	var grams int64
	for _, d := range whole {
		grams = grams*10 + int64(d-'0')
	}
	grams *= 1000

	// first three decimals are grams, the fourth rounds
	padded := frac + "0000"
	for i, d := range padded[:3] {
		grams += int64(d-'0') * []int64{100, 10, 1}[i]
	}
	if padded[3] >= '5' {
		grams++
	}
	return grams, nil
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// FormatKg writes grams as kg with no trailing zeros, such as 48.5 kg or 12 kg.
func FormatKg(grams int64) string {
	sign := ""
	if grams < 0 {
		sign = "-"
		grams = -grams
	}
	text := fmt.Sprintf("%d.%03d", grams/1000, grams%1000)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	return sign + text + " kg"
}
