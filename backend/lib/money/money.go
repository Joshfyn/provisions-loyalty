package money

import (
	"fmt"
	"strconv"
	"strings"
)

// FormatNGN writes kobo as NGN10,550.00, for SMS, where the naira sign would halve the length allowed.
func FormatNGN(kobo int64) string {
	return strings.Replace(FormatNaira(kobo), "₦", "NGN", 1)
}

// FormatNaira writes kobo as naira with thousands commas, such as ₦10,550.00.
func FormatNaira(kobo int64) string {
	sign := ""
	if kobo < 0 {
		sign = "-"
		kobo = -kobo
	}
	whole := strconv.FormatInt(kobo/100, 10)
	var b strings.Builder
	for i, d := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return fmt.Sprintf("%s₦%s.%02d", sign, b.String(), kobo%100)
}
