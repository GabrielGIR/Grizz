---
status: aceptada
date: 2026-12-14
---

# Migraciones con goose y consultas con sqlc

## Contexto y planteo del problema

El esquema va a evolucionar: cada plantilla nueva agrega tablas, y las líneas de venta se extienden ([ADR-0001](0001-monolito-modular.md)). Hay que versionar el esquema y decidir cómo escribe consultas el código Go. El autor quiere aprender SQL de verdad, no esconderlo.

## Factores de decisión

- Migraciones en SQL plano, revisables en un PR.
- Ejecutables desde CI y desde el binario, sin instalar herramientas en producción.
- Consultas con tipos chequeados al compilar.
- Usar features de Postgres (RLS, `CHECK`, `numeric`, CTEs) sin pelear con una abstracción.

## Opciones consideradas

**Migraciones**

1. **goose** (`pressly/goose`): archivos `.sql` numerados, `-- +goose Up/Down`, se embeben con `embed.FS`.
2. **golang-migrate**: archivos `up/down` separados, muy usado.
3. **Atlas**: esquema declarativo, calcula el diff.

**Acceso a datos**

1. **sqlc**: escribís SQL, genera funciones y structs Go tipados.
2. **GORM / ent**: ORM o generador por esquema en código.
3. **`pgx` a mano**: consultas en strings, escaneo manual.

## Decisión

**goose + sqlc**.

- Migraciones en `api/migraciones/NNNN_descripcion.sql`, embebidas con `//go:embed` y ejecutadas con el rol `app_migraciones` ([ADR-0004](0004-multi-tenant-rls.md)) en un paso de CI previo al deploy (nunca en el arranque de la Lambda).
- Una migración aplicada en producción **no se edita**: se corrige con una nueva.
- Las migraciones deben ser **aditivas** siempre que se pueda (agregar columna nullable, después poblarla, después volverla `NOT NULL`).
- sqlc lee las migraciones de goose como esquema y genera código con el driver `pgx/v5`. Override de tipos: `numeric` → `shopspring/decimal`, `uuid` → `google/uuid`.
- Las consultas reciben un `pgx.Tx` (`queries.WithTx(tx)`) para correr dentro de la transacción que fijó el contexto RLS.

### Consecuencias

- 👍 SQL explícito: lo que se ejecuta es lo que se lee.
- 👍 Errores de columnas o tipos aparecen al generar, no en producción.
- 👍 goose es una librería Go: también sirve para correr migraciones en los tests de integración.
- 👎 Las consultas dinámicas (filtros opcionales combinables) son incómodas en sqlc. Se resuelven con `sqlc.narg()` y `COALESCE`, o con algún SQL armado a mano y testeado.
- 👎 Los `Down` de goose rara vez son seguros con datos reales; en producción se avanza, no se vuelve atrás.

## Más información

- [goose](https://github.com/pressly/goose)
- [sqlc: documentación](https://docs.sqlc.dev/)
- [golang-migrate](https://github.com/golang-migrate/migrate) y [Atlas](https://atlasgo.io/) (alternativas)
