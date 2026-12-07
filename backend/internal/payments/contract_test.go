//go:build integration

package payments_test

import (
	"errors"
	"net/http"
	"testing"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/payments"
)

// TestPaymentsAnswersMatchContract (Task 9.5): every payment route answers as openapi.yaml says, refusals included.
func TestPaymentsAnswersMatchContract(t *testing.T) {
	doc := authtest.Contract(t, "../../api/openapi.yaml")
	w := newWorld(t)
	y, owner := w.as(w.yassine), w.as(w.owner)
	c := func(method, path string, r authtest.Reply) { t.Helper(); authtest.Check(t, doc, method, path, r) }
	deposit := func(body map[string]any) authtest.Reply { return y.Do(http.MethodPost, "/api/deposits", body, key()) }

	opened := deposit(map[string]any{"method": "card", "amountMillimes": 50_000})
	c("POST", "/deposits", deposit(map[string]any{"method": "card", "amountMillimes": 50_000, "bonusCode": "NOPE"}))
	c("POST", "/deposits", opened)
	c("POST", "/deposits", deposit(map[string]any{"method": "cash", "amountMillimes": 50_000}))
	ref, _ := opened.Body["ref"].(string)
	c("GET", "/deposits/{ref}", y.Do(http.MethodGet, "/api/deposits/"+ref, nil, ""))
	w.hook(event("evt-1", ref, payments.DepositSucceeded, 50_000))
	c("GET", "/deposits/{ref}", y.Do(http.MethodGet, "/api/deposits/"+ref, nil, ""))
	c("GET", "/deposits/{ref}", y.Do(http.MethodGet, "/api/deposits/DP-999999", nil, ""))
	w.gw.DepositErr = errors.New("down")
	c("POST", "/deposits", deposit(map[string]any{"method": "card", "amountMillimes": 50_000}))
	w.gw.DepositErr = nil

	c("POST", "/withdrawals", w.withdraw(y, "bank", 10_000))
	c("POST", "/withdrawals", w.withdraw(y, "bank", 10_000_000))
	c("POST", "/withdrawals", w.withdraw(y, "voucher", 10_000))

	w.gw.PayoutErr = payments.ErrManual
	manual := w.withdrawn(y, 10_000)
	other := w.withdrawn(y, 5_000)
	w.hook(event("evt-2", ref, payments.DepositSucceeded, 1)) // flags the deposit: flag set in the queue
	c("GET", "/office/payments", owner.Do(http.MethodGet, "/api/office/payments", nil, ""))
	c("GET", "/office/payments", w.as(w.admin).Do(http.MethodGet, "/api/office/payments", nil, ""))
	c("POST", "/office/withdrawals/{ref}/paid", owner.Do(http.MethodPost, "/api/office/withdrawals/"+manual+"/paid", nil, key()))
	c("POST", "/office/withdrawals/{ref}/paid", owner.Do(http.MethodPost, "/api/office/withdrawals/"+manual+"/paid", nil, key()))
	c("POST", "/office/withdrawals/{ref}/failed", owner.Do(http.MethodPost, "/api/office/withdrawals/"+other+"/failed", nil, key()))
	c("POST", "/office/withdrawals/{ref}/failed", owner.Do(http.MethodPost, "/api/office/withdrawals/WD-999999/failed", nil, key()))
}
