package casino

import (
	"net/http"
	"time"

	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
)

// topWindow is how far back the most-played row counts rounds (spec 2026-11-28 §4).
const topWindow = 30 * 24 * time.Hour

// topGames is GET /api/games/top (anyone): up to 10 games ranked by settled real-money rounds of the last 30 days,
// each with its rounds and its biggest single win; an empty list until anything is played.
func (s *Service) topGames(w http.ResponseWriter, r *http.Request) {
	rows, err := New(s.Pool).TopGames(r.Context(), s.Now().Add(-topWindow))
	if err != nil {
		internal(w, r, err)
		return
	}
	type top struct {
		gameView
		Rounds             int64          `json:"rounds"`
		BiggestWinMillimes money.Millimes `json:"biggestWinMillimes"`
	}
	items := make([]top, 0, len(rows))
	for _, row := range rows {
		items = append(items, top{gameView: view(row.GameRow), Rounds: row.Rounds, BiggestWinMillimes: money.Millimes(row.BiggestWin)})
	}
	office.WriteJSON(w, map[string]any{"items": items})
}
