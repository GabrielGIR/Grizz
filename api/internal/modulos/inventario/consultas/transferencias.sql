-- name: BloquearStock :many
-- Bloquea estas variantes en estas sucursales, por sucursal y después por
-- variante: si todos usan el mismo orden, nadie queda esperando en círculo
-- (ADR-0013). Es un INSERT y no un SELECT ... FOR UPDATE porque la fila puede no
-- existir todavía, y lo que no existe no se puede bloquear: la crea en cero.
INSERT INTO stock AS s (negocio_id, sucursal_id, variante_id)
SELECT sqlc.arg(negocio_id)::uuid, su.id, va.id
FROM unnest(sqlc.arg(sucursales)::uuid[]) AS su (id), unnest(sqlc.arg(variantes)::uuid[]) AS va (id)
ORDER BY su.id, va.id
ON CONFLICT (negocio_id, sucursal_id, variante_id) DO UPDATE SET cantidad = s.cantidad
RETURNING s.cantidad, s.costo_promedio;

-- name: HashDeTransferencia :one
SELECT hash_pedido FROM transferencias WHERE negocio_id = $1 AND id = $2;

-- name: DestinoDeTransferencia :one
-- FOR SHARE: mientras dure la operación, nadie la puede archivar.
SELECT (archivado_en IS NOT NULL)::bool AS archivada FROM sucursales WHERE negocio_id = $1 AND id = $2 FOR SHARE;

-- name: CrearTransferencia :execrows
INSERT INTO transferencias (id, negocio_id, origen_id, destino_id, hash_pedido, creado_por)
VALUES ($1, $2, $3, $4, $5, $6)
-- Sin nombrar una columna cubre también UNIQUE (negocio_id, id): con (id), dos
-- pedidos iguales a la vez chocan con la otra clave y uno termina en error.
ON CONFLICT DO NOTHING;

-- name: CrearLineaDeTransferencia :exec
INSERT INTO transferencia_lineas (id, negocio_id, transferencia_id, variante_id, cantidad, costo_unitario)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: VerTransferencia :one
SELECT t.id, t.origen_id, o.nombre AS origen, t.destino_id, d.nombre AS destino, t.creado_en, u.nombre AS usuario
FROM transferencias t
JOIN sucursales o ON o.negocio_id = t.negocio_id AND o.id = t.origen_id
JOIN sucursales d ON d.negocio_id = t.negocio_id AND d.id = t.destino_id
JOIN usuarios u ON u.id = t.creado_por
WHERE t.negocio_id = $1 AND t.id = $2;

-- name: LineasDeTransferencias :many
-- Las de varias a la vez: un listado las trae con una sola consulta. Por id
-- quedan en el orden en que se cargaron: es un UUID v7.
SELECT l.transferencia_id, l.variante_id, p.nombre, v.valores, l.cantidad
FROM transferencia_lineas l
JOIN variantes v ON v.negocio_id = l.negocio_id AND v.id = l.variante_id
JOIN productos p ON p.negocio_id = v.negocio_id AND p.id = v.producto_id
WHERE l.negocio_id = sqlc.arg(negocio_id) AND l.transferencia_id = ANY(sqlc.arg(transferencias)::uuid[])
ORDER BY l.id;

-- name: BloquearSucursales :exec
SELECT FROM sucursales
WHERE negocio_id = sqlc.arg(negocio_id) AND id = ANY(sqlc.arg(sucursales)::uuid[])
ORDER BY id
FOR SHARE;
