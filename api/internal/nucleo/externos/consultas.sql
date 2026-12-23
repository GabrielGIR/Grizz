-- La tarea corre con app_datos, que solo puede leer e insertar. Lo ya guardado no
-- cambia: correrla de más no hace nada (ADR-0018).

-- name: GuardarCotizaciones :execrows
INSERT INTO cotizaciones_dolar (tipo, fecha, compra, venta)
SELECT sqlc.arg(tipo)::text, unnest(sqlc.arg(fechas)::date[]), unnest(sqlc.arg(compras)::numeric[]), unnest(sqlc.arg(ventas)::numeric[])
ON CONFLICT DO NOTHING;

-- name: UltimaCotizacion :one
SELECT fecha, venta FROM cotizaciones_dolar WHERE tipo = $1 ORDER BY fecha DESC LIMIT 1;

-- name: ContarDesde :one
SELECT count(*) FROM cotizaciones_dolar WHERE tipo = $1 AND fecha >= $2;

-- name: GuardarIndices :execrows
INSERT INTO ipc_mensual (mes, indice)
SELECT unnest(sqlc.arg(meses)::date[]), unnest(sqlc.arg(indices)::numeric[])
ON CONFLICT DO NOTHING;
