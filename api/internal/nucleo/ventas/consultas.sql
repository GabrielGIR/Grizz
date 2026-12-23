-- name: ListarPromociones :many
SELECT p.id, p.sucursal_id, p.nombre, p.tipo, p.porcentaje, p.lleva, p.paga, p.combina_variantes, p.gratis,
  p.medio_pago, p.desde, p.hasta, p.activa, (p.archivado_en IS NOT NULL)::bool AS archivada,
  ARRAY(SELECT x.producto_id FROM promocion_productos x WHERE x.negocio_id = p.negocio_id AND x.promocion_id = p.id)::uuid[] AS producto_ids,
  ARRAY(SELECT x.categoria_id FROM promocion_categorias x WHERE x.negocio_id = p.negocio_id AND x.promocion_id = p.id)::uuid[] AS categoria_ids
FROM promociones p
WHERE p.negocio_id = sqlc.arg(negocio_id)
  AND (sqlc.narg(sucursal_id)::uuid IS NULL OR p.sucursal_id IS NULL OR p.sucursal_id = sqlc.narg(sucursal_id))
  AND (sqlc.narg(id)::uuid IS NULL OR p.id = sqlc.narg(id))
  AND (NOT sqlc.arg(solo_vigentes)::bool OR (p.activa AND p.archivado_en IS NULL AND sqlc.arg(hoy)::date BETWEEN p.desde AND p.hasta))
ORDER BY p.creado_en DESC, p.id DESC;

-- name: CrearPromocion :exec
INSERT INTO promociones (id, negocio_id, sucursal_id, nombre, tipo, porcentaje, lleva, paga, combina_variantes, gratis, medio_pago, desde, hasta, creado_por)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14);

-- name: AplicarPromocionAProductos :exec
INSERT INTO promocion_productos (negocio_id, promocion_id, producto_id)
SELECT DISTINCT sqlc.arg(negocio_id)::uuid, sqlc.arg(promocion_id)::uuid, unnest(sqlc.arg(productos)::uuid[]);

-- name: AplicarPromocionACategorias :exec
INSERT INTO promocion_categorias (negocio_id, promocion_id, categoria_id)
SELECT DISTINCT sqlc.arg(negocio_id)::uuid, sqlc.arg(promocion_id)::uuid, unnest(sqlc.arg(categorias)::uuid[]);

-- name: CambiarPromocion :exec
UPDATE promociones SET activa = $3, hasta = $4, archivado_en = $5 WHERE negocio_id = $1 AND id = $2;

-- name: PromocionParaCambiar :one
SELECT sucursal_id, activa, desde, hasta, archivado_en FROM promociones WHERE negocio_id = $1 AND id = $2 FOR UPDATE;

-- name: HashDeVenta :one
SELECT hash_pedido FROM ventas WHERE negocio_id = $1 AND id = $2;

-- name: CrearVenta :execrows
INSERT INTO ventas (id, negocio_id, sucursal_id, numero, subtotal, descuento_medio_pago, total, promocion_medio_id, hash_pedido, creado_por)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (id) DO NOTHING;

-- name: CrearVentaLinea :batchexec
INSERT INTO venta_lineas (id, negocio_id, venta_id, orden, variante_id, producto_id, categoria_id, descripcion, cantidad,
  precio_lista, precio_cobrado, promocion_id, importe, descuento_medio_pago, total, alicuota_iva, costo_unitario)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17);

-- name: CrearVentaPago :batchexec
INSERT INTO venta_pagos (negocio_id, venta_id, medio, monto) VALUES ($1, $2, $3, $4);

-- name: VerVenta :one
SELECT v.id, v.sucursal_id, s.numero AS sucursal_numero, s.nombre AS sucursal, v.numero, u.nombre AS vendedor,
  v.subtotal, v.descuento_medio_pago, v.total, p.nombre AS promocion_medio, v.creado_en, v.anulado_en, v.motivo_anulacion
FROM ventas v
JOIN sucursales s ON s.negocio_id = v.negocio_id AND s.id = v.sucursal_id
JOIN usuarios u ON u.id = v.creado_por
LEFT JOIN promociones p ON p.negocio_id = v.negocio_id AND p.id = v.promocion_medio_id
WHERE v.negocio_id = $1 AND v.id = $2;

-- name: LineasDeVenta :many
SELECT l.id, l.variante_id, l.descripcion, l.cantidad, l.precio_lista, l.precio_cobrado, p.nombre AS promocion,
  l.importe, l.descuento_medio_pago, l.total, l.costo_unitario,
  coalesce(d.cantidad, 0)::numeric(12, 3) AS devuelto, coalesce(d.monto, 0)::numeric(14, 2) AS reintegrado
