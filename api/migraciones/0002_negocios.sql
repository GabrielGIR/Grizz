-- +goose Up

CREATE TABLE negocios (
  id            uuid PRIMARY KEY,
  nombre        text COLLATE "es-x-icu" NOT NULL CHECK (btrim(nombre) <> ''),
  zona_horaria  text NOT NULL DEFAULT 'America/Argentina/Buenos_Aires',
  condicion_iva text NOT NULL CHECK (condicion_iva IN ('monotributo', 'responsable_inscripto')),

  -- El estado (en prueba, activa, vencida) no se guarda: se calcula con estas
  -- fechas (ADR-0023).
  prueba_hasta       timestamptz NOT NULL,
  plan               text CHECK (plan IN ('basico', 'pro', 'avanzado')),
  plan_vence_en      timestamptz,
  baja_solicitada_en timestamptz,

  sucursales_contratadas int NOT NULL DEFAULT 1 CHECK (sucursales_contratadas >= 1),
  aviso_borrado_en       timestamptz,

  creado_por uuid NOT NULL REFERENCES usuarios (id),
  creado_en  timestamptz NOT NULL DEFAULT now(),

  CHECK ((plan IS NULL) = (plan_vence_en IS NULL)),
  -- Un error en el código no puede regalar una prueba larga (ADR-0025).
  CHECK (prueba_hasta <= creado_en + interval '31 days')
);

ALTER TABLE negocios ENABLE ROW LEVEL SECURITY;
ALTER TABLE negocios FORCE  ROW LEVEL SECURITY;

-- El negocio actual. 0003 agrega la política para listar "mis negocios".
CREATE POLICY negocios_ver_actual ON negocios FOR SELECT
  USING (id = NULLIF(current_setting('app.negocio_id', true), '')::uuid);

CREATE POLICY negocios_alta ON negocios FOR INSERT
  WITH CHECK (id = NULLIF(current_setting('app.negocio_id', true), '')::uuid);

CREATE POLICY negocios_cambio ON negocios FOR UPDATE
  USING      (id = NULLIF(current_setting('app.negocio_id', true), '')::uuid)
  WITH CHECK (id = NULLIF(current_setting('app.negocio_id', true), '')::uuid);

-- El plan, su vencimiento y las sucursales contratadas los escribe solo
-- grizz-admin: la API no puede ni al crear el negocio (ADR-0025).
GRANT SELECT ON negocios TO app_api;
GRANT INSERT (id, nombre, zona_horaria, condicion_iva, prueba_hasta, creado_por) ON negocios TO app_api;
GRANT UPDATE (nombre, condicion_iva, baja_solicitada_en) ON negocios TO app_api;
