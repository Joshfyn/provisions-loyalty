package phone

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
		{"local 080", "08012345601", "+2348012345601"},
		{"local 070", "07012345601", "+2347012345601"},
		{"local 090", "09012345601", "+2349012345601"},
		{"spaces", " 0801 234 5601 ", "+2348012345601"},
		{"dashes", "0801-234-5601", "+2348012345601"},
		{"brackets", "(0801) 2345601", "+2348012345601"},
		{"e164", "+2348012345601", "+2348012345601"},
		{"e164 with spaces", "+234 801 234 5601", "+2348012345601"},
		{"country code without plus", "2348012345601", "+2348012345601"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Normalize(tt.raw)
			if err != nil {
				t.Fatalf("Normalize(%q) returned error: %v", tt.raw, err)
			}
			if got != tt.want {
				t.Errorf("Normalize(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestNormalizeLocalAndE164Match(t *testing.T) {
	local, _ := Normalize("08012345603")
	e164, _ := Normalize("+2348012345603")
	if local != e164 {
		t.Errorf("local %q and e164 %q should match", local, e164)
	}
}

func TestNormalizeRejectsInvalid(t *testing.T) {
	for _, raw := range []string{"", "not-a-phone", "123456", "+23480123", "+2340801234560", "447123456789"} {
		if _, err := Normalize(raw); !errors.Is(err, ErrInvalidPhoneNumber) {
			t.Errorf("Normalize(%q) error = %v, want ErrInvalidPhoneNumber", raw, err)
		}
	}
}
