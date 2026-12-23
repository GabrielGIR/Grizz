-- name: DatosDelNegocio :one
SELECT nombre, zona_horaria, condicion_iva, prueba_hasta, plan, plan_vence_en, baja_solicitada_en, sucursales_contratadas
FROM negocios WHERE id = $1;
