---
status: aceptada
date: 2026-12-21
---

# Versiones mínimas de las librerías de validación de la API

Modifica [ADR-0015](0015-convenciones-api.md). Surge del hallazgo C-9 de la [revisión del backend](../revisiones/2026-12-21-revision-backend.md).

## Contexto y planteo del problema

ADR-0015 pone el middleware `oapi-codegen/nethttp-middleware` delante de los handlers generados en modo `strict-server`. El [README de oapi-codegen](https://github.com/oapi-codegen/oapi-codegen#requestresponse-validation-middleware) advierte que, en versiones anteriores, el middleware decodifica el cuerpo para validarlo y el handler lo decodifica **otra vez**. `encoding/json` compara los nombres de campo sin distinguir mayúsculas: `{"rol":"empleado","ROL":"dueno"}` se valida como `rol: empleado` y llega al handler como `dueno`, sin pasar por las restricciones del contrato.

El mismo README indica una segunda trampa: si el spec declara `security`, el middleware valida los esquemas de seguridad y llama a una `AuthenticationFunc`. En Grizz, el JWT ya lo valida `go-jwt-middleware`.

## Decisión

- Versiones mínimas, fijadas en `go.mod`:
  - `github.com/oapi-codegen/nethttp-middleware` ≥ **v1.3.1**
  - `github.com/getkin/kin-openapi` ≥ **v0.151.0**
  - `github.com/oapi-codegen/runtime` ≥ **v1.8.0**

  Con esas versiones, el middleware conserva el valor que validó y el handler generado lo usa, con nombres exactos, en lugar de volver a decodificar.
- No se activa `Options.DiscardValidatedValue`.
- `Options.AuthenticationFunc = openapi3filter.NoopAuthenticationFunc`: la autenticación es responsabilidad de `go-jwt-middleware` ([ADR-0016](0016-identidad-usuarios-auth0.md)).

### Consecuencias

- 👍 Lo que el handler recibe es exactamente lo que se validó.
- 👎 Bajar de versión cualquiera de las tres librerías reabre el problema. Lo cubre el test de abajo.

**Test obligatorio**: un `POST` con una clave repetida con otra capitalización (por ejemplo `"rol"` y `"ROL"`) da `400` o se procesa con el valor validado, nunca con el otro.
