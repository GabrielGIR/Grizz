// Package api existe solo para declarar qué código se genera. Las versiones van
// fijas: con otra, el resultado cambia y el CI lo marca como desactualizado.
package api

//go:generate go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.32.0 generate
//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0 -config oapi-codegen.yaml openapi.yaml
