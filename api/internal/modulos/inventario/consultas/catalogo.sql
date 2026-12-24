-- Categorías, proveedores, productos y variantes.

-- name: ListarCategorias :many
SELECT id, nombre, (archivado_en IS NOT NULL)::bool AS archivada
FROM categorias
WHERE negocio_id = $1 AND (archivado_en IS NULL OR sqlc.arg(con_archivadas)::bool)
ORDER BY lower(nombre), id;

-- name: CrearCategoria :exec
INSERT INTO categorias (id, negocio_id, nombre, creado_por) VALUES ($1, $2, $3, $4);

-- name: CambiarCategoria :one
-- Lo que llega vacío queda como estaba.
UPDATE categorias
SET nombre = coalesce(sqlc.narg(nombre), nombre),
    archivado_en = CASE sqlc.narg(archivada)::bool
      WHEN true THEN coalesce(archivado_en, now()) WHEN false THEN NULL ELSE archivado_en END
WHERE negocio_id = sqlc.arg(negocio_id) AND id = sqlc.arg(id)
RETURNING id, nombre, (archivado_en IS NOT NULL)::bool AS archivada;

-- name: HayProductosEnCategoria :one
SELECT EXISTS (SELECT FROM productos WHERE negocio_id = $1 AND categoria_id = $2 AND archivado_en IS NULL);

-- name: CategoriaParaUsar :one
-- FOR SHARE: mientras se guarda el producto, nadie puede archivar la categoría.
SELECT (archivado_en IS NOT NULL)::bool AS archivada FROM categorias WHERE negocio_id = $1 AND id = $2 FOR SHARE;

-- name: ListarProveedores :many
SELECT id, nombre, (archivado_en IS NOT NULL)::bool AS archivado
FROM proveedores
WHERE negocio_id = $1 AND (archivado_en IS NULL OR sqlc.arg(con_archivados)::bool)
ORDER BY lower(nombre), id;

-- name: CrearProveedor :exec
INSERT INTO proveedores (id, negocio_id, nombre, creado_por) VALUES ($1, $2, $3, $4);

-- name: CambiarProveedor :one
UPDATE proveedores
SET nombre = coalesce(sqlc.narg(nombre), nombre),
    archivado_en = CASE sqlc.narg(archivado)::bool
      WHEN true THEN coalesce(archivado_en, now()) WHEN false THEN NULL ELSE archivado_en END
WHERE negocio_id = sqlc.arg(negocio_id) AND id = sqlc.arg(id)
RETURNING id, nombre, (archivado_en IS NOT NULL)::bool AS archivado;

-- name: SucursalDelNegocio :one
SELECT EXISTS (SELECT FROM sucursales WHERE negocio_id = $1 AND id = $2);

-- name: SucursalesActivas :many
SELECT id FROM sucursales WHERE negocio_id = $1 AND archivado_en IS NULL ORDER BY numero;

-- name: ListarProductos :many
-- Primero se elige la página y después se suman sus variantes: así no se suman
-- las de todo el catálogo para mostrar 50 productos.
WITH elegidos AS (
  SELECT p.id, p.negocio_id, p.nombre, p.unidad, p.categoria_id, p.archivado_en
  FROM productos p
  WHERE p.negocio_id = sqlc.arg(negocio_id)
    AND (p.archivado_en IS NOT NULL) = sqlc.arg(archivados)::bool
    AND (sqlc.narg(categoria_id)::uuid IS NULL OR p.categoria_id = sqlc.narg(categoria_id))
    AND (cardinality(sqlc.arg(patrones)::text[]) = 0
      OR unaccent(lower(concat_ws(' ', p.nombre, (
           SELECT string_agg(concat_ws(' ', v.sku, v.codigo_barras), ' ') FROM variantes v
           WHERE v.negocio_id = p.negocio_id AND v.producto_id = p.id
         )))) LIKE ALL (ARRAY(SELECT unaccent(lower(x)) FROM unnest(sqlc.arg(patrones)::text[]) AS x)))
    AND (sqlc.narg(despues_nombre)::text IS NULL
      OR (lower(p.nombre), p.id) > (sqlc.narg(despues_nombre)::text, sqlc.narg(despues_id)::uuid))
  ORDER BY lower(p.nombre), p.id
  LIMIT sqlc.arg(limite)
)
SELECT p.id, p.nombre, lower(p.nombre)::text AS nombre_minusculas, p.unidad, p.categoria_id, c.nombre AS categoria,
  (p.archivado_en IS NOT NULL)::bool AS archivado,
  t.variantes, t.stock, t.con_precio, t.precio_desde, t.precio_hasta
