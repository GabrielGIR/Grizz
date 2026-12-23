-- name: HashDeAjuste :one
SELECT hash_pedido FROM ajustes WHERE negocio_id = $1 AND id = $2;

-- name: CrearAjuste :execrows
INSERT INTO ajustes (id, negocio_id, sucursal_id, variante_id, cantidad, costo_unitario, motivo, detalle, hash_pedido, creado_por)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (id) DO NOTHING;

-- name: VerAjuste :one
SELECT a.id, a.sucursal_id, s.nombre AS sucursal, a.variante_id, p.nombre AS producto, v.valores,
  a.cantidad, a.motivo, a.detalle, a.creado_en, u.nombre AS usuario
FROM ajustes a
JOIN sucursales s ON s.negocio_id = a.negocio_id AND s.id = a.sucursal_id
JOIN variantes v ON v.negocio_id = a.negocio_id AND v.id = a.variante_id
JOIN productos p ON p.negocio_id = v.negocio_id AND p.id = v.producto_id
JOIN usuarios u ON u.id = a.creado_por
WHERE a.negocio_id = $1 AND a.id = $2;
