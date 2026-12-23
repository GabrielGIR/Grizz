-- La carga de productos por CSV.

-- name: BloquearNegocioParaImportar :one
-- Dos importaciones del mismo negocio van de a una: así solo una es la primera, y
-- la segunda ve los productos que creó la otra. NO KEY: no frena las ventas.
SELECT id FROM negocios WHERE id = $1 FOR NO KEY UPDATE;

-- name: HashDeImportacion :one
SELECT hash_pedido FROM importaciones WHERE negocio_id = $1 AND id = $2;

-- name: HayImportaciones :one
SELECT EXISTS (SELECT FROM importaciones WHERE negocio_id = $1);

-- name: ProductosQueYaExisten :many
-- Cuáles de estos nombres ya son de un producto, tal como vinieron.
SELECT DISTINCT n.nombre::text AS nombre
FROM (SELECT unnest(sqlc.arg(nombres)::text[]) AS nombre) n
JOIN productos p ON p.negocio_id = sqlc.arg(negocio_id) AND lower(p.nombre) = lower(n.nombre);

-- name: CategoriasPorNombre :many
-- FOR SHARE: igual que en CategoriaParaUsar, nadie las archiva mientras tanto.
SELECT n.nombre::text AS nombre, c.id, (c.archivado_en IS NOT NULL)::bool AS archivada
FROM (SELECT DISTINCT unnest(sqlc.arg(nombres)::text[]) AS nombre) n
JOIN categorias c ON c.negocio_id = sqlc.arg(negocio_id) AND lower(c.nombre) = lower(n.nombre)
FOR SHARE OF c;

-- name: CrearImportacion :execrows
INSERT INTO importaciones (id, negocio_id, sucursal_id, filas, hash_pedido, creado_por)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (id) DO NOTHING;

-- name: CrearCategorias :exec
INSERT INTO categorias (id, negocio_id, nombre, creado_por)
SELECT n.id, sqlc.arg(negocio_id), n.nombre, sqlc.arg(creado_por)
FROM (SELECT unnest(sqlc.arg(ids)::uuid[]) AS id, unnest(sqlc.arg(nombres)::text[]) AS nombre) n;

-- name: CargarStockInicial :exec
INSERT INTO stock (negocio_id, sucursal_id, variante_id, cantidad, costo_promedio)
SELECT sqlc.arg(negocio_id), sqlc.arg(sucursal_id), n.variante_id, n.cantidad, n.costo
FROM (
  SELECT unnest(sqlc.arg(variantes)::uuid[]) AS variante_id, unnest(sqlc.arg(cantidades)::numeric[]) AS cantidad,
    unnest(sqlc.arg(costos)::numeric[]) AS costo
) n;

-- name: AnotarCargaInicial :exec
-- Sin cantidad no hubo movimiento: queda solo el costo, en stock.
INSERT INTO movimientos_stock (id, negocio_id, sucursal_id, variante_id, tipo, cantidad, costo_unitario, documento_id, creado_por)
SELECT n.id, sqlc.arg(negocio_id), sqlc.arg(sucursal_id), n.variante_id, sqlc.arg(tipo), n.cantidad, n.costo,
  sqlc.arg(documento_id), sqlc.arg(creado_por)
FROM (
  SELECT unnest(sqlc.arg(ids)::uuid[]) AS id, unnest(sqlc.arg(variantes)::uuid[]) AS variante_id,
    unnest(sqlc.arg(cantidades)::numeric[]) AS cantidad, unnest(sqlc.arg(costos)::numeric[]) AS costo
) n
WHERE n.cantidad > 0
ORDER BY n.variante_id;

-- name: ImportacionConfirmada :one
-- Lo que se crea en una transacción tiene la misma hora exacta, porque now() es la
-- de su comienzo: con eso se sabe qué creó esta importación.
SELECT i.filas,
  (SELECT count(*) FROM productos p
   WHERE p.negocio_id = i.negocio_id AND p.creado_en = i.creado_en AND p.creado_por = i.creado_por)::int AS productos,
  ARRAY(SELECT c.nombre FROM categorias c
        WHERE c.negocio_id = i.negocio_id AND c.creado_en = i.creado_en AND c.creado_por = i.creado_por
        ORDER BY lower(c.nombre))::text[] AS categorias_nuevas
FROM importaciones i
WHERE i.negocio_id = $1 AND i.id = $2;
