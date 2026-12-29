---
status: aceptada, modificada por ADR-0013 y ADR-0028
date: 2026-12-14
---

# Stock como movimientos + saldo, con `numeric`

## Contexto y planteo del problema

El stock es el dato más delicado de la plantilla de compra-venta. Lo modifican las compras, las ventas, las anulaciones, los ajustes (merma, rotura), las transferencias entre sucursales y la carga inicial por CSV. Hay que poder responder **por qué** hay 7 unidades, que el número sea siempre correcto aunque dos ventas compitan por la última unidad, y soportar cantidades decimales (kg, litros, metros).

## Factores de decisión

- Auditoría: cada cambio de stock tiene un origen identificable.
- Consultas de stock rápidas (listados, alertas, ventas).
- Consistencia bajo concurrencia.
- Regla de negocio: nada se edita ni se borra; se anula.
- Cantidades y plata exactas, sin errores de redondeo binario.

## Opciones consideradas

1. **Solo saldo**: un número por (variante, sucursal) que se pisa.
2. **Solo movimientos**: el stock es `SUM(cantidad)` de los movimientos.
3. **Movimientos + saldo**, actualizados en la misma transacción.

## Decisión

Opción 3.

**Tablas** (todas con `negocio_id` y RLS, ver [ADR-0004](0004-multi-tenant-rls.md)):

- `movimientos_stock`: registro que solo crece. Columnas: `id`, `negocio_id`, `sucursal_id`, `variante_id`, `tipo` (`carga_inicial`, `compra`, `venta`, `anulacion_compra`, `anulacion_venta`, `ajuste`, `transferencia_salida`, `transferencia_entrada`), `cantidad` (con signo), `costo_unitario`, referencia al documento de origen, `creado_por`, `creado_en`.
- `stock`: saldo actual. PK `(negocio_id, sucursal_id, variante_id)`, `cantidad numeric(12,3) NOT NULL CHECK (cantidad >= 0)`, `costo_promedio numeric(14,4)` (ver [ADR-0008](0008-costo-promedio-ponderado.md)).

**Reglas**:

- El rol `app_api` tiene solo `INSERT, SELECT` sobre `movimientos_stock`: la base impide editar el historial.
- El saldo solo se modifica desde **una** función del dominio Go que inserta el movimiento y actualiza `stock` en la misma transacción.
- Para descontar, se usa un update condicional:
  ```sql
  UPDATE stock SET cantidad = cantidad - $cant
  WHERE negocio_id = $n AND sucursal_id = $s AND variante_id = $v AND cantidad >= $cant
  RETURNING costo_promedio;
  ```
  Si no afecta filas, la venta se cancela con "sin stock". El `CHECK (cantidad >= 0)` es la última barrera.
- Una transferencia son dos movimientos (salida en A, entrada en B) en la misma transacción.

**Tipos numéricos**:

| Dato | Postgres | Go |
|------|----------|----|
| Montos (precios, totales, gastos) | `numeric(14,2)` | `decimal.Decimal` |
| Costos unitarios y promedio | `numeric(14,4)` | `decimal.Decimal` |
| Cantidades | `numeric(12,3)` | `decimal.Decimal` |

Cada producto tiene una unidad de medida (`unidad`, `kg`, `litro`, `metro`); con `unidad`, la interfaz no muestra decimales. El redondeo de montos es a 2 decimales, con el medio redondeando hacia afuera (`decimal.Round`), aplicado al total de cada línea.

**Test de invariante** (CI): para todo `(negocio, sucursal, variante)`, `SUM(movimientos_stock.cantidad) = stock.cantidad`.

### Consecuencias

- 👍 Historial completo y auditable: el "kardex" de cada producto sale de una consulta.
- 👍 Lecturas rápidas sobre `stock`; los movimientos se consultan solo para auditoría.
- 👍 La concurrencia la resuelve la base, sin locks a mano.
- 👎 Dos tablas que deben coincidir: se mitiga con un único punto de escritura y el test de invariante.
- 👎 `numeric` es más lento que los enteros; irrelevante para este volumen.

## Más información

- PostgreSQL, [Tipos numéricos (`numeric`)](https://www.postgresql.org/docs/current/datatype-numeric.html)
- PostgreSQL, [Concurrency Control](https://www.postgresql.org/docs/current/mvcc.html)
- [shopspring/decimal](https://github.com/shopspring/decimal)
- Martin Fowler, [Event Sourcing](https://martinfowler.com/eaaDev/EventSourcing.html) (idea relacionada: el estado se deriva de eventos)
