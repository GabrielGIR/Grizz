-- name: DatosDelNegocio :one
SELECT nombre, zona_horaria, condicion_iva, prueba_hasta, plan, plan_vence_en, baja_solicitada_en, sucursales_contratadas
FROM negocios WHERE id = $1;

-- name: SucursalParaOperar :one
-- FOR SHARE: mientras dure la operación, nadie la puede archivar.
SELECT (archivado_en IS NOT NULL)::bool AS archivada FROM sucursales WHERE negocio_id = $1 AND id = $2 FOR SHARE;

-- name: SumarContador :one
-- La fila queda bloqueada hasta el final de la transacción: si se deshace, el
-- número no se pierde.
UPDATE contadores SET ultimo = ultimo + 1
WHERE negocio_id = $1 AND sucursal_id = $2 AND tipo = $3
RETURNING ultimo;
