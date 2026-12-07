package audit

import (
	"encoding/json"
	"net/http"
	"strconv"

	"soussabet/backend/internal/httpx"
)

// maxPage is the most entries one page returns (spec §8.1).
const maxPage = 200

// ListHandler is GET /api/office/audit: staff actions newest first, ?limit (1–200, default 50) and ?cursor from
// the previous page's nextCursor. The caller guards it (owner only).
func ListHandler(q DBTX) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit, before, ok := page(r)
		if !ok {
			httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "limit is 1 to 200; cursor comes from nextCursor.", nil)
			return
		}
		rows, err := New(q).List(r.Context(), ListParams{Before: before, PageSize: int32(limit + 1)}) //nolint:gosec // ≤ 201
		if err != nil {
			httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
			return
		}
		var next *string
		if len(rows) > limit {
			rows = rows[:limit]
			c := strconv.FormatInt(rows[limit-1].ID, 10)
			next = &c
		}
		items := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			items = append(items, map[string]any{"at": row.At.UTC(), "action": row.Action, "actorId": row.ActorPublicID,
				"actorName": row.ActorName, "targetId": row.TargetPublicID, "targetName": row.TargetName, "ip": row.Ip,
				"before": json.RawMessage(orNull(row.Before)), "after": json.RawMessage(orNull(row.After))})
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "nextCursor": next})
	})
}

func page(r *http.Request) (limit int, before *int64, ok bool) {
	limit = 50
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPage {
			return 0, nil, false
		}
		limit = n
	}
	if v := r.URL.Query().Get("cursor"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			return 0, nil, false
		}
		before = &n
	}
	return limit, before, true
}

func orNull(b []byte) []byte {
	if len(b) == 0 {
		return []byte("null")
	}
	return b
}
