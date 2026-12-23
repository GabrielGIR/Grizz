-- +goose Up

-- Para buscar "camara" y encontrar "Cámara".
CREATE EXTENSION IF NOT EXISTS unaccent;

CREATE TABLE categorias (
  id           uuid PRIMARY KEY,
  negocio_id   uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  nombre       text COLLATE "es-x-icu" NOT NULL CHECK (btrim(nombre) <> ''),
  archivado_en timestamptz,
  creado_por   uuid NOT NULL REFERENCES usuarios (id),
  creado_en    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (negocio_id, id)
);
-- "Cascos" y "cascos" son la misma.
CREATE UNIQUE INDEX categorias_nombre ON categorias (negocio_id, lower(nombre));

CREATE TABLE productos (
  id           uuid PRIMARY KEY,
  negocio_id   uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  categoria_id uuid NOT NULL,
  nombre       text COLLATE "es-x-icu" NOT NULL CHECK (btrim(nombre) <> ''),
  unidad       text NOT NULL CHECK (unidad IN ('unidad', 'kg', 'litro', 'metro')),
  descripcion  text NOT NULL DEFAULT '',
  -- Los nombres de sus atributos, en orden: {Talle, Color}. Son a lo sumo tres
  -- y siempre se leen juntos, así que no hace falta otra tabla (RN-04).
  atributos    text[] NOT NULL DEFAULT '{}'
               CHECK (cardinality(atributos) <= 3 AND array_position(atributos, NULL) IS NULL),
  alicuota_iva numeric(4, 2) NOT NULL DEFAULT 21 CHECK (alicuota_iva IN (0, 10.5, 21, 27)),
  archivado_en timestamptz,
  creado_por   uuid NOT NULL REFERENCES usuarios (id),
  creado_en    timestamptz NOT NULL DEFAULT now(),

  UNIQUE (negocio_id, id),
  FOREIGN KEY (negocio_id, categoria_id) REFERENCES categorias (negocio_id, id)
);
CREATE INDEX productos_nombre ON productos (negocio_id, lower(nombre), id);

-- Cada combinación de valores es una variante, con su stock y sus precios. Un
-- producto sin atributos tiene una sola, con valores vacíos.
CREATE TABLE variantes (
  id            uuid PRIMARY KEY,
  negocio_id    uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  producto_id   uuid NOT NULL,
  valores       text[] NOT NULL DEFAULT '{}' CHECK (array_position(valores, NULL) IS NULL),
  sku           text CHECK (btrim(sku) <> ''),
  codigo_barras text CHECK (btrim(codigo_barras) <> ''),
  archivado_en  timestamptz,
  creado_por    uuid NOT NULL REFERENCES usuarios (id),
  creado_en     timestamptz NOT NULL DEFAULT now(),

  UNIQUE (negocio_id, id),
  CONSTRAINT variantes_valores       UNIQUE (negocio_id, producto_id, valores),
  CONSTRAINT variantes_sku           UNIQUE (negocio_id, sku),
  CONSTRAINT variantes_codigo_barras UNIQUE (negocio_id, codigo_barras),
  FOREIGN KEY (negocio_id, producto_id) REFERENCES productos (negocio_id, id)
);

-- Precio de lista por sucursal (RN-12). Sin fila, esa sucursal todavía no puso
-- precio y no puede venderla.
CREATE TABLE precios (
  negocio_id  uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  sucursal_id uuid NOT NULL,
  variante_id uuid NOT NULL,
  precio      numeric(14, 2) NOT NULL CHECK (precio >= 0),

  PRIMARY KEY (negocio_id, sucursal_id, variante_id),
  FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id),
  FOREIGN KEY (negocio_id, variante_id) REFERENCES variantes (negocio_id, id)
);

CREATE TABLE proveedores (
  id           uuid PRIMARY KEY,
  negocio_id   uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  nombre       text COLLATE "es-x-icu" NOT NULL CHECK (btrim(nombre) <> ''),
  archivado_en timestamptz,
  creado_por   uuid NOT NULL REFERENCES usuarios (id),
  creado_en    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (negocio_id, id)
);
CREATE UNIQUE INDEX proveedores_nombre ON proveedores (negocio_id, lower(nombre));

ALTER TABLE categorias  ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE productos   ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE variantes   ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE precios     ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE proveedores ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;

CREATE POLICY categorias_del_negocio  ON categorias  USING (negocio_id = negocio_actual());
CREATE POLICY productos_del_negocio   ON productos   USING (negocio_id = negocio_actual());
CREATE POLICY variantes_del_negocio   ON variantes   USING (negocio_id = negocio_actual());
CREATE POLICY precios_del_negocio     ON precios     USING (negocio_id = negocio_actual());
CREATE POLICY proveedores_del_negocio ON proveedores USING (negocio_id = negocio_actual());

GRANT SELECT, INSERT ON categorias, productos, variantes, precios, proveedores TO app_api;
GRANT UPDATE (nombre, archivado_en) ON categorias TO app_api;
-- unidad no está: cambiarla cambiaría el significado de lo ya vendido (RN-05).
GRANT UPDATE (nombre, categoria_id, descripcion, atributos, alicuota_iva, archivado_en) ON productos TO app_api;
GRANT UPDATE (valores, sku, codigo_barras, archivado_en) ON variantes TO app_api;
GRANT UPDATE (precio) ON precios TO app_api;
GRANT UPDATE (nombre, archivado_en) ON proveedores TO app_api;
