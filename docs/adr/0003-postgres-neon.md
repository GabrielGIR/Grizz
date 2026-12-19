---
status: aceptada
date: 2026-12-14
---

# PostgreSQL administrado en Neon (São Paulo)

## Contexto y planteo del problema

Los datos son financieros y relacionales (ventas, líneas, stock, movimientos), y la consistencia es un requisito central: nada se borra ni se edita. Hay que elegir motor y proveedor. Los usuarios están en Argentina y el presupuesto inicial es cercano a cero.

## Factores de decisión

- Transacciones ACID, `CHECK`, claves foráneas compuestas, `numeric` exacto.
- Row-Level Security para aislar negocios ([ADR-0004](0004-multi-tenant-rls.md)).
- Latencia baja desde Argentina.
- Capa gratuita mientras no haya clientes.
- Compatible con conexiones desde AWS Lambda (muchas conexiones cortas).

## Opciones consideradas

1. **Neon** (Postgres serverless) en `aws-sa-east-1`.
2. **Amazon RDS for PostgreSQL** en `sa-east-1`.
3. **Supabase** (Postgres + servicios).
4. **Postgres de Amplify Gen 3**: descartado porque Gen 3 no corre Go y no tiene región en Sudamérica.

## Decisión

Opción 1, **Neon en São Paulo** (`aws-sa-east-1`), Postgres 17 o superior.

- La app usa el **endpoint con pooler** (PgBouncer, `-pooler` en el host): soporta las conexiones efímeras de Lambda.
- Migraciones y `pg_dump` usan el **endpoint directo** (sin pooler).
- La región se fija al crear el proyecto y **no se puede cambiar**.

### Consecuencias

- 👍 Capa gratuita, escala a cero, branches de base para pruebas.
- 👍 Misma región que la Lambda: latencia API↔DB mínima.
- 👎 **Arranque en frío**: si la base escaló a cero, la primera consulta tarda más. Se suma al arranque en frío de Lambda.
- 👎 El pooler trabaja en modo transacción: todo estado de sesión debe ser `LOCAL` a la transacción (ver [guía de RLS](../guias/rls.md)). Si aparecen errores de *prepared statements* con `pgx`, configurar `default_query_exec_mode` a `exec` o `simple_protocol`.
- 👎 La ventana de restauración del plan gratuito es corta: se complementa con backups propios ([guía de backups](../guias/backups.md)).
- 🔁 Migrar a RDS es posible: es Postgres estándar, se mueve con `pg_dump`/`pg_restore`.

## Más información

- Neon, [Regiones](https://neon.com/docs/introduction/regions)
- Neon, [São Paulo disponible](https://neon.com/docs/changelog/2025-02-28)
- Neon, [Connection pooling](https://neon.com/docs/connect/connection-pooling)
- Neon, [Branching](https://neon.com/docs/introduction/branching)