FROM elegidos p
JOIN categorias c ON c.negocio_id = p.negocio_id AND c.id = p.categoria_id
CROSS JOIN LATERAL (
  SELECT count(*) FILTER (WHERE v.archivado_en IS NULL)::int AS variantes, coalesce(sum(s.cantidad), 0)::numeric AS stock,
    count(pr.precio)::int AS con_precio,
    coalesce(min(pr.precio), 0)::numeric AS precio_desde, coalesce(max(pr.precio), 0)::numeric AS precio_hasta
  FROM variantes v
  LEFT JOIN precios pr ON pr.negocio_id = v.negocio_id AND pr.variante_id = v.id AND pr.sucursal_id = sqlc.arg(sucursal_id)
    AND v.archivado_en IS NULL
  LEFT JOIN stock s ON s.negocio_id = v.negocio_id AND s.variante_id = v.id AND s.sucursal_id = sqlc.arg(sucursal_id)
  WHERE v.negocio_id = p.negocio_id AND v.producto_id = p.id
) t
ORDER BY lower(p.nombre), p.id;

-- name: VerProducto :one
SELECT p.id, p.nombre, p.categoria_id, c.nombre AS categoria, p.unidad, p.descripcion, p.alicuota_iva, p.atributos,
  (p.archivado_en IS NOT NULL)::bool AS archivado
FROM productos p
JOIN categorias c ON c.negocio_id = p.negocio_id AND c.id = p.categoria_id
WHERE p.negocio_id = $1 AND p.id = $2;

-- name: VariantesDeProducto :many
-- En el orden en el que se crearon.
SELECT id, valores, sku, codigo_barras, (archivado_en IS NOT NULL)::bool AS archivada
FROM variantes
WHERE negocio_id = $1 AND producto_id = $2
ORDER BY id;

-- name: VariantesEnSucursales :many
-- Sin sucursal, en todas las que no están archivadas.
SELECT v.id AS variante_id, su.id AS sucursal_id, pr.precio, s.minimo,
  coalesce(s.cantidad, 0)::numeric(12, 3) AS stock, coalesce(s.costo_promedio, 0)::numeric(14, 4) AS costo_promedio
FROM variantes v
JOIN sucursales su ON su.negocio_id = v.negocio_id AND su.archivado_en IS NULL
LEFT JOIN precios pr ON pr.negocio_id = v.negocio_id AND pr.sucursal_id = su.id AND pr.variante_id = v.id
LEFT JOIN stock s ON s.negocio_id = v.negocio_id AND s.sucursal_id = su.id AND s.variante_id = v.id
WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.producto_id = sqlc.arg(producto_id)
  AND (sqlc.narg(sucursal_id)::uuid IS NULL OR su.id = sqlc.narg(sucursal_id))
ORDER BY v.id, su.numero;

-- name: CrearProductos :exec
-- Los atributos van en tres listas porque unnest no acepta listas de listas de
-- distinto largo. Los que no se usan llegan vacíos.
INSERT INTO productos (id, negocio_id, categoria_id, nombre, unidad, descripcion, alicuota_iva, atributos, creado_por)
SELECT n.id, sqlc.arg(negocio_id), n.categoria_id, n.nombre, n.unidad, n.descripcion, n.alicuota_iva,
  array_remove(ARRAY[n.atributo1, n.atributo2, n.atributo3], ''), sqlc.arg(creado_por)
