---
status: aceptada, modificada por ADR-0015 y ADR-0016
date: 2026-12-14
---

# Backend en Go con `net/http` de la librería estándar

## Contexto y planteo del problema

El proyecto prioriza el **portfolio y el aprendizaje**: el autor quiere aprender Go. Hay que elegir lenguaje y, dentro de Go, si usar un framework web (Gin, Echo, Fiber, Chi) o la librería estándar.

## Factores de decisión

- Objetivo explícito de aprender Go "de verdad", no un framework.
- La API va a ser consumida por la web y, más adelante, por una app nativa.
- Pocas dependencias = menos mantenimiento para un desarrollador solo.
- Debe correr igual en local y en AWS Lambda (ver [ADR-0011](0011-deploy-lambda-amplify.md)).

## Opciones consideradas

1. **`net/http` estándar** (Go ≥ 1.22: rutas con método y comodines, `r.PathValue`).
2. **Chi**: router liviano compatible con `net/http`.
3. **Gin / Echo / Fiber**: frameworks con su propio contexto y tipos de handler.

## Decisión

Opción 1. Desde Go 1.22 el `ServeMux` estándar soporta `GET /ventas/{id}`, que era el motivo principal para usar un router externo. Los middlewares son funciones `func(http.Handler) http.Handler`.

Librerías complementarias (no frameworks):

- `pgx/v5`: driver de Postgres.
- `shopspring/decimal`: plata y cantidades (ver [ADR-0007](0007-stock-movimientos-saldo.md)).
- `log/slog` (estándar): logs JSON.
- `auth0/go-jwt-middleware`: validación de JWT (ver [ADR-0010](0010-auth0.md)).

### Consecuencias

- 👍 Lo aprendido es Go puro y transferible.
- 👍 Compatibilidad total con el código generado por `oapi-codegen` en modo `std-http` ([ADR-0006](0006-contrato-openapi.md)).
- 👍 El servidor es un `http.Server` común; corre en Lambda sin cambios vía Lambda Web Adapter.
- 👎 Hay que escribir a mano lo que un framework trae (binding, manejo de errores centralizado). Mitigado: el binding y la validación los genera `oapi-codegen`.
- 👎 Curva de aprendizaje de Go en paralelo al producto: el MVP tarda más.

## Más información

- Go blog, [Routing Enhancements for Go 1.22](https://go.dev/blog/routing-enhancements)
- [Documentación de `net/http`](https://pkg.go.dev/net/http)
- Alex Edwards, *Let's Go* y *Let's Go Further* (libros sobre apps web con la librería estándar)
