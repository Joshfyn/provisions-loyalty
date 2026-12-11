package phone

import (
	"errors"
	"regexp"
	"strings"
)

var ErrInvalidPhoneNumber = errors.New("invalid phone number")

var (
	ngNationalMobile    = regexp.MustCompile(`^0[789][01]\d{8}$`)
	ngE164Mobile        = regexp.MustCompile(`^\+234[789][01]\d{8}$`)
	internationalDigits = regexp.MustCompile(`^[1-9]\d{9,14}$`)
	separators          = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "")
)

func Normalize(raw string) (string, error) {
	cleaned := separators.Replace(strings.TrimSpace(raw))

	switch {
	case strings.HasPrefix(cleaned, "+"):
		if !ngE164Mobile.MatchString(cleaned) {
			return "", ErrInvalidPhoneNumber
		}
		return cleaned, nil
	case ngNationalMobile.MatchString(cleaned):
		return "+234" + cleaned[1:], nil
	case internationalDigits.MatchString(cleaned):
		return cleaned, nil
	}

	return "", ErrInvalidPhoneNumber
}
