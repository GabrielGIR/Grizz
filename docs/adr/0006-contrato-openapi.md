---
status: aceptada, modificada por ADR-0015, ADR-0030 y ADR-0033
date: 2026-12-14
---

# Contrato OpenAPI escrito primero

## Contexto y planteo del problema

La API la consumen hoy la web (React + TypeScript) y mañana una app nativa. Sin un contrato, cada cliente copia los tipos a mano y se desincronizan sin aviso: se renombra un campo en Go y el front se rompe en producción.

## Factores de decisión

- Una sola fuente de verdad para los dos lados.
- Que un desajuste falle **al compilar**, no en producción.
- Mantener los handlers en `net/http` puro ([ADR-0002](0002-go-net-http.md)).
- Documentación navegable de la API (valor de portfolio).

## Opciones consideradas

1. **OpenAPI escrito primero (spec-first)**: `openapi.yaml` a mano, se genera código para ambos lados.
2. **Código primero**: anotaciones en Go (`swaggo`) generan el spec.
3. **Sin contrato**: tipos duplicados a mano.
4. **gRPC / Connect**: contrato en Protobuf.
5. **GraphQL**.

## Decisión

Opción 1.

- `openapi.yaml` en la raíz del repo (OpenAPI 3.x).
- **Go**: `oapi-codegen` con el generador `std-http` (y `strict-server`) produce la interfaz que implementan los handlers, el ruteo y los tipos de request/response.
- **TypeScript**: `openapi-typescript` genera los tipos; `openapi-fetch` es un cliente liviano tipado sobre esos tipos, usado desde TanStack Query.
- CI regenera el código y falla si hay diferencias sin commitear.
- Errores con formato uniforme: `application/problem+json` (RFC 9457).
- Documentación servida con Scalar o Swagger UI en `/docs` (solo fuera de producción, o protegida).

### Consecuencias

- 👍 Renombrar un campo rompe la compilación en `api/` y `client/` a la vez.
- 👍 La app nativa futura parte de un contrato ya probado.
- 👍 La validación de entrada (tipos, obligatorios, formatos) se declara una vez.
- 👎 Se escribe y mantiene YAML.
- 👎 Hay que aprender las convenciones del generador.
- 👎 Las reglas de negocio (stock suficiente, venta anulable) **no** van en el spec: siguen en el dominio.

## Más información

- [Especificación OpenAPI](https://spec.openapis.org/oas/latest.html)
- [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)
- [openapi-typescript / openapi-fetch](https://openapi-ts.dev/)
- [RFC 9457: Problem Details for HTTP APIs](https://www.rfc-editor.org/rfc/rfc9457)
