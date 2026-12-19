---
status: aceptada, modificada por ADR-0013
date: 2026-12-14
---

# Costo de lo vendido por promedio ponderado

## Contexto y planteo del problema

El dashboard muestra ganancia = ventas − costo de lo vendido − gastos. Si la misma variante se compró a $5.000 y después a $7.000, ¿cuánto costó la unidad vendida? Con la inflación argentina, el método elegido cambia mucho el margen informado.

## Factores de decisión

- Simple de entender para un emprendedor.
- Simple de implementar sin rastrear lotes.
- Aceptado contablemente (NIC 2 / IAS 2 admite promedio ponderado y FIFO).
- El costo de una venta pasada no puede cambiar después.

## Opciones consideradas

1. **Último costo de compra.**
2. **Costo promedio ponderado (CPP) móvil.**
3. **FIFO** (primero entrado, primero salido), con lotes.

## Decisión

Opción 2, **calculada por (variante, sucursal)** y guardada en `stock.costo_promedio` ([ADR-0007](0007-stock-movimientos-saldo.md)).

**Al entrar mercadería** (compra, carga inicial, transferencia entrante, ajuste positivo):

```
costo_nuevo = (cant_actual × costo_actual + cant_entrada × costo_entrada) / (cant_actual + cant_entrada)
```

Si `cant_actual = 0`, `costo_nuevo = costo_entrada`. El resultado se guarda con 4 decimales.

**Al salir mercadería** (venta, ajuste negativo, transferencia saliente): el costo promedio **no cambia**. La salida se valúa al promedio vigente, que queda **fijado** en `venta_lineas.costo_unitario`. El `UPDATE ... RETURNING costo_promedio` del descuento de stock garantiza que se lee el valor correcto dentro de la transacción.

**Anulaciones**:

- **Venta anulada**: la mercadería reingresa al `costo_unitario` fijado en la línea, y el promedio se recalcula con la fórmula de entrada.
- **Compra anulada**: sale la cantidad comprada a su costo de compra, y el promedio se recalcula restando: `(cant × costo − cant_compra × costo_compra) / (cant − cant_compra)`. Si ya no hay stock suficiente (se vendió), **la anulación se rechaza** y se debe registrar un ajuste.
- **Transferencia**: sale de A al promedio de A y entra en B con ese costo, recalculando el promedio de B.

**Carga inicial por CSV**: el costo unitario es **obligatorio**; sin costo, los márgenes serían falsos.

### Consecuencias

- 👍 Sin tabla de lotes; un número por (variante, sucursal).
- 👍 Las ventas pasadas son inmutables: el dashboard histórico no cambia.
- 👎 Con inflación, el promedio queda "atrasado" respecto del costo de reposición, y el margen informado parece mejor de lo real. Mostrar el costo de reposición es una función candidata del plan Pro.
- 👎 Anular una compra después de vender parte de ella no es posible; se resuelve con ajustes.
- 👎 Pasar a FIFO más adelante requeriría una tabla de lotes y recalcular el historial.

## Más información

- IFRS, [IAS 2 Inventories](https://www.ifrs.org/issued-standards/list-of-standards/ias-2-inventories/) (NIC 2: fórmulas de costo admitidas)
