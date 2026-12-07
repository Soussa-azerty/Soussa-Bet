// Package apigen holds the Go types and server interface generated from api/openapi.yaml. Don't edit
// apigen.gen.go by hand: change the contract and run `make gen` (or `go generate ./...`).
package apigen

//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.1 -config ../../api/oapi-codegen.yaml ../../api/openapi.yaml
