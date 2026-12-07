package player

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/office"
)

// channels are a topic's ways to reach the player; defaults are the Notifications page's design until the player
// changes them (notification_prefs keeps only their choices). Security always goes by SMS and isn't stored.
var (
	channels = []string{"sms", "email", "push"}
	defaults = map[string]map[string]bool{
		"cashback": {"sms": true, "email": false, "push": true},
		"money":    {"sms": true, "email": true, "push": true},
		"bets":     {"sms": false, "email": false, "push": true},
		"live":     {"sms": false, "email": false, "push": true},
		"offers":   {"sms": false, "email": false, "push": false},
	}
)

// channelsOf is the player's channels per topic, security included (always on).
func channelsOf(ctx context.Context, q DBTX, playerID int64) (map[string]map[string]bool, error) {
	out := map[string]map[string]bool{"security": {"sms": true, "email": true, "push": true}}
	for topic, d := range defaults {
		out[topic] = map[string]bool{}
		for c, on := range d {
			out[topic][c] = on
		}
	}
	rows, err := New(q).Preferences(ctx, playerID)
	for _, p := range rows {
		out[p.Topic][p.Channel] = p.Enabled
	}
	return out, err
}

// notifications is GET /api/me/notifications?cursor&limit: the player's in-app notifications, newest first (the
// page renders each template in the reader's language), and their channel choices.
func (s *Service) notifications(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	in := r.URL.Query()
	p := NotificationsParams{PlayerID: actor.AccountID, Lim: page}
	if v := in.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPage {
			fail(w, invalid("limit", "common.validation.limit"))
			return
		}
		p.Lim = int32(n) //nolint:gosec // 1–200, checked above
	}
	if v := in.Get("cursor"); v != "" {
		raw, decErr := base64.RawURLEncoding.DecodeString(v)
		at, id, found := strings.Cut(string(raw), "|")
		t, timeErr := time.Parse(time.RFC3339Nano, at)
		n, idErr := strconv.ParseInt(id, 10, 64)
		if decErr != nil || !found || timeErr != nil || idErr != nil {
			fail(w, invalid("cursor", "common.validation.cursor"))
			return
		}
		p.AfterAt, p.AfterID = &t, &n
	}
	rows, err := New(s.Pool).Notifications(ctx, p)
	if err != nil {
		fail(w, err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, n := range rows {
		items = append(items, map[string]any{"id": strconv.FormatInt(n.ID, 10), "topic": n.Topic, "template": n.Template,
			"data": json.RawMessage(n.Data), "createdAt": n.CreatedAt.UTC(), "read": n.ReadAt != nil})
	}
	prefs, err := channelsOf(ctx, s.Pool, actor.AccountID)
	if err != nil {
		fail(w, err)
		return
	}
	out := map[string]any{"items": items, "preferences": prefs}
	if len(rows) == int(p.Lim) {
		last := rows[len(rows)-1]
		out["nextCursor"] = base64.RawURLEncoding.EncodeToString([]byte(last.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + strconv.FormatInt(last.ID, 10)))
	}
	office.WriteJSON(w, out)
}

// setPreferences is PUT /api/me/notification-preferences {topic: {sms?, email?, push?}}: the channels given change,
// the rest stay; security can't be turned off.
func (s *Service) setPreferences(w http.ResponseWriter, r *http.Request) {
	var in map[string]map[string]bool
	if !office.ReadJSON(w, r, &in) {
		return
	}
	for topic, set := range in {
		if _, ok := defaults[topic]; !ok {
			fail(w, invalid(topic, "common.validation.required"))
			return
		}
		for c := range set {
			if !slices.Contains(channels, c) {
				fail(w, invalid(topic, "common.validation.required"))
				return
			}
		}
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	office.PlainTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		q := New(tx)
		for topic, set := range in {
			for c, on := range set {
				if err := q.SetPreference(ctx, SetPreferenceParams{PlayerID: actor.AccountID, Topic: topic, Channel: c, Enabled: on}); err != nil {
					return 0, nil, err
				}
			}
		}
		prefs, err := channelsOf(ctx, tx, actor.AccountID)
		return http.StatusOK, map[string]any{"preferences": prefs}, err
	})
}
