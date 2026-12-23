-- name: ExisteSucursalYVariante :one
-- Para responder 404 y no una lista vacía. Sin variante, mira solo la sucursal.
SELECT (EXISTS (SELECT FROM sucursales s WHERE s.negocio_id = sqlc.arg(negocio_id) AND s.id = sqlc.arg(sucursal_id))
  AND (sqlc.narg(variante_id)::uuid IS NULL
    OR EXISTS (SELECT FROM variantes v WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.id = sqlc.narg(variante_id))))::bool AS existe;

-- name: ListarStock :many
-- Desde variantes y no desde stock: las que nunca tuvieron también se muestran.
SELECT v.id AS variante_id, p.id AS producto_id, p.nombre, v.valores, c.nombre AS categoria, p.unidad, v.sku, v.codigo_barras,
  coalesce(s.cantidad, 0)::numeric(12, 3) AS cantidad, coalesce(s.costo_promedio, 0)::numeric(14, 4) AS costo_promedio,
  s.minimo, pr.precio
FROM variantes v
JOIN productos p ON p.negocio_id = v.negocio_id AND p.id = v.producto_id
JOIN categorias c ON c.negocio_id = p.negocio_id AND c.id = p.categoria_id
LEFT JOIN stock s ON s.negocio_id = v.negocio_id AND s.variante_id = v.id AND s.sucursal_id = sqlc.arg(sucursal_id)
LEFT JOIN precios pr ON pr.negocio_id = v.negocio_id AND pr.variante_id = v.id AND pr.sucursal_id = sqlc.arg(sucursal_id)
WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.archivado_en IS NULL AND p.archivado_en IS NULL
  AND (sqlc.narg(categoria_id)::uuid IS NULL OR p.categoria_id = sqlc.narg(categoria_id))
  AND (NOT sqlc.arg(bajo_minimo)::bool OR coalesce(s.cantidad, 0) < s.minimo)
  -- Tienen que estar todas las palabras, en cualquier orden. Sin ninguna, es cierto.
  AND unaccent(lower(concat_ws(' ', p.nombre, array_to_string(v.valores, ' '), v.sku, v.codigo_barras)))
    LIKE ALL (ARRAY(SELECT unaccent(lower(palabra)) FROM unnest(sqlc.arg(palabras)::text[]) AS palabra))
  -- El cursor lleva solo el ID de la última y acá se busca por dónde iba: con el
  -- nombre y los valores adentro, no entraría en lo que permite el contrato.
  AND (sqlc.narg(despues)::uuid IS NULL OR (lower(p.nombre), v.valores, v.id) > (
    SELECT lower(up.nombre), uv.valores, uv.id
    FROM variantes uv JOIN productos up ON up.negocio_id = uv.negocio_id AND up.id = uv.producto_id
    WHERE uv.negocio_id = sqlc.arg(negocio_id) AND uv.id = sqlc.narg(despues)))
ORDER BY lower(p.nombre), v.valores, v.id
LIMIT sqlc.arg(limite);

-- name: ListarMovimientos :many
-- El saldo es la suma de todo lo anterior. Alcanza con mirar desde el cursor
-- hacia atrás: lo más nuevo no lo cambia.
SELECT m.id, m.orden::bigint AS orden, m.tipo, m.cantidad, m.costo_unitario, m.documento_id, m.creado_en, u.nombre AS usuario,
  (sum(m.cantidad) OVER (ORDER BY m.orden))::numeric(12, 3) AS saldo
FROM movimientos_stock m
JOIN usuarios u ON u.id = m.creado_por
WHERE m.negocio_id = sqlc.arg(negocio_id) AND m.sucursal_id = sqlc.arg(sucursal_id) AND m.variante_id = sqlc.arg(variante_id)
  AND (sqlc.narg(antes_de)::bigint IS NULL OR m.orden < sqlc.narg(antes_de))
ORDER BY m.orden DESC
LIMIT sqlc.arg(limite);

-- name: ListarCompras :many
SELECT c.id, c.numero, c.total, c.creado_por, c.creado_en, c.anulado_en,
  c.sucursal_id, s.nombre AS sucursal, s.numero AS sucursal_numero,
  c.proveedor_id, p.nombre AS proveedor, u.nombre AS usuario
FROM compras c
JOIN sucursales s ON s.negocio_id = c.negocio_id AND s.id = c.sucursal_id
JOIN usuarios u ON u.id = c.creado_por
LEFT JOIN proveedores p ON p.negocio_id = c.negocio_id AND p.id = c.proveedor_id
WHERE c.negocio_id = sqlc.arg(negocio_id)
  AND (sqlc.narg(sucursal_id)::uuid IS NULL OR c.sucursal_id = sqlc.narg(sucursal_id))
  AND (sqlc.narg(antes_de)::timestamptz IS NULL OR (c.creado_en, c.id) < (sqlc.narg(antes_de), sqlc.narg(antes_id)::uuid))
ORDER BY c.creado_en DESC, c.id DESC
LIMIT sqlc.arg(limite);

-- name: ListarAjustes :many
SELECT a.id, a.sucursal_id, s.nombre AS sucursal, a.variante_id, p.nombre AS producto, v.valores,
  a.cantidad, a.motivo, a.detalle, a.creado_en, u.nombre AS usuario
FROM ajustes a
JOIN sucursales s ON s.negocio_id = a.negocio_id AND s.id = a.sucursal_id
JOIN variantes v ON v.negocio_id = a.negocio_id AND v.id = a.variante_id
JOIN productos p ON p.negocio_id = v.negocio_id AND p.id = v.producto_id
JOIN usuarios u ON u.id = a.creado_por
WHERE a.negocio_id = sqlc.arg(negocio_id)
  AND (sqlc.narg(sucursal_id)::uuid IS NULL OR a.sucursal_id = sqlc.narg(sucursal_id))
  AND (sqlc.narg(antes_de)::timestamptz IS NULL OR (a.creado_en, a.id) < (sqlc.narg(antes_de), sqlc.narg(antes_id)::uuid))
ORDER BY a.creado_en DESC, a.id DESC
LIMIT sqlc.arg(limite);

-- name: ListarTransferencias :many
-- Las de una sucursal son las que salen de ahí y las que entran.
SELECT t.id, t.origen_id, o.nombre AS origen, t.destino_id, d.nombre AS destino, t.creado_en, u.nombre AS usuario
FROM transferencias t
JOIN sucursales o ON o.negocio_id = t.negocio_id AND o.id = t.origen_id
JOIN sucursales d ON d.negocio_id = t.negocio_id AND d.id = t.destino_id
JOIN usuarios u ON u.id = t.creado_por
WHERE t.negocio_id = sqlc.arg(negocio_id)
  AND (sqlc.narg(sucursal_id)::uuid IS NULL OR sqlc.narg(sucursal_id) IN (t.origen_id, t.destino_id))
  AND (sqlc.narg(antes_de)::timestamptz IS NULL OR (t.creado_en, t.id) < (sqlc.narg(antes_de), sqlc.narg(antes_id)::uuid))
ORDER BY t.creado_en DESC, t.id DESC
LIMIT sqlc.arg(limite);
