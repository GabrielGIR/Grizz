# API de Grizz

Go 1.24 o superior. Los comandos se corren desde esta carpeta (`api/`).

| Para | Comando |
|------|---------|
| Levantar la API en http://localhost:8080 | `go run ./cmd/api` |
| Correr todos los tests | `go test ./...` |
| Correr solo los de `/healthz` | `go test ./internal/plataforma/servidor -run Healthz` |
| Dar formato al código | `gofmt -w .` |

`PUERTO` cambia el puerto (por defecto, 8080). La API se apaga con Ctrl+C.

Quién hace qué: [plan de trabajo](../docs/plan-de-trabajo.md).
