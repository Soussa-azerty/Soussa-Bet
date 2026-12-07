package httpx

import (
	"encoding/json"
	"net/http"
)

type problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// Problem is a refusal returned as an error, for example from inside a transaction (which then rolls back);
// whoever writes the answer sends it with WriteProblem. The fields follow WriteProblem's arguments.
type Problem struct {
	Status  int
	Code    string
	Message string
	Details any
}

func (p Problem) Error() string { return p.Code }

// WriteProblem answers with the error body every client expects: { code, message, details }.
func WriteProblem(w http.ResponseWriter, status int, code, message string, details any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem{Code: code, Message: message, Details: details})
}
