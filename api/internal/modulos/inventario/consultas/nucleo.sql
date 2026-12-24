-- Lo que el núcleo le pide a este módulo.

-- name: HayStock :one
SELECT EXISTS (SELECT FROM stock WHERE negocio_id = $1 AND sucursal_id = $2 AND cantidad > 0);

-- name: VariantesConStock :many
SELECT variante_id FROM stock WHERE negocio_id = $1 AND sucursal_id = $2 AND cantidad > 0;

-- name: CopiarPrecios :exec
INSERT INTO precios (negocio_id, sucursal_id, variante_id, precio)
SELECT p.negocio_id, sqlc.arg(hacia)::uuid, p.variante_id, p.precio
FROM precios p
WHERE p.negocio_id = sqlc.arg(negocio_id) AND p.sucursal_id = sqlc.arg(desde);

-- name: NombresDeProductos :many
SELECT id, nombre FROM productos WHERE negocio_id = $1 AND id = ANY(sqlc.arg(ids)::uuid[]);

-- name: NombresDeCategorias :many
SELECT id, nombre FROM categorias WHERE negocio_id = $1 AND id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ArticulosParaVender :many
SELECT v.id, p.id AS producto_id, p.categoria_id, p.nombre, v.valores, p.unidad, p.alicuota_iva,
  (p.archivado_en IS NOT NULL OR v.archivado_en IS NOT NULL)::bool AS archivado,
  pr.precio, coalesce(s.cantidad, 0)::numeric(12, 3) AS stock
FROM variantes v
JOIN productos p ON p.negocio_id = v.negocio_id AND p.id = v.producto_id
LEFT JOIN precios pr ON pr.negocio_id = v.negocio_id AND pr.variante_id = v.id AND pr.sucursal_id = sqlc.arg(sucursal_id)
LEFT JOIN stock s ON s.negocio_id = v.negocio_id AND s.variante_id = v.id AND s.sucursal_id = sqlc.arg(sucursal_id)
WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.id = ANY(sqlc.arg(variantes)::uuid[]);

-- name: BloquearProductosDeVariantes :exec
-- FOR SHARE: hasta que entre la mercadería, nadie puede archivar el producto ni
-- una de sus variantes, que bloquean esta misma fila. En orden, para que dos
-- documentos no se esperen entre sí.
SELECT FROM productos p
WHERE p.negocio_id = sqlc.arg(negocio_id)
  AND p.id IN (SELECT v.producto_id FROM variantes v WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.id = ANY(sqlc.arg(variantes)::uuid[]))
ORDER BY p.id
FOR SHARE;

-- name: BloquearProductosParaReingresar :exec
-- Como la anterior, pero deja desarchivarlos. Con FOR SHARE, dos devoluciones del
-- mismo producto a la vez se quedarían esperando entre sí.
SELECT FROM productos p
WHERE p.negocio_id = sqlc.arg(negocio_id)
  AND p.id IN (SELECT v.producto_id FROM variantes v WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.id = ANY(sqlc.arg(variantes)::uuid[]))
ORDER BY p.id
FOR NO KEY UPDATE;

-- name: Desarchivar :exec
-- La variante, su producto y su categoría, si alguno está archivado.
WITH variantes_en_uso AS (
  UPDATE variantes SET archivado_en = NULL
  WHERE negocio_id = sqlc.arg(negocio_id) AND id = ANY(sqlc.arg(variantes)::uuid[]) AND archivado_en IS NOT NULL
), productos_en_uso AS (
  UPDATE productos SET archivado_en = NULL
  WHERE negocio_id = sqlc.arg(negocio_id) AND archivado_en IS NOT NULL
    AND id IN (SELECT v.producto_id FROM variantes v WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.id = ANY(sqlc.arg(variantes)::uuid[]))
  RETURNING categoria_id
)
UPDATE categorias c SET archivado_en = NULL
WHERE c.negocio_id = sqlc.arg(negocio_id) AND c.id IN (SELECT pu.categoria_id FROM productos_en_uso pu);
