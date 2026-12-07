package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func problemSchema(t *testing.T) *openapi3.Schema {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatalf("load openapi.yaml: %v", err)
	}
	ref, ok := doc.Components.Schemas["Problem"]
	if !ok {
		t.Fatal("openapi.yaml has no Problem schema")
	}
	return ref.Value
}

func TestProblemMatchesSchema(t *testing.T) {
	schema := problemSchema(t)
	for _, details := range []any{nil, map[string]any{"reason": "NO_SESSION"}} {
		w := httptest.NewRecorder()
		WriteProblem(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Log in to continue.", details)
		var body any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if err := schema.VisitJSON(body); err != nil {
			t.Errorf("WriteProblem body %s doesn't match the Problem schema: %v", w.Body.String(), err)
		}
	}
	// The check itself must be able to fail: a body without `code` is not a Problem.
	if err := schema.VisitJSON(map[string]any{"message": "x"}); err == nil {
		t.Error("a body without code passed the Problem schema")
	}
}
