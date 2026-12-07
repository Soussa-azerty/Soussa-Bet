package payments

import (
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"uuid"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
)

var devPage = template.Must(template.New("pay").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>Fake provider</title>
<body style="font-family:system-ui;max-width:32rem;margin:2rem auto;padding:0 1rem">
<h1>Fake provider (dev only)</h1>
<p>{{.Ref}} · {{.Amount}} · {{.Status}}</p>
<form method="post" action="?outcome=succeed"><button>Succeed</button></form>
<form method="post" action="?outcome=fail"><button>Fail</button></form>
<form method="post" action="?outcome=duplicate"><button>Succeed twice (same event)</button></form>
<form method="post" action="?outcome=late-fail"><button>Succeed, then fail</button></form>
</body></html>
`))

// devPage is the fake's hosted page for one of the player's payments: its buttons send the fake's signed webhooks,
// the nasty cases included.
func (s *Service) devPage(w http.ResponseWriter, r *http.Request) {
	p, ok := s.devPayment(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = devPage.Execute(w, map[string]string{"Ref": p.Ref, "Amount": money.Format(money.Millimes(p.Amount), "en"), "Status": p.Status})
}

// devPay sends the outcome's events through the webhook, as the provider would, then goes back to the app.
func (s *Service) devPay(w http.ResponseWriter, r *http.Request) {
	p, ok := s.devPayment(w, r)
	if !ok {
		return
	}
	succeeded, failed, back := DepositSucceeded, DepositFailed, "/wallet/deposits/"+p.Ref
	if p.Direction == "withdrawal" {
		succeeded, failed, back = PayoutSucceeded, PayoutFailed, "/api/dev/pay/"+p.Ref
	}
	ev := func(kind string) Event {
		e := Event{ID: "dev-" + uuid.New().String(), Ref: p.Ref, Kind: kind, Amount: money.Millimes(p.Amount), At: s.Now()}
		if p.ProviderRef != nil {
			e.ProviderRef = *p.ProviderRef
		}
		return e
	}
	var events []Event
	switch r.URL.Query().Get("outcome") {
	case "succeed":
		events = []Event{ev(succeeded)}
	case "fail":
		events = []Event{ev(failed)}
	case "duplicate":
		e := ev(succeeded)
		events = []Event{e, e}
	case "late-fail":
		events = []Event{ev(succeeded), ev(failed)}
	default:
		httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "Unknown outcome.", nil)
		return
	}
	for _, e := range events {
		req := s.Dev.Delivery(e, s.Now()).WithContext(r.Context())
		req.SetPathValue("provider", s.Provider)
		s.webhook(httptest.NewRecorder(), req)
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}

func (s *Service) devPayment(w http.ResponseWriter, r *http.Request) (DevPaymentRow, bool) {
	actor, _ := auth.ActorFrom(r.Context())
	p, err := New(s.Pool).DevPayment(r.Context(), DevPaymentParams{Ref: r.PathValue("ref"), Provider: s.Provider, PlayerID: actor.AccountID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpx.WriteProblem(w, http.StatusNotFound, "NOT_FOUND", "Not found.", nil)
		return p, false
	case err != nil:
		internal(w, r, err)
		return p, false
	}
	return p, true
}
