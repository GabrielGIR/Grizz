-- +goose Up

-- Personas que entran a Grizz. Es global: una persona puede estar en varios
-- negocios, por eso no tiene negocio_id (ADR-0016).
CREATE TABLE usuarios (
  id        uuid PRIMARY KEY,
  auth0_sub text NOT NULL UNIQUE,
  email     text NOT NULL UNIQUE CHECK (email = lower(email) AND email <> ''),
  nombre    text COLLATE "es-x-icu" NOT NULL,
  creado_en timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE usuarios ENABLE ROW LEVEL SECURITY;
ALTER TABLE usuarios FORCE  ROW LEVEL SECURITY;

-- Cada persona ve y escribe solo su fila. 0003 agrega la política que deja ver
-- también a los compañeros de equipo.
CREATE POLICY usuarios_ver_propio ON usuarios FOR SELECT
  USING (auth0_sub = NULLIF(current_setting('app.auth0_sub', true), ''));

CREATE POLICY usuarios_alta ON usuarios FOR INSERT
  WITH CHECK (auth0_sub = NULLIF(current_setting('app.auth0_sub', true), ''));

CREATE POLICY usuarios_cambio ON usuarios FOR UPDATE
  USING      (auth0_sub = NULLIF(current_setting('app.auth0_sub', true), ''))
  WITH CHECK (auth0_sub = NULLIF(current_setting('app.auth0_sub', true), ''));

-- auth0_sub no está: cambiarlo sería cambiar con qué cuenta se entra (ADR-0025).
GRANT SELECT, INSERT ON usuarios TO app_api;
GRANT UPDATE (email, nombre) ON usuarios TO app_api;
