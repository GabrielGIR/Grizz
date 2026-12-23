# Tarea 2: ejercicio de RLS

Vas a ver con tus ojos cómo Postgres esconde filas según quién pregunta. Es la base de la tarea 3. No se entrega código: son unos 30 minutos de probar.

**Leé antes** la [guía de RLS](../rls.md), secciones 1 a 3.

## Parte A: en una base descartable

```bash
docker run --rm -d --name pg-rls -e POSTGRES_PASSWORD=pg postgres:17-alpine
docker exec -it pg-rls psql -U postgres
```

Si el segundo comando falla, esperá unos segundos: Postgres está arrancando. Adentro de `psql`, `\q` sale y **toda sentencia termina con `;`**.

| # | Hacé esto | Tenés que ver |
|---|-----------|---------------|
| 1 | Creá dos roles, `dueno_tabla` y `app_api`, y corré `GRANT CREATE ON SCHEMA public TO dueno_tabla;` | `CREATE ROLE`, `GRANT` |
| 2 | `SET ROLE dueno_tabla;` y creá la tabla `ventas` con tres columnas: `id`, `negocio_id` y `total` | `CREATE TABLE` |
| 3 | Insertá una venta de un negocio `aaaaaaaa-0000-0000-0000-000000000000` y otra de uno `bbbbbbbb-...` | `INSERT 0 2` |
| 4 | Activá RLS (`ENABLE` y `FORCE`), creá la política de la sección 3.2 y dale `SELECT, INSERT` a `app_api` | |
| 5 | Todavía como dueño: `SELECT * FROM ventas;` | **0 filas**, aunque la tabla es tuya |
| 6 | `ALTER TABLE ventas NO FORCE ROW LEVEL SECURITY;` y repetí | **2 filas**: sin `FORCE`, el dueño se la saltea. Volvé a ponerlo |
| 7 | `RESET ROLE; SET ROLE app_api;` y consultá | **0 filas**: nadie dijo de qué negocio |
| 8 | `BEGIN;`, después `SELECT set_config('app.negocio_id', 'aaaaaaaa-0000-0000-0000-000000000000', true);` y consultá | **1 fila**, la de A |
| 9 | Ahí mismo, intentá insertar una venta de B | `new row violates row-level security policy` |
| 10 | `ROLLBACK;` y consultá otra vez | **0 filas**: el contexto murió con la transacción |

Al terminar: `docker stop pg-rls`. Se borra solo.

## Parte B: en la base de Grizz

Desde `api/`:

```bash
docker compose up -d --wait
go run ./cmd/grizz-admin migrar
go run ./cmd/api
```

En **otra** terminal, también en `api/`, pedí `/v1/me`: eso crea tu usuario. En PowerShell:

```powershell
$t = go run ./cmd/token-local
curl.exe -H "Authorization: Bearer $t" http://localhost:8080/v1/me
```

Ahora entrá a la base **como la API**:

```bash
docker compose exec base psql -U app_api -d grizz
```

1. `SELECT count(*) FROM usuarios;` da 0, aunque recién se creó uno. ¿Por qué?
2. Lográ verlo. La variable no es `app.negocio_id`: mirá la política en `api/migraciones/0001_usuarios.sql`. Tu `auth0_sub` es `local|gabriel@ejemplo.com`.
3. `UPDATE negocios SET plan = 'pro';` da `permission denied`. ¿Quién lo frenó: RLS o el `GRANT`?

## Está listo cuando podés contestar

1. ¿Qué diferencia hay entre `USING` y `WITH CHECK`?
2. ¿Por qué el tercer argumento de `set_config` es `true`?
3. ¿Por qué la API no se conecta como `app_migraciones`?

Mandame las tres respuestas con tus palabras, aunque no estés seguro.
