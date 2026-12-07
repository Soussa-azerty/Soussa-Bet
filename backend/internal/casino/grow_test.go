package casino_test

import (
	"testing"

	"soussabet/backend/internal/casino"
	"soussabet/backend/internal/money"
)

// TestGrown (player site refresh, piece B): a tier's amount is its starting amount plus its share of the stakes, in
// parts per million, floored.
func TestGrown(t *testing.T) {
	for _, c := range []struct {
		amount money.Millimes
		stakes int64
		ppm    int32
		want   money.Millimes
	}{
		{50_000, 401_000, 2_500, 51_002},
		{50_000, 0, 2_500, 50_000},
		{1, 999_999, 1, 1},
		{7, 1_000_000, 0, 7},
	} {
		if got := casino.Grown(c.amount, c.stakes, c.ppm); got != c.want {
			t.Errorf("Grown(%d, %d, %d) = %d, want %d", c.amount, c.stakes, c.ppm, got, c.want)
		}
	}
}
