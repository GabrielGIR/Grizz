---
status: aceptada, modificada por ADR-0031
date: 2026-12-23
---

# Arranque en local, AWS al final, y `openapi.yaml` dentro de `api/`

Modifica [ADR-0006](0006-contrato-openapi.md) (ubicación del contrato) y [ADR-0011](0011-deploy-lambda-amplify.md) (producción desde la primera semana).

## Contexto y planteo del problema

1. ADR-0011 pedía tener producción desde la primera semana. AWS es lo que más tiempo lleva preparar, y la API es un `http.Server` común que corre igual en local.
2. ADR-0006 pone `openapi.yaml` en la raíz del repo y [ADR-0015](0015-convenciones-api.md) lo embebe con `//go:embed`. No se puede: `go:embed` solo incluye archivos de la carpeta del paquete o de sus subcarpetas, y el módulo Go vive en `api/`.

## Opciones consideradas

**Arranque**: (1) AWS primero, como decía ADR-0011; (2) **esqueleto en local y AWS al final**.
**Contrato**: (1) en la raíz, copiado a `api/` por un script; (2) **en `api/openapi.yaml`**, de donde también lo lee el generador de TypeScript.

## Decisión

Opción 2 en los dos casos. El esqueleto se construye en este orden, contra un Postgres 17 local:

| # | Qué | Está listo cuando |
|---|-----|-------------------|
| 1 | Estructura de `api/`, configuración y `GET /healthz` | El servidor levanta y responde |
| 2 | Docker Compose con Postgres 17 y los roles de base | `app_api` se conecta y no puede saltear RLS |
| 3 | Migraciones de `usuarios`, `negocios`, `sucursales`, `membresias` | Corren desde cero, con RLS y permisos por columna |
| 4 | `EnUsuario`, `EnNegocio` y tests de aislamiento | Un negocio no puede ver ni tocar datos de otro |
| 5 | Middlewares: logs, errores, JWT con clave de prueba, validación del contrato | `GET /v1/me` funciona de punta a punta |
| 6 | CI en GitHub Actions | Tests y código generado se verifican en cada push |

- `openapi.yaml` nace en el punto 5 con lo mínimo (`/healthz` y `/v1/me`) y crece con cada caso de uso.
- Después del esqueleto se conecta **Neon** y luego **Auth0** (tenant de desarrollo), en lugar de la clave de prueba.
- **AWS** (`infra/bootstrap`, Terraform, Lambda, API Gateway, alarmas) queda para el final, con un deploy de prueba bastante antes de lanzar. El momento exacto está por definir.

### Consecuencias

- 👍 Se avanza sin ninguna cuenta externa.
- 👍 Un solo `openapi.yaml`, sin copias.
- 👎 Los problemas propios de Lambda (arranque en frío, límites, permisos) aparecen tarde. Los acota el deploy de prueba.