FROM (
  SELECT unnest(sqlc.arg(ids)::uuid[]) AS id, unnest(sqlc.arg(categorias)::uuid[]) AS categoria_id,
    unnest(sqlc.arg(nombres)::text[]) AS nombre, unnest(sqlc.arg(unidades)::text[]) AS unidad,
    unnest(sqlc.arg(descripciones)::text[]) AS descripcion, unnest(sqlc.arg(alicuotas)::numeric[]) AS alicuota_iva,
    unnest(sqlc.arg(atributos1)::text[]) AS atributo1, unnest(sqlc.arg(atributos2)::text[]) AS atributo2,
    unnest(sqlc.arg(atributos3)::text[]) AS atributo3
) n;

-- name: CrearVariantes :exec
INSERT INTO variantes (id, negocio_id, producto_id, valores, sku, codigo_barras, creado_por)
SELECT n.id, sqlc.arg(negocio_id), n.producto_id, array_remove(ARRAY[n.valor1, n.valor2, n.valor3], ''),
  nullif(n.sku, ''), nullif(n.codigo_barras, ''), sqlc.arg(creado_por)
FROM (
  SELECT unnest(sqlc.arg(ids)::uuid[]) AS id, unnest(sqlc.arg(productos)::uuid[]) AS producto_id,
    unnest(sqlc.arg(valores1)::text[]) AS valor1, unnest(sqlc.arg(valores2)::text[]) AS valor2,
    unnest(sqlc.arg(valores3)::text[]) AS valor3,
    unnest(sqlc.arg(skus)::text[]) AS sku, unnest(sqlc.arg(codigos)::text[]) AS codigo_barras
) n;

-- name: CodigosEnUso :many
-- Cuáles de estos ya los tiene una variante del negocio, aunque esté archivada.
SELECT 'sku'::text AS columna, v.sku::text AS codigo FROM variantes v
WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.sku = ANY(sqlc.arg(skus)::text[])
UNION ALL
SELECT 'codigo_barras'::text, v.codigo_barras::text FROM variantes v
WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.codigo_barras = ANY(sqlc.arg(codigos)::text[]);

-- name: ProductoParaCambiar :one
-- La fila del producto es el candado de todas sus variantes: quien agrega, cambia
-- o archiva una pasa primero por acá. NO KEY: no frena las ventas en curso, que
-- solo necesitan que el producto siga existiendo.
SELECT nombre, categoria_id, descripcion, alicuota_iva, atributos, (archivado_en IS NOT NULL)::bool AS archivado
FROM productos WHERE negocio_id = $1 AND id = $2
FOR NO KEY UPDATE;

-- name: CambiarProducto :exec
UPDATE productos
SET nombre = $3, categoria_id = $4, descripcion = $5, alicuota_iva = $6, atributos = $7,
    archivado_en = CASE WHEN sqlc.arg(archivado)::bool THEN coalesce(archivado_en, now()) END
WHERE negocio_id = $1 AND id = $2;

-- name: ProductoDeVariante :one
SELECT producto_id FROM variantes WHERE negocio_id = $1 AND id = $2;

-- name: CambiarVariante :exec
UPDATE variantes
SET valores = $3, sku = $4, codigo_barras = $5,
    archivado_en = CASE WHEN sqlc.arg(archivada)::bool THEN coalesce(archivado_en, now()) END
WHERE negocio_id = $1 AND id = $2;

-- name: SeVendeEnOtraSucursal :one
-- Sin variante, mira todas las del producto.
SELECT EXISTS (
  SELECT FROM precios pr
  JOIN variantes v ON v.negocio_id = pr.negocio_id AND v.id = pr.variante_id
  JOIN sucursales su ON su.negocio_id = pr.negocio_id AND su.id = pr.sucursal_id
  WHERE pr.negocio_id = sqlc.arg(negocio_id) AND v.producto_id = sqlc.arg(producto_id)
    AND (sqlc.narg(variante_id)::uuid IS NULL OR v.id = sqlc.narg(variante_id))
    AND su.id <> sqlc.arg(sucursal_id) AND su.archivado_en IS NULL
);

