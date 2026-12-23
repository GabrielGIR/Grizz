# Tarea 3: la migración de `sucursales`

Tu primera tabla. Es la que me destraba a mí: el alta de negocios y las invitaciones la necesitan.

**Dónde**: un archivo nuevo, `api/migraciones/0004_sucursales.sql`.

**Tu modelo**: `0003_membresias.sql`. Tiene casi todo lo que vas a necesitar.

## Qué tiene que tener

| Columna | Tipo | Detalle |
|---------|------|---------|
| `id` | `uuid` | Clave primaria. No lleva `DEFAULT`: lo genera Go |
| `negocio_id` | `uuid` | Obligatoria. Apunta a `negocios`, y si se borra el negocio se borra la sucursal |
| `nombre` | `text` | Obligatoria, y no puede estar en blanco |
| `archivado_en` | `timestamptz` | Vacía mientras está activa |
| `creado_por` | `uuid` | Obligatoria. Apunta a `usuarios` |
| `creado_en` | `timestamptz` | Obligatoria, por defecto ahora |

Y además:

1. Un `UNIQUE (negocio_id, id)`. Parece de más, porque `id` ya es único. Lo pide el punto 4.
2. RLS activado y **forzado**, con una política: solo se ven y se escriben las sucursales del negocio actual.
3. Permisos para `app_api`: leer, insertar, y cambiar **solo** `nombre` y `archivado_en`.
4. La clave foránea que quedó pendiente en `membresias`: `(negocio_id, sucursal_id)` tiene que apuntar a `sucursales (negocio_id, id)`.

## Pistas

1. La primera línea es `-- +goose Up`. Sin eso, goose no la corre.
2. Para el nombre en blanco, mirá cómo lo hace `0002_negocios.sql`.
3. Alcanza con una política sin `FOR`: vale para todos los comandos. La de `membresias` está dividida por un motivo que acá no existe. ¿Cuál es?
4. Para el punto 4 la tabla ya existe: es un `ALTER TABLE ... ADD FOREIGN KEY`.
5. ¿Por qué dos columnas en esa clave? Las claves foráneas **no pasan por RLS**. Con `sucursal_id` solo, un empleado de A podría quedar en una sucursal de B.

## Qué leer

- [Guía de RLS](../rls.md), secciones 3.2 y 5 (trampa 8).
- [CREATE TABLE](https://www.postgresql.org/docs/17/sql-createtable.html): los ejemplos del final.

## Cómo comprobarlo

Con Docker abierto, corré todos los del paquete, porque los tests del esquema también revisan tu tabla:

```bash
go test ./internal/plataforma/db
```

| Si dice | Falta |
|---------|-------|
| `no existe la tabla sucursales` | El archivo, o su nombre no empieza con `0004_` |
| `falta ENABLE o FORCE ROW LEVEL SECURITY` | El punto 2 |
| `la API no puede crear una sucursal en su negocio` | Los `GRANT`, o el `WITH CHECK` de la política |
| `app_api puede cambiar [...], se esperaba [...]` | Diste un `UPDATE` de más o de menos |
| `error = <nil>, se esperaba el código 23503` | La clave foránea del punto 4 |
| `a esta clave foránea le falta negocio_id` | La clave del punto 4 tiene una sola columna |
| `no se puede borrar un negocio con sucursales` | El `ON DELETE CASCADE` |

Después aplicala a tu base: `go run ./cmd/grizz-admin migrar`.

**Si la cambiás después de aplicarla**, goose no la vuelve a correr. En tu compu, empezá de cero:

```bash
docker compose down -v
docker compose up -d --wait
go run ./cmd/grizz-admin migrar
```

`down -v` borra los datos de tu base local. En producción eso no se hace nunca: ahí se corrige con otra migración.
