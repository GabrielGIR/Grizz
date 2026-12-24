# Registro de decisiones de arquitectura (ADR)

Formato: [MADR](https://adr.github.io/madr/). Cada ADR registra **una** decisión, por qué se tomó y qué se descartó.
Un ADR aceptado no se edita: si la decisión cambia, se escribe uno nuevo que lo reemplaza y se marca el viejo como `reemplazada por ADR-XXXX`. Si el nuevo solo corrige o completa una parte, el viejo se marca `modificada por ADR-XXXX` y sigue vigente en lo demás: **leé los dos**.

Vista de conjunto: [diseño del sistema](../arquitectura/diseno-del-sistema.md). Qué hace el producto: [requisitos del MVP](../requisitos/mvp.md).

| N.º | Decisión | Estado |
|-----|----------|--------|
| [0001](0001-monolito-modular.md) | Monolito modular: núcleo común + módulos por rubro | modificada por 0033 |
| [0002](0002-go-net-http.md) | Backend en Go con `net/http` de la librería estándar | modificada por 0015 y 0016 |
| [0003](0003-postgres-neon.md) | PostgreSQL administrado en Neon (São Paulo) | aceptada |
| [0004](0004-multi-tenant-rls.md) | Multi-tenant con `negocio_id` + Row-Level Security | modificada por 0014 |
| [0005](0005-goose-sqlc.md) | Migraciones con goose y consultas con sqlc | aceptada |
| [0006](0006-contrato-openapi.md) | Contrato OpenAPI escrito primero | modificada por 0015, 0030 y 0033 |
| [0007](0007-stock-movimientos-saldo.md) | Stock como movimientos + saldo, con `numeric` | modificada por 0013 y 0028 |
| [0008](0008-costo-promedio-ponderado.md) | Costo de lo vendido por promedio ponderado | modificada por 0013 |
| [0009](0009-uuid-v7.md) | UUID v7 como identificador | modificada por 0026 |
| [0010](0010-auth0.md) | Autenticación con Auth0 | modificada por 0016 y 0033 |
| [0011](0011-deploy-lambda-amplify.md) | Deploy: API en Lambda, front en Amplify Hosting | modificada por 0017, 0028, 0030 y 0032 |
| [0012](0012-terraform.md) | Infraestructura como código con Terraform | modificada por 0032 |
| [0013](0013-anulacion-compras-y-concurrencia-stock.md) | Anulación de compras y escritura concurrente del stock | modificada por 0028 y 0033 |
| [0014](0014-roles-y-endurecimiento-rls.md) | Roles de base de datos y endurecimiento de RLS | modificada por 0025, 0028, 0031 y 0033 |
| [0015](0015-convenciones-api.md) | Convenciones de la API: validación, decimales, idempotencia, paginación | modificada por 0024, 0026, 0028 y 0031 |
| [0016](0016-identidad-usuarios-auth0.md) | Identidad con Auth0: claims, email verificado, una cuenta por email | modificada por 0029 y 0031 |
| [0017](0017-observabilidad-y-operacion.md) | Observabilidad y operación del despliegue | modificada por 0028 y 0032 |
| [0018](0018-datos-externos-cotizaciones-ipc.md) | Tareas programadas: cotizaciones del dólar, IPC y borrado de negocios | modificada por 0023, 0027, 0028, 0032 y 0033 |
| [0019](0019-landing-react-vite.md) | Landing en React + Vite dentro del repo, no en Framer | modificada por 0020 y 0034 |
| [0020](0020-prerender-landing.md) | Prerender de la landing en el build | modificada por 0021 y 0034 |
| [0021](0021-bosque-dibujado-tema-oscuro.md) | Bosque dibujado en el tema oscuro, en lugar de fotos | modificada por 0022 |
| [0022](0022-paisaje-dibujado-ambos-temas.md) | Paisaje dibujado también en el tema claro, y transición entre temas | aceptada |
| [0023](0023-estado-suscripcion-y-solo-lectura.md) | Estado de la suscripción calculado y salida del modo solo lectura | modificada por 0033 |
| [0024](0024-versiones-minimas-validacion.md) | Versiones mínimas de las librerías de validación de la API | aceptada |
| [0025](0025-permisos-por-columna.md) | `UPDATE` por columna en todas las tablas | aceptada |
| [0026](0026-ids-del-cliente-y-venta-idempotente.md) | IDs generados por el cliente y orden de la venta idempotente | modificada por 0033 |
| [0027](0027-tareas-programadas-reintentos-y-avisos.md) | Tareas programadas: reintentos, fuente de respaldo y avisos de la purga | modificada por 0029, 0032 y 0033 |
| [0028](0028-ajustes-menores-revision.md) | Ajustes menores de la revisión del backend | modificada por 0031 |
| [0029](0029-emails-ses-aviso-de-borrado.md) | Emails con Amazon SES: autenticación y aviso de borrado | modificada por 0032 |
| [0030](0030-orden-de-arranque-y-ubicacion-contrato.md) | Arranque en local, AWS al final, y `openapi.yaml` dentro de `api/` | modificada por 0031 |
| [0031](0031-decisiones-del-esqueleto.md) | Decisiones tomadas al construir el esqueleto de la API | modificada por 0033 |
| [0032](0032-publicacion-y-operacion-en-aws.md) | Cómo se publica y se opera Grizz en AWS | aceptada |
| [0033](0033-decisiones-al-construir-el-mvp.md) | Decisiones tomadas al construir el MVP: API, datos y app | aceptada |
| [0034](0034-paginas-y-fuentes-propias-landing.md) | Landing con más de una página prerenderizada, y fuentes servidas por el sitio | aceptada |

**Menciones que ya no rigen**: ADR-0001 nombra `clientes` y «caja», y ADR-0014 nombra `clientes`. Los clientes y la caja salieron del MVP ([requisitos](../requisitos/mvp.md#1-alcance), decidido el 15/12/2026). Esos ADR no se editan porque están aceptados: esas menciones no rigen.

## Plantilla para nuevos ADRs

```markdown
---
status: propuesta | aceptada | rechazada | reemplazada por ADR-XXXX
date: AAAA-MM-DD
---

# Título corto en forma de decisión

## Contexto y planteo del problema
## Factores de decisión
## Opciones consideradas
## Decisión
### Consecuencias
## Más información
```
