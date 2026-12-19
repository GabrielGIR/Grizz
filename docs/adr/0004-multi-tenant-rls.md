---
status: aceptada, modificada por ADR-0014
date: 2026-12-14
---

# Multi-tenant con `negocio_id` + Row-Level Security

## Contexto y planteo del problema

Muchos negocios comparten la plataforma. Que el negocio A vea una venta del negocio B sería el peor bug posible: fuga de datos financieros. ¿Cómo se separan los datos de cada negocio (*tenant*)?

## Factores de decisión

- El aislamiento no puede depender de que cada consulta "se acuerde" del filtro.
- Costo y operación razonables para cientos o miles de negocios chicos.
- Migraciones simples: una sola versión del esquema.
- Dashboards y reportes por negocio rápidos.

## Opciones consideradas

1. **Base compartida, columna `negocio_id`, filtro solo en la aplicación.**
2. **Base compartida, columna `negocio_id` + Row-Level Security (RLS) de Postgres.**
3. **Un schema por negocio.**
4. **Una base por negocio.**

## Decisión

Opción 2, con estas reglas:

1. **Toda tabla de negocio tiene `negocio_id uuid NOT NULL`.**
2. **RLS activado y forzado** (`ENABLE` + `FORCE ROW LEVEL SECURITY`) con una política `USING` / `WITH CHECK` sobre `negocio_id`.
3. **Dos roles de Postgres**:
   - `app_migraciones`: dueño de las tablas, corre goose.
   - `app_api`: rol de la API, **sin** `BYPASSRLS`, sin ser dueño, con solo `SELECT/INSERT/UPDATE` (no `DELETE`: nada se borra).
4. **Contexto por transacción**: cada request abre una transacción y ejecuta `SELECT set_config('app.negocio_id', $1, true)` (equivale a `SET LOCAL`). Lo mismo para `app.usuario_id`.
5. **Negocio activo**: el front lo manda en el header `X-Negocio-Id`. Un middleware verifica en `membresias` que el usuario autenticado pertenece a ese negocio **antes** de fijar el contexto.
6. **Claves foráneas compuestas** `(negocio_id, id)`: impiden que una fila del negocio A referencie una del negocio B (los chequeos de FK no pasan por RLS).
7. **Test de aislamiento obligatorio** en CI: con dos negocios, el rol `app_api` en el contexto de A no lee, no inserta ni actualiza filas de B.

### Consecuencias

- 👍 Defensa en profundidad: aunque una consulta olvide el `WHERE negocio_id`, la base filtra.
- 👍 Un esquema, una migración, un pool de conexiones.
- 👍 Patrón conocido y bien documentado (buen material de portfolio).
- 👎 Trampas sutiles: vistas sin `security_invoker`, funciones `SECURITY DEFINER`, `current_setting` vacío, roles dueños. Ver la [guía de RLS](../guias/rls.md).
- 👎 Un negocio muy grande comparte recursos con los demás ("vecino ruidoso"). Aceptable en este segmento.
- 👎 Los índices deben empezar por `negocio_id` para que el filtro sea barato.

## Más información

- [Guía de estudio de RLS](../guias/rls.md) (este repo)
- PostgreSQL, [Row Security Policies](https://www.postgresql.org/docs/current/ddl-rowsecurity.html)
- AWS Database Blog, [Multi-tenant data isolation with PostgreSQL Row Level Security](https://aws.amazon.com/blogs/database/multi-tenant-data-isolation-with-postgresql-row-level-security/)
