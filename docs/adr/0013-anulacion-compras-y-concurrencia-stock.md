---
status: aceptada, modificada por ADR-0028 y ADR-0033
date: 2026-12-14
---

# Anulación de compras y escritura concurrente del stock

Modifica [ADR-0007](0007-stock-movimientos-saldo.md) y [ADR-0008](0008-costo-promedio-ponderado.md).

## Contexto y planteo del problema

La fórmula de ADR-0008 para anular una compra (`(cant × costo − cant_compra × costo_compra) / (cant − cant_compra)`) solo es correcta si **no hubo salidas** desde esa compra. La condición "si ya no hay stock suficiente, se rechaza" no alcanza:

| Paso | Stock | Costo promedio |
|------|-------|----------------|
| Compra 10 a $1.000 | 10 | 1.000 |
| Venta de 9 | 1 | 1.000 |
| Compra 10 a $100 | 11 | 181,82 |
| Anular la primera compra (hay 11 ≥ 10) | 1 | **−8.000** |

Además, si el stock queda en 0 la fórmula divide por cero. Y ADR-0007 no fija el orden de bloqueo ni cómo se calcula el promedio de entrada sin carreras.

## Factores de decisión

- Un costo promedio incorrecto falsea el margen de todas las ventas futuras.
- Sin tabla de lotes (se mantiene la decisión de ADR-0008).
- Sin deadlocks ni lecturas viejas bajo concurrencia.

## Opciones consideradas

1. **Rechazar la anulación si hubo salidas posteriores** de esa variante en esa sucursal.
2. **Recalcular el promedio reproduciendo el historial** desde la compra.
3. **Lotes (FIFO)**.

## Decisión

Opción 1. Las opciones 2 y 3 resuelven un caso raro con mucho código.

**Anular una compra**, por cada línea, dentro de la transacción:

1. Bloquear el saldo: `SELECT ... FROM stock WHERE ... FOR UPDATE`.
2. Si existe un movimiento con `cantidad < 0` de esa (variante, sucursal) con `orden` mayor que el de la compra, **se rechaza** (`409`, "ya se vendió o movió mercadería de esta compra: registrá un ajuste").
3. Si no, aplicar la fórmula de salida. Si el stock resultante es 0, `costo_promedio = 0` (la próxima entrada lo reemplaza, porque `cant_actual = 0`).

**Orden de los movimientos**: `movimientos_stock.orden bigint GENERATED ALWAYS AS IDENTITY`. Como todo movimiento se inserta **después** de bloquear la fila de `stock` (paso siguiente), el `orden` respeta el orden real por (variante, sucursal). No se usa `creado_en` para esto: `now()` es la hora de inicio de la transacción, no la del bloqueo.

**Única función de escritura** (`inventario.AplicarMovimiento`), siempre en este orden:

1. `UPDATE`/`INSERT` de `stock` (toma el bloqueo de la fila).
2. `INSERT` en `movimientos_stock`.

**Entradas** en una sola sentencia, sin leer y después escribir:

```sql
INSERT INTO stock (negocio_id, sucursal_id, variante_id, cantidad, costo_promedio)
VALUES ($n, $s, $v, $cant, $costo)
ON CONFLICT (negocio_id, sucursal_id, variante_id) DO UPDATE
SET costo_promedio = CASE WHEN stock.cantidad = 0 THEN EXCLUDED.costo_promedio
      ELSE round((stock.cantidad * stock.costo_promedio + EXCLUDED.cantidad * EXCLUDED.costo_promedio)
                 / (stock.cantidad + EXCLUDED.cantidad), 4) END,
    cantidad = stock.cantidad + EXCLUDED.cantidad
RETURNING costo_promedio;
```

**Salidas**: el `UPDATE ... WHERE cantidad >= $cant RETURNING costo_promedio` de ADR-0007, sin cambios.

**Orden de bloqueo**: un documento con varias líneas (venta, compra, transferencia) procesa las líneas **ordenadas por `(sucursal_id, variante_id)`**. Dos ventas con los mismos productos en distinto orden no se bloquean mutuamente.

**Restricciones nuevas** en `stock`: `CHECK (costo_promedio >= 0)`.

### Consecuencias

- 👍 El costo promedio nunca queda negativo ni se divide por cero.
- 👍 Sin deadlocks entre documentos de varias líneas.
- 👎 Anular una compra ya parcialmente vendida obliga a registrar un ajuste. Es la misma limitación que ADR-0008 ya aceptaba, ahora bien detectada.

**Tests obligatorios**: el caso de la tabla de arriba (debe rechazarse); anular una compra sin salidas posteriores pero con entradas posteriores (debe dar el promedio correcto); dos ventas concurrentes de la última unidad (una sola gana); dos ventas con las mismas variantes en orden inverso (ninguna falla por deadlock).
