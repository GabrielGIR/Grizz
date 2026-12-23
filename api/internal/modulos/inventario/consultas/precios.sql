-- Precios de lista: cambiarlos y simular cómo quedarían.

-- name: PreciosParaCambiar :many
-- Bloquea los que ya existen, siempre en el mismo orden: dos cambios a la vez de
-- los mismos precios se esperan en lugar de trabarse.
SELECT pr.sucursal_id, pr.variante_id, pr.precio
FROM precios pr
JOIN (
  SELECT unnest(sqlc.arg(sucursales)::uuid[]) AS sucursal_id, unnest(sqlc.arg(variantes)::uuid[]) AS variante_id
) n ON n.sucursal_id = pr.sucursal_id AND n.variante_id = pr.variante_id
WHERE pr.negocio_id = sqlc.arg(negocio_id)
ORDER BY pr.sucursal_id, pr.variante_id
FOR UPDATE OF pr;

-- name: GuardarPrecios :execrows
-- Devuelve cuántos cambiaron: el que ya tenía ese precio no se toca.
INSERT INTO precios AS pr (negocio_id, sucursal_id, variante_id, precio)
SELECT sqlc.arg(negocio_id), n.sucursal_id, n.variante_id, n.precio
FROM (
  SELECT unnest(sqlc.arg(sucursales)::uuid[]) AS sucursal_id, unnest(sqlc.arg(variantes)::uuid[]) AS variante_id,
    unnest(sqlc.arg(precios)::numeric[]) AS precio
) n
ORDER BY n.sucursal_id, n.variante_id
ON CONFLICT (negocio_id, sucursal_id, variante_id) DO UPDATE SET precio = EXCLUDED.precio
WHERE pr.precio <> EXCLUDED.precio;

-- name: DescripcionesParaPrecios :many
SELECT v.id, p.nombre, v.valores
FROM variantes v
JOIN productos p ON p.negocio_id = v.negocio_id AND p.id = v.producto_id
WHERE v.negocio_id = $1 AND v.id = ANY(sqlc.arg(variantes)::uuid[])
ORDER BY lower(p.nombre), v.id;

-- name: PreciosParaSimular :many
-- por_costo: las que tienen costo, para sugerirles un precio. Si no, las que
-- tienen precio, para aumentarlo. El LIMIT 1 es por lo mismo que en
-- BuscarParaVender.
SELECT su.id AS sucursal_id, v.id AS variante_id, v.producto_id, p.nombre, v.valores, p.alicuota_iva,
  (pr.precio IS NOT NULL)::bool AS tiene_precio, coalesce(pr.precio, 0)::numeric(14, 2) AS precio,
  coalesce(s.costo_promedio, 0)::numeric(14, 4) AS costo_promedio
FROM variantes v
JOIN productos p ON p.negocio_id = v.negocio_id AND p.id = v.producto_id
JOIN sucursales su ON su.negocio_id = v.negocio_id AND su.archivado_en IS NULL
LEFT JOIN LATERAL (
  SELECT x.precio FROM precios x
  WHERE x.negocio_id = v.negocio_id AND x.sucursal_id = su.id AND x.variante_id = v.id LIMIT 1
) pr ON true
LEFT JOIN LATERAL (
  SELECT x.costo_promedio FROM stock x
  WHERE x.negocio_id = v.negocio_id AND x.sucursal_id = su.id AND x.variante_id = v.id LIMIT 1
) s ON true
WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.archivado_en IS NULL AND p.archivado_en IS NULL
  AND (sqlc.narg(sucursal_id)::uuid IS NULL OR su.id = sqlc.narg(sucursal_id))
  AND (sqlc.narg(categoria_id)::uuid IS NULL OR p.categoria_id = sqlc.narg(categoria_id))
  AND (sqlc.arg(todos_los_productos)::bool OR p.id = ANY(sqlc.arg(productos)::uuid[]))
  AND CASE WHEN sqlc.arg(por_costo)::bool THEN s.costo_promedio > 0 ELSE pr.precio IS NOT NULL END
ORDER BY lower(p.nombre), v.id, su.numero
LIMIT sqlc.arg(limite);
