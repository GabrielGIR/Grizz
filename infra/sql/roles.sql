-- Roles de la base (ADR-0014, ADR-0028). Lo corre app_migraciones, antes que las
-- migraciones. Se puede correr muchas veces: crea lo que falta y corrige lo demás.
--
--   psql "$URL_DE_APP_MIGRACIONES" -v ON_ERROR_STOP=1 \
--     -v clave_api=... -v clave_backup=... -v clave_datos=... -f infra/sql/roles.sql
--
-- NUNCA crear estos roles desde la consola, la API o Terraform de Neon: quedarían
-- dentro de neon_superuser, que saltea RLS, y ningún negocio estaría aislado.

-- CREATE ROLE no tiene IF NOT EXISTS: se arma la sentencia solo para los que
-- faltan, y \gexec ejecuta lo que devolvió la consulta.
SELECT format('CREATE ROLE %I', rol)
FROM unnest(ARRAY['app_api', 'app_backup', 'app_datos']) AS rol
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = rol)
\gexec

-- La API. Sin BYPASSRLS: solo ve lo que las políticas le dejan ver.
ALTER ROLE app_api LOGIN NOBYPASSRLS PASSWORD :'clave_api';

-- La tarea diaria que carga cotizaciones e IPC (ADR-0028, M-7).
ALTER ROLE app_datos LOGIN NOBYPASSRLS PASSWORD :'clave_datos';

-- pg_dump. Saltea RLS porque tiene que copiar todo, pero no puede escribir.
ALTER ROLE app_backup LOGIN BYPASSRLS PASSWORD :'clave_backup';
ALTER ROLE app_backup SET default_transaction_read_only = on;
GRANT pg_read_all_data TO app_backup;

-- Los permisos sobre cada tabla no van acá: van en la migración que la crea.
