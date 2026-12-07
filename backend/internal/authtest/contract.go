package authtest

import (
	"mime"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// Contract loads backend/api/openapi.yaml (path from the test's package), the file the frontend's schemas and
// mocks follow.
func Contract(t testing.TB, path string) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// Check fails t unless r is a documented answer of method path (the openapi template): its status is listed and a
// JSON body matches the schema; a 204 has no body and a CSV answer is listed as text/csv.
func Check(t testing.TB, doc *openapi3.T, method, path string, r Reply) {
	t.Helper()
	item := doc.Paths.Value(path)
	if item == nil || item.GetOperation(method) == nil {
		t.Errorf("%s %s isn't in openapi.yaml", method, path)
		return
	}
	resp := item.GetOperation(method).Responses.Status(r.Status)
	if resp == nil {
		t.Errorf("%s %s answered %d, which openapi.yaml doesn't list: %s", method, path, r.Status, r.Raw)
		return
	}
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch {
	case r.Status == 204:
		if r.Raw != "" || len(resp.Value.Content) != 0 {
			t.Errorf("%s %s 204 has a body (%q) or openapi.yaml gives it one", method, path, r.Raw)
		}
		return
	case media == "text/csv":
		if resp.Value.Content.Get("text/csv") == nil {
			t.Errorf("%s %s %d is CSV, which openapi.yaml doesn't say", method, path, r.Status)
		}
		return
	}
	json := resp.Value.Content.Get("application/json")
	if json == nil || json.Schema == nil {
		t.Errorf("%s %s %d has no JSON schema", method, path, r.Status)
		return
	}
	if err := json.Schema.Value.VisitJSON(r.Body); err != nil {
		t.Errorf("%s %s %d doesn't match openapi.yaml: %v\n%s", method, path, r.Status, err, r.Raw)
	}
}
