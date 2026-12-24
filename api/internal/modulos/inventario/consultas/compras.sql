-- name: HashDeCompra :one
SELECT hash_pedido FROM compras WHERE negocio_id = $1 AND id = $2;

-- name: ProveedorDeCompra :one
SELECT (archivado_en IS NOT NULL)::bool AS archivado FROM proveedores WHERE negocio_id = $1 AND id = $2;

-- name: CrearCompra :execrows
INSERT INTO compras (id, negocio_id, sucursal_id, numero, proveedor_id, total, hash_pedido, creado_por)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (id) DO NOTHING;

-- name: CrearLineaDeCompra :exec
INSERT INTO compra_lineas (id, negocio_id, compra_id, variante_id, cantidad, costo_unitario)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: VerCompra :one
SELECT c.id, c.numero, c.total, c.creado_por, c.creado_en, c.anulado_en, c.motivo_anulacion,
  c.sucursal_id, s.nombre AS sucursal, s.numero AS sucursal_numero,
  c.proveedor_id, p.nombre AS proveedor, u.nombre AS usuario
FROM compras c
JOIN sucursales s ON s.negocio_id = c.negocio_id AND s.id = c.sucursal_id
JOIN usuarios u ON u.id = c.creado_por
LEFT JOIN proveedores p ON p.negocio_id = c.negocio_id AND p.id = c.proveedor_id
WHERE c.negocio_id = $1 AND c.id = $2;

-- name: LineasDeCompra :many
-- Por id quedan en el orden en que se cargaron: es un UUID v7.
SELECT l.variante_id, p.nombre, v.valores, l.cantidad, l.costo_unitario
FROM compra_lineas l
JOIN variantes v ON v.negocio_id = l.negocio_id AND v.id = l.variante_id
JOIN productos p ON p.negocio_id = v.negocio_id AND p.id = v.producto_id
WHERE l.negocio_id = $1 AND l.compra_id = $2
ORDER BY l.id;

-- name: BloquearCompra :one
-- FOR UPDATE: si la anulan dos a la vez, la segunda espera y la encuentra anulada.
SELECT sucursal_id, (anulado_en IS NOT NULL)::bool AS anulada FROM compras WHERE negocio_id = $1 AND id = $2 FOR UPDATE;

-- name: UsadoDespuesDeLaCompra :one
-- Si después de que entró la compra salió algo de esta variante, o entró al
-- promedio que dejó la compra: es lo que hace un ajuste (RN-09). Va por orden y no
-- por fecha: es el orden real de los cambios (ADR-0013).
SELECT EXISTS (
  SELECT FROM movimientos_stock m
  WHERE m.negocio_id = sqlc.arg(negocio_id) AND m.sucursal_id = sqlc.arg(sucursal_id) AND m.variante_id = sqlc.arg(variante_id)
    -- La anulación de otra compra no cuenta: se lleva justo lo que esa compra trajo.
    AND (m.cantidad < 0 AND m.tipo <> 'anulacion_compra' OR m.tipo = 'ajuste')
    AND m.orden > (
      SELECT c.orden FROM movimientos_stock c
      WHERE c.negocio_id = m.negocio_id AND c.sucursal_id = m.sucursal_id AND c.variante_id = m.variante_id
        AND c.tipo = 'compra' AND c.documento_id = sqlc.arg(compra_id)
    )
);

-- name: SacarCompraDelStock :exec
-- La cuenta de EntrarStock, al revés. greatest: el promedio guardado está
-- redondeado, y al restar puede dar un centésimo de centavo menos que cero.
UPDATE stock SET
  cantidad = cantidad - sqlc.arg(sale),
  costo_promedio = CASE WHEN cantidad = sqlc.arg(sale) THEN 0
    ELSE greatest(0, round((cantidad * costo_promedio - sqlc.arg(sale) * sqlc.arg(costo)::numeric)
                           / (cantidad - sqlc.arg(sale)), 4)) END
WHERE negocio_id = sqlc.arg(negocio_id) AND sucursal_id = sqlc.arg(sucursal_id) AND variante_id = sqlc.arg(variante_id);

-- name: AnularCompra :exec
UPDATE compras SET anulado_por = sqlc.arg(anulado_por), anulado_en = now(), motivo_anulacion = sqlc.arg(motivo)
WHERE negocio_id = $1 AND id = $2 AND anulado_en IS NULL;
