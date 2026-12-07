//go:build integration

package counter_test

import (
	"fmt"
	"net/http"
	"testing"

	"soussabet/backend/internal/authtest"
)

// TestCounterAnswersMatchContract (plan Task 6.7): every counter and cash-out code route answers as openapi.yaml
// says, refusals included.
func TestCounterAnswersMatchContract(t *testing.T) {
	doc := authtest.Contract(t, "../../api/openapi.yaml")
	w, staff := desk(t, 200_000)
	player := w.as(w.yassine)
	keyN := 10
	key := func() string { keyN++; return fmt.Sprintf("6f1c2a52-6c0e-4a52-9a6f-0d7c1b9e1a%02d", keyN) }
	c := func(method, path string, r authtest.Reply) { t.Helper(); authtest.Check(t, doc, method, path, r) }

	c("GET", "/office/counter", staff.Do(http.MethodGet, "/api/office/counter", nil, ""))
	c("GET", "/office/counter/players", staff.Do(http.MethodGet, "/api/office/counter/players?q=yass", nil, ""))
	c("GET", "/office/counter/players/{id}", staff.Do(http.MethodGet, "/api/office/counter/players/"+w.yassine.PublicID, nil, ""))
	c("GET", "/office/counter/players/{id}", staff.Do(http.MethodGet, "/api/office/counter/players/"+w.ines.PublicID, nil, ""))
	c("POST", "/office/counter/top-ups", staff.Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 10_000), key()))
	c("POST", "/office/counter/top-ups", staff.Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 0), key()))
	c("POST", "/office/counter/top-ups", staff.Do(http.MethodPost, "/api/office/counter/top-ups", topUpBody(w.yassine.PublicID, 900_000_000), key()))

	c("POST", "/office/counter/cash-outs", cashOut(staff, w.yassine.PublicID, 0, key()))           // 400
	c("POST", "/office/counter/cash-outs", cashOut(staff, w.yassine.PublicID, 20_000, key()))      // 201
	c("POST", "/office/counter/cash-outs", cashOut(staff, w.yassine.PublicID, 900_000_000, key())) // 409

	made := requestCode(player, 30_000, key())
	c("POST", "/cash-out-codes", made)
	c("POST", "/cash-out-codes", requestCode(player, 10_000, key())) // 409 CODE_ACTIVE
	ref, plain := made.Body["ref"].(string), made.Body["code"].(string)
	c("GET", "/cash-out-codes/current", player.Do(http.MethodGet, "/api/cash-out-codes/current", nil, ""))
	c("POST", "/cash-out-codes/{ref}/resend", player.Do(http.MethodPost, "/api/cash-out-codes/"+ref+"/resend", nil, "")) // 429
	c("POST", "/office/counter/codes/check", staff.Do(http.MethodPost, "/api/office/counter/codes/check", map[string]any{"code": plain}, ""))
	c("POST", "/office/counter/codes/check", staff.Do(http.MethodPost, "/api/office/counter/codes/check", map[string]any{"code": "00000O"}, ""))
	c("POST", "/office/counter/codes/{ref}/pay", staff.Do(http.MethodPost, "/api/office/counter/codes/"+ref+"/pay", map[string]any{"code": plain}, key()))
	c("POST", "/office/counter/codes/{ref}/pay", staff.Do(http.MethodPost, "/api/office/counter/codes/"+ref+"/pay", map[string]any{"code": plain}, key())) // 409
	c("GET", "/cash-out-codes/current", player.Do(http.MethodGet, "/api/cash-out-codes/current", nil, ""))                                                 // 404
	another := requestCode(player, 10_000, key())
	ref2, _ := another.Body["ref"].(string)
	w.clock.pastCooldown()
	c("POST", "/cash-out-codes/{ref}/resend", player.Do(http.MethodPost, "/api/cash-out-codes/"+ref2+"/resend", nil, ""))
	c("DELETE", "/cash-out-codes/{ref}", player.Do(http.MethodDelete, "/api/cash-out-codes/"+ref2, nil, key()))
	c("DELETE", "/cash-out-codes/{ref}", player.Do(http.MethodDelete, "/api/cash-out-codes/"+ref2, nil, key())) // 409

	c("GET", "/office/players", staff.Do(http.MethodGet, "/api/office/players?filter=today", nil, ""))
	c("GET", "/office/players", staff.Do(http.MethodGet, "/api/office/players?filter=idCheck", nil, ""))
	c("GET", "/office/reports/transfers", staff.Do(http.MethodGet, "/api/office/reports/transfers", nil, ""))
	c("GET", "/office/reports/counter-games", staff.Do(http.MethodGet, "/api/office/reports/counter-games", nil, ""))
}