-- name: BloquearStockDeProducto :many
-- FOR UPDATE: espera a la compra o la venta que esté moviendo este stock, y lee
-- cómo lo dejó. En el mismo orden que los documentos (ADR-0013).
SELECT s.cantidad FROM stock s
JOIN variantes v ON v.negocio_id = s.negocio_id AND v.id = s.variante_id
JOIN sucursales su ON su.negocio_id = s.negocio_id AND su.id = s.sucursal_id AND su.archivado_en IS NULL
WHERE s.negocio_id = sqlc.arg(negocio_id) AND v.producto_id = sqlc.arg(producto_id)
  AND (sqlc.narg(variante_id)::uuid IS NULL OR v.id = sqlc.narg(variante_id))
ORDER BY s.sucursal_id, s.variante_id
FOR UPDATE OF s;

-- name: FijarMinimo :exec
-- Si la variante nunca tuvo stock en esa sucursal, crea su fila en cero.
INSERT INTO stock (negocio_id, sucursal_id, variante_id, minimo) VALUES ($1, $2, $3, $4)
ON CONFLICT (negocio_id, sucursal_id, variante_id) DO UPDATE SET minimo = EXCLUDED.minimo;

-- name: BuscarParaVender :many
-- Con palabras para buscar, tienen que estar todas. Sin ninguna, primero lo más
-- vendido: vendidas solo se calcula en ese caso. MATERIALIZED la suma una vez, y
-- el LIMIT 1 de adentro busca cada precio y cada stock por su clave: después de
-- una importación, Postgres cree que hay pocos y elegiría recorrerlos enteros
-- por cada variante.
WITH vendidas AS MATERIALIZED (
  SELECT l.variante_id, sum(l.cantidad) AS cantidad
  FROM ventas ve
  JOIN venta_lineas l ON l.negocio_id = ve.negocio_id AND l.venta_id = ve.id
  WHERE cardinality(sqlc.arg(patrones)::text[]) = 0
    AND ve.negocio_id = sqlc.arg(negocio_id) AND ve.sucursal_id = sqlc.arg(sucursal_id)
    AND ve.anulado_en IS NULL AND ve.creado_en >= sqlc.arg(vendidas_desde)
  GROUP BY l.variante_id
)
SELECT v.id, v.producto_id, p.nombre, p.atributos, v.valores, p.categoria_id, c.nombre AS categoria, p.unidad,
  v.sku, v.codigo_barras, (pr.precio IS NOT NULL)::bool AS tiene_precio, coalesce(pr.precio, 0)::numeric(14, 2) AS precio,
  coalesce(s.cantidad, 0)::numeric(12, 3) AS stock
FROM variantes v
JOIN productos p ON p.negocio_id = v.negocio_id AND p.id = v.producto_id
JOIN categorias c ON c.negocio_id = p.negocio_id AND c.id = p.categoria_id
LEFT JOIN LATERAL (
  SELECT x.precio FROM precios x
  WHERE x.negocio_id = v.negocio_id AND x.sucursal_id = sqlc.arg(sucursal_id) AND x.variante_id = v.id LIMIT 1
) pr ON true
LEFT JOIN LATERAL (
  SELECT x.cantidad FROM stock x
  WHERE x.negocio_id = v.negocio_id AND x.sucursal_id = sqlc.arg(sucursal_id) AND x.variante_id = v.id LIMIT 1
) s ON true
LEFT JOIN vendidas ON vendidas.variante_id = v.id
WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.archivado_en IS NULL AND p.archivado_en IS NULL
  AND (cardinality(sqlc.arg(patrones)::text[]) = 0
    OR unaccent(lower(concat_ws(' ', p.nombre, array_to_string(v.valores, ' '), v.sku, v.codigo_barras)))
       LIKE ALL (ARRAY(SELECT unaccent(lower(x)) FROM unnest(sqlc.arg(patrones)::text[]) AS x)))
ORDER BY coalesce(lower(sqlc.arg(texto)::text) IN (lower(v.sku), lower(v.codigo_barras)), false) DESC,
  vendidas.cantidad DESC NULLS LAST, lower(p.nombre), v.id
LIMIT sqlc.arg(limite);