FROM venta_lineas l
LEFT JOIN promociones p ON p.negocio_id = l.negocio_id AND p.id = l.promocion_id
LEFT JOIN LATERAL (
  SELECT sum(x.cantidad) AS cantidad, sum(x.monto) AS monto FROM devolucion_lineas x
  WHERE x.negocio_id = l.negocio_id AND x.venta_linea_id = l.id
) d ON true
WHERE l.negocio_id = $1 AND l.venta_id = $2
ORDER BY l.orden;

-- name: PagosDeVenta :many
SELECT medio, monto FROM venta_pagos WHERE negocio_id = $1 AND venta_id = $2 ORDER BY monto DESC, medio;

-- name: DevolucionesDeVenta :many
SELECT d.id, s.numero AS sucursal_numero, d.numero, d.medio_reintegro, d.total, u.nombre AS usuario, d.creado_en
FROM devoluciones d
JOIN sucursales s ON s.negocio_id = d.negocio_id AND s.id = d.sucursal_id
JOIN usuarios u ON u.id = d.creado_por
WHERE d.negocio_id = $1 AND d.venta_id = $2
ORDER BY d.creado_en, d.id;

-- name: ListarVentas :many
SELECT v.id, v.sucursal_id, s.numero AS sucursal_numero, s.nombre AS sucursal, v.numero, u.nombre AS vendedor,
  v.total, v.creado_en, v.anulado_en,
  ARRAY(SELECT p.medio FROM venta_pagos p WHERE p.negocio_id = v.negocio_id AND p.venta_id = v.id ORDER BY p.monto DESC, p.medio)::text[] AS medios,
  coalesce((SELECT sum(d.total) FROM devoluciones d WHERE d.negocio_id = v.negocio_id AND d.venta_id = v.id), 0)::numeric(14, 2) AS devuelto
FROM ventas v
JOIN sucursales s ON s.negocio_id = v.negocio_id AND s.id = v.sucursal_id
JOIN usuarios u ON u.id = v.creado_por
WHERE v.negocio_id = sqlc.arg(negocio_id)
  AND (sqlc.narg(sucursal_id)::uuid IS NULL OR v.sucursal_id = sqlc.narg(sucursal_id))
  AND (sqlc.narg(sucursal_numero)::int IS NULL OR s.numero = sqlc.narg(sucursal_numero))
  AND (sqlc.narg(numero)::bigint IS NULL OR v.numero = sqlc.narg(numero))
  AND (sqlc.narg(desde)::timestamptz IS NULL OR v.creado_en >= sqlc.narg(desde))
  AND (sqlc.narg(hasta)::timestamptz IS NULL OR v.creado_en < sqlc.narg(hasta))
  AND (sqlc.narg(cursor_fecha)::timestamptz IS NULL OR (v.creado_en, v.id) < (sqlc.narg(cursor_fecha), sqlc.narg(cursor_id)::uuid))
ORDER BY v.creado_en DESC, v.id DESC
LIMIT sqlc.arg(limite);

-- name: BloquearVenta :one
-- Anular y devolver la misma venta a la vez: el segundo espera al primero.
SELECT sucursal_id, creado_en, anulado_en FROM ventas WHERE negocio_id = $1 AND id = $2 FOR UPDATE;

-- name: TieneDevoluciones :one
-- Va aparte de BloquearVenta: una subconsulta ahí adentro miraría los datos de
-- antes de esperar, y no vería la devolución que acaba de terminar.
SELECT EXISTS (SELECT FROM devoluciones WHERE negocio_id = $1 AND venta_id = $2);

-- name: AnularVenta :exec
UPDATE ventas SET anulado_por = $3, anulado_en = now(), motivo_anulacion = $4 WHERE negocio_id = $1 AND id = $2;

-- name: HashDeDevolucion :one
SELECT hash_pedido FROM devoluciones WHERE negocio_id = $1 AND id = $2;

-- name: CrearDevolucion :execrows
INSERT INTO devoluciones (id, negocio_id, sucursal_id, venta_id, numero, medio_reintegro, total, hash_pedido, creado_por)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (id) DO NOTHING;

-- name: CrearDevolucionLinea :batchexec
INSERT INTO devolucion_lineas (id, negocio_id, devolucion_id, venta_linea_id, cantidad, monto)
VALUES ($1, $2, $3, $4, $5, $6);
