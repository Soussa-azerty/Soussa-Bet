//go:build integration

package auth_test

import (
	"net/http"
	"testing"
)

// TestAuditListOwnerOnly (plan Task 4.11): the owner reads every staff action, newest first, page by page;
// nobody else can.
func TestAuditListOwnerOnly(t *testing.T) {
	w := newWorld(t)
	owner := w.ownerSignedIn()
	for range 3 {
		owner.do(http.MethodPost, "/api/office/accounts/"+w.player.PublicID+"/password", map[string]any{"generate": true})
	}
	r := owner.do(http.MethodGet, "/api/office/audit?limit=2", nil)
	items, _ := r.body["items"].([]any)
	next, _ := r.body["nextCursor"].(string)
	if r.status != http.StatusOK || len(items) != 2 || next == "" {
		t.Fatalf("first page: %d %s, want 2 items and a cursor", r.status, r.raw)
	}
	first, _ := items[0].(map[string]any)
	if first["action"] != "password.reset" || first["actorId"] != "OWNER" || first["targetId"] != w.player.PublicID || first["ip"] != "196.203.1.14" {
		t.Fatalf("audit item = %v", first)
	}
	r = owner.do(http.MethodGet, "/api/office/audit?limit=2&cursor="+next, nil)
	rest, _ := r.body["items"].([]any)
	if r.status != http.StatusOK || len(rest) != 1 || r.body["nextCursor"] != nil {
		t.Fatalf("second page: %d %s, want the last item and no cursor", r.status, r.raw)
	}
	for _, bad := range []string{"limit=0", "limit=201", "cursor=abc"} {
		if r := owner.do(http.MethodGet, "/api/office/audit?"+bad, nil); r.status != http.StatusBadRequest {
			t.Errorf("?%s: %d, want 400", bad, r.status)
		}
	}
	sa := w.office()
	sa.ip = "196.203.1.30"
	enroll(t, sa, "50 000 002", "super-demo")
	if r := sa.do(http.MethodGet, "/api/office/audit", nil); r.status != http.StatusForbidden {
		t.Fatalf("super admin reads the audit log: %d, want 403", r.status)
	}
}
