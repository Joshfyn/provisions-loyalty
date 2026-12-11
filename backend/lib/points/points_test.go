package points

import "testing"

func TestForPurchase(t *testing.T) {
	tests := []struct {
		name         string
		totalKobo    int64
		koboPerPoint int64
		want         int64
	}{
		{"exactly one point", 10_000, DefaultKoboPerPoint, 1},
		{"typical basket", 1_055_000, DefaultKoboPerPoint, 105},
		{"just under one point", 9_999, DefaultKoboPerPoint, 0},
		{"rounds down", 19_999, DefaultKoboPerPoint, 1},
		{"custom rate", 100_000, 50_000, 2},
		{"zero total", 0, DefaultKoboPerPoint, 0},
		{"invalid rate", 100_000, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ForPurchase(tt.totalKobo, tt.koboPerPoint); got != tt.want {
				t.Errorf("ForPurchase(%d, %d) = %d, want %d", tt.totalKobo, tt.koboPerPoint, got, tt.want)
			}
		})
	}
}
