-- +goose Up

-- Datos públicos, iguales para todos los negocios. Los carga la tarea diaria con
-- el rol app_datos; la API solo los lee (ADR-0018, ADR-0028).
CREATE TABLE cotizaciones_dolar (
  fecha  date NOT NULL,
  tipo   text NOT NULL CHECK (tipo IN ('oficial', 'blue')),
  compra numeric(14, 2) NOT NULL CHECK (compra > 0),
  venta  numeric(14, 2) NOT NULL CHECK (venta > 0),
  PRIMARY KEY (tipo, fecha)
);

CREATE TABLE ipc_mensual (
  mes    date PRIMARY KEY CHECK (extract(day FROM mes) = 1),
  indice numeric(16, 4) NOT NULL CHECK (indice > 0)
);

ALTER TABLE cotizaciones_dolar ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE ipc_mensual        ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;

CREATE POLICY cotizaciones_ver    ON cotizaciones_dolar FOR SELECT USING (true);
CREATE POLICY cotizaciones_cargar ON cotizaciones_dolar FOR INSERT WITH CHECK (true);
CREATE POLICY ipc_ver             ON ipc_mensual FOR SELECT USING (true);
CREATE POLICY ipc_cargar          ON ipc_mensual FOR INSERT WITH CHECK (true);

GRANT SELECT ON cotizaciones_dolar, ipc_mensual TO app_api;
GRANT SELECT, INSERT ON cotizaciones_dolar, ipc_mensual TO app_datos;
