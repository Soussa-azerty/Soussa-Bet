package player

import (
	"net/http"
	"strings"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/office"
)

// results turns a sign-in event (SI-) or a session's end into the Security page's words.
var results = map[string]string{"ok": "signedIn", "password_change_required": "signedIn", "ended:LOGOUT": "loggedOut",
	"ended:SIGNED_OUT_ELSEWHERE": "signedOutElsewhere", "ended:IP_CHANGED": "ipChanged", "ended:DEVICE_CHANGED": "deviceChanged"}

func result(raw string) string {
	if r, ok := results[raw]; ok {
		return r
	}
	if strings.HasPrefix(raw, "ended:") {
		return "ended"
	}
	return "refused" // a wrong password, a second device, a paused account: the attempt didn't sign in
}

// sessions is GET /api/me/sessions: this device (one device per account, spec §5.4) and the recent sign-ins and
// sign-outs, IPs masked.
func (s *Service) sessions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	q := New(s.Pool)
	this, err := q.ThisSession(ctx, actor.SessionID)
	if err != nil {
		fail(w, err)
		return
	}
	rows, err := q.Activity(ctx, &actor.AccountID)
	if err != nil {
		fail(w, err)
		return
	}
	recent := make([]map[string]any, 0, len(rows))
	for _, x := range rows {
		var device map[string]string
		if x.Label != "" {
			device = map[string]string{"kind": x.Kind, "label": x.Label}
		}
		recent = append(recent, map[string]any{"at": x.At.UTC(), "ref": x.Ref, "result": result(x.Result), "ip": auth.MaskIP(x.Ip), "device": device})
	}
	office.WriteJSON(w, map[string]any{
		"thisDevice": map[string]any{"kind": this.Kind, "label": this.Label, "ip": auth.MaskIP(this.Ip), "since": this.CreatedAt.UTC()},
		"recent":     recent,
	})
}
