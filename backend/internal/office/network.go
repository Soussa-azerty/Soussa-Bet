package office

import (
	"net/http"
	"strings"

	"soussabet/backend/internal/auth"
)

type networkNode struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	Status          string         `json:"status"`
	BalanceMillimes int64          `json:"balanceMillimes"`
	Players         int64          `json:"players"`
	Admins          []*networkNode `json:"admins,omitempty"`
}

// network is GET /api/office/network?q: the super admins the actor sees (the owner: all; a super admin: itself)
// with their counters, balances and player counts. q keeps a super admin whose ID or name matches with all its
// counters, and otherwise only the counters that match.
func (s *Service) network(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	rows, err := New(s.Pool).Network(r.Context(), actor.AccountID)
	if err != nil {
		internal(w, err)
		return
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	match := func(id, name string) bool { return strings.Contains(strings.ToLower(id+" "+name), q) }

	var sas []*networkNode
	byID := map[string]*networkNode{}
	for _, row := range rows { // ordered by public ID: SA-… sorts after the counters' digits, so place SAs first
		if row.Role == "super_admin" {
			n := &networkNode{ID: row.PublicID, Name: row.DisplayName, Status: row.Status, BalanceMillimes: row.Balance, Admins: []*networkNode{}}
			sas, byID[row.PublicID] = append(sas, n), n
		}
	}
	for _, row := range rows {
		sa := byID[row.ParentPublicID]
		if row.Role != "admin" || sa == nil {
			continue
		}
		sa.Players += row.Players
		if q == "" || match(sa.ID, sa.Name) || match(row.PublicID, row.DisplayName) {
			sa.Admins = append(sa.Admins, &networkNode{ID: row.PublicID, Name: row.DisplayName, Status: row.Status, BalanceMillimes: row.Balance, Players: row.Players})
		}
	}
	out := make([]*networkNode, 0, len(sas))
	for _, sa := range sas {
		if q == "" || match(sa.ID, sa.Name) || len(sa.Admins) > 0 {
			out = append(out, sa)
		}
	}
	writeJSON(w, map[string]any{"superAdmins": out})
}
