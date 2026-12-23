#!/bin/sh
# Deja el Postgres local (y el de los tests) como va a estar Neon: una base
# "grizz" cuyo dueño es app_migraciones, que NO es superusuario.
#
# Las claves de este archivo son solo locales. Las de producción son secretos.
set -e

psql -v ON_ERROR_STOP=1 -U postgres <<'SQL'
-- En Neon este rol lo crea Terraform y ya viene con estos atributos.
CREATE ROLE app_migraciones LOGIN PASSWORD 'local' CREATEROLE BYPASSRLS;
GRANT pg_read_all_data TO app_migraciones WITH ADMIN OPTION;
CREATE DATABASE grizz OWNER app_migraciones;
SQL

# Desde acá, igual que en producción: el mismo script y el mismo rol.
psql -v ON_ERROR_STOP=1 -U app_migraciones -d grizz \
  -v clave_api=local -v clave_backup=local -v clave_datos=local \
  -f /infra/sql/roles.sql
