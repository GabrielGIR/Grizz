-- Estas tres se usan solo desde aplicar (stock.go).

-- name: EntrarStock :exec
-- Suma y recalcula el costo promedio en una sola sentencia: así no hay un hueco
-- entre leer y escribir donde se meta otra (ADR-0013).
INSERT INTO stock AS s (negocio_id, sucursal_id, variante_id, cantidad, costo_promedio)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (negocio_id, sucursal_id, variante_id) DO UPDATE
SET costo_promedio = CASE WHEN s.cantidad = 0 THEN EXCLUDED.costo_promedio
      ELSE round((s.cantidad * s.costo_promedio + EXCLUDED.cantidad * EXCLUDED.costo_promedio)
                 / (s.cantidad + EXCLUDED.cantidad), 4) END,
    cantidad = s.cantidad + EXCLUDED.cantidad;

-- name: SacarStock :one
-- Si no alcanza no toca ninguna fila. El costo promedio no cambia (ADR-0008).
UPDATE stock SET cantidad = cantidad - sqlc.arg(sale)
WHERE negocio_id = $1 AND sucursal_id = $2 AND variante_id = $3 AND cantidad >= sqlc.arg(sale)
RETURNING costo_promedio;

-- name: AnotarMovimiento :exec
INSERT INTO movimientos_stock (id, negocio_id, sucursal_id, variante_id, tipo, cantidad, costo_unitario, documento_id, creado_por)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);
