package money

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFormatNaira(t *testing.T) {
	tests := []struct {
		name     string
		args     int64
		expected string
	}{
		{name: "kobo only", args: 5, expected: "₦0.05"},
		{name: "thousands", args: 1_055_000, expected: "₦10,550.00"},
		{name: "millions", args: 123_456_789, expected: "₦1,234,567.89"},
		{name: "negative", args: -150, expected: "-₦1.50"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, FormatNaira(tt.args))
		})
	}
}
