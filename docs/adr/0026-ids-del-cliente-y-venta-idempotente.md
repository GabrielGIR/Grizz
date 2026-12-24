---
status: aceptada, modificada por ADR-0033
date: 2026-12-22
---

# IDs generados por el cliente y orden de la venta idempotente

Modifica [ADR-0009](0009-uuid-v7.md) y [ADR-0015](0015-convenciones-api.md). Surge de los hallazgos I-1 e I-2 de la [revisión del backend](../revisiones/2026-12-21-revision-backend.md).

## Contexto y planteo del problema

ADR-0015 hace que el cliente (el navegador) genere el UUID v7 de cada documento antes de mandarlo, para que un reintento no lo duplique. Quedaron dos huecos:

1. **Reloj del dispositivo**: un UUID v7 lleva la hora del reloj de quien lo genera. Un celular con la hora corrida, o un cliente que manda un UUID v4, desordena los listados y la paginación por `id`, y deja de insertar al final del índice (la ventaja que ADR-0009 daba por hecha).
2. **Orden de la venta**: el diseño insertaba la venta (paso 1) antes de obtener el número (paso 2), pero `numero` y `total` son `NOT NULL`. Si el `INSERT` va al final, un reintento descuenta stock antes de enterarse de que la venta ya existía.

Además, si llega el mismo `id` con otro contenido, se devolvía la venta existente sin avisar.

## Decisión

**Validación del ID** (en el borde, antes de abrir la transacción):

- Debe ser un UUID **versión 7**.
- Su marca de tiempo debe estar a **±10 minutos** de la hora del servidor.
- Si no cumple: `422` con el motivo («la hora de tu dispositivo está corrida»).

**Orden**: los listados se ordenan y paginan por `(creado_en, id)`, no solo por `id`. `creado_en` es la hora del servidor. El cursor de ADR-0015 pasa a codificar los dos valores.

**Venta idempotente**, dentro de una transacción:

1. Calcular precios y total. Son solo lecturas.
2. Incrementar el contador de la sucursal (`UPDATE contadores ... RETURNING ultimo`).
3. `INSERT` de la cabecera `ON CONFLICT (id) DO NOTHING`.
   - Si insertó, seguir.
   - Si no insertó, `ROLLBACK` (también deshace el contador) y devolver la venta existente, o `409` si es de otro negocio.
   - Un reintento que llega mientras el primero sigue en curso queda esperando en el índice de la clave primaria hasta que el primero confirma. Nunca se descuenta stock dos veces.
4. Descontar stock, insertar líneas y pagos ([ADR-0013](0013-anulacion-compras-y-concurrencia-stock.md)).

**Mismo ID, otro contenido**: cada documento guarda `hash_pedido` (SHA-256 del cuerpo normalizado). Si un reintento trae el mismo `id` con otro hash, se responde `422` («ya existe un documento con este ID y otro contenido»), no el documento existente.

Rige para todo lo que crea un documento: ventas, compras, gastos, ajustes, transferencias, devoluciones e importaciones.

### Consecuencias

- 👍 Un reloj corrido no desordena los listados.
- 👍 Un reintento nunca descuenta stock dos veces ni consume un número.
- 👎 Un dispositivo con la hora muy corrida no puede registrar nada hasta corregirla. El mensaje lo dice.
- 👎 Una columna más (`hash_pedido`) en cada documento.

**Tests obligatorios**: un UUID v4 y un v7 de hace una hora dan `422`; dos `POST /v1/ventas` concurrentes con el mismo ID crean una venta, descuentan stock una vez y consumen un número; el mismo ID con otro cuerpo da `422`.
