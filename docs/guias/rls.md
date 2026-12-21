# Guía de estudio: Row-Level Security (RLS) en PostgreSQL

> Material de estudio para entender la decisión de [ADR-0004](../adr/0004-multi-tenant-rls.md).
> Orden sugerido: leé las secciones 1 a 3, hacé el ejercicio de la sección 7 en un Postgres local y recién ahí pasá a las trampas (sección 5).

---

## 1. Qué problema resuelve

En una base **multi-tenant** compartida, cada fila pertenece a un negocio (`negocio_id`). Sin RLS, el aislamiento depende de que **todas** las consultas del código tengan `WHERE negocio_id = ?`. Basta con olvidarlo una vez (un reporte nuevo, un endpoint apurado) para que un negocio vea datos de otro.

Con RLS, **la base de datos agrega ese filtro sola** a cada consulta, según quién pregunta. El filtro en el código sigue existiendo; RLS es la segunda barrera (*defensa en profundidad*).

Modelo mental: una política RLS es un `WHERE` invisible que Postgres pega a cada `SELECT`, `UPDATE` y `DELETE`, más un `CHECK` invisible en cada `INSERT` y `UPDATE`.

---

## 2. Conceptos

| Concepto | Qué hace |
|----------|----------|
| `ALTER TABLE t ENABLE ROW LEVEL SECURITY` | Activa RLS en la tabla. **Sin políticas, se deniega todo** (salvo para los roles que lo saltean). |
| `ALTER TABLE t FORCE ROW LEVEL SECURITY` | Aplica RLS también al **dueño** de la tabla, que por defecto la saltea. |
| `CREATE POLICY ... USING (expr)` | Qué filas existentes son **visibles** (`SELECT`) o **modificables** (`UPDATE`, `DELETE`). |
| `CREATE POLICY ... WITH CHECK (expr)` | Qué filas **nuevas o modificadas** se aceptan (`INSERT`, `UPDATE`). Si falla, da error. |
| `FOR SELECT / INSERT / UPDATE / DELETE / ALL` | A qué comandos aplica la política (por defecto `ALL`). |
| `TO rol` | A qué roles aplica (por defecto `PUBLIC`). |
| `PERMISSIVE` (por defecto) | Varias políticas permisivas se combinan con **OR**. |
| `RESTRICTIVE` | Se combinan con **AND** con las permisivas: sirven para exigir una condición extra. |
| `BYPASSRLS` / superusuario | Atributos de rol que **ignoran** RLS por completo. |

`USING` vs `WITH CHECK`: `USING` filtra filas **que ya existen**; `WITH CHECK` valida filas **que se escriben**. En una política `FOR ALL` o `FOR UPDATE` sin `WITH CHECK`, Postgres reutiliza la expresión de `USING` como check. Igual conviene escribir las dos explícitas: se lee la intención, y si algún día se separan por comando (`FOR INSERT` solo admite `WITH CHECK`), no se pierde la validación.

---

## 3. Cómo lo aplicamos en este proyecto

### 3.1 Roles

Detalle y motivos en [ADR-0014](../adr/0014-roles-y-endurecimiento-rls.md).

```sql
-- app_migraciones: dueño del esquema, corre goose. Se crea con Terraform (rol de Neon):
-- es miembro de neon_superuser y saltea RLS, que es lo que necesita para migrar datos
-- (con FORCE, el dueño sin BYPASSRLS haría UPDATEs que afectan 0 filas sin error).

-- infra/sql/roles.sql, ejecutado por app_migraciones. NUNCA crear estos roles desde
-- la consola, la API ni Terraform de Neon: quedarían en neon_superuser con BYPASSRLS.
CREATE ROLE app_api LOGIN PASSWORD '...' NOBYPASSRLS;          -- la API
CREATE ROLE app_backup LOGIN PASSWORD '...' BYPASSRLS;          -- pg_dump
GRANT pg_read_all_data TO app_backup;
ALTER ROLE app_backup SET default_transaction_read_only = on;
```

### 3.2 Tabla con aislamiento

```sql
CREATE TABLE ventas (
  id           uuid PRIMARY KEY,
  negocio_id   uuid NOT NULL REFERENCES negocios (id),
  sucursal_id  uuid NOT NULL,
  numero       bigint NOT NULL,
  total        numeric(14,2) NOT NULL,
  creado_por   uuid NOT NULL,
  creado_en    timestamptz NOT NULL DEFAULT now(),
  anulado_por  uuid,
  anulado_en   timestamptz,
  motivo_anulacion text,

  UNIQUE (negocio_id, id),                          -- habilita FKs compuestas hacia esta tabla
  UNIQUE (negocio_id, sucursal_id, numero),         -- correlativo por sucursal
  FOREIGN KEY (negocio_id, sucursal_id)
    REFERENCES sucursales (negocio_id, id)          -- impide referenciar sucursales de otro negocio
);

CREATE INDEX ON ventas (negocio_id, creado_en);    -- negocio_id siempre primero

ALTER TABLE ventas ENABLE ROW LEVEL SECURITY;
ALTER TABLE ventas FORCE  ROW LEVEL SECURITY;

CREATE POLICY aislamiento_negocio ON ventas
  USING      (negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid)
  WITH CHECK (negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid);

GRANT SELECT, INSERT ON ventas TO app_api;                              -- sin DELETE: nada se borra
GRANT UPDATE (anulado_por, anulado_en, motivo_anulacion) ON ventas TO app_api;  -- solo anular, nunca editar
```

Qué hace cada pieza de la política:

- `current_setting('app.negocio_id', true)`: lee una variable de configuración propia. El `true` hace que devuelva `NULL` en vez de dar error si no existe.
- `NULLIF(..., '')`: si la variable se definió alguna vez en la sesión y después se reseteó, vale `''` y no `NULL`. Sin el `NULLIF`, `''::uuid` da error.
- Si no hay contexto, la comparación da `NULL` → ninguna fila visible y ningún insert aceptado. **Falla cerrado**, que es lo que queremos.

### 3.3 La tabla `membresias` (el huevo y la gallina)

Para saber si el usuario puede entrar al negocio X hay que leer `membresias`, pero todavía no fijamos el negocio. Por eso `membresias` tiene sus propias políticas: **ver** tus membresías y, una vez fijado el negocio, las de ese negocio (el dueño ve a sus empleados); **escribir** solo en el negocio actual.

Van separadas por comando a propósito. Una sola política `FOR ALL` con `USING (propia OR del negocio)` permitiría hacer `UPDATE` de una membresía propia **de otro negocio** y moverla al actual.

```sql
CREATE POLICY membresias_ver ON membresias FOR SELECT
  USING (
    usuario_id = NULLIF(current_setting('app.usuario_id', true), '')::uuid
    OR negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid
  );

CREATE POLICY membresias_alta ON membresias FOR INSERT
  WITH CHECK (negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid);

CREATE POLICY membresias_cambio ON membresias FOR UPDATE
  USING      (negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid)
  WITH CHECK (negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid);
```

Quitar a un empleado es `UPDATE membresias SET baja_en = now()`; `RolEnNegocio` solo considera filas con `baja_en IS NULL`. Las políticas de `usuarios` y `negocios` siguen la misma idea y están en [ADR-0014](../adr/0014-roles-y-endurecimiento-rls.md).

### 3.4 El contexto por request en Go

Cada request autenticado corre **dentro de una transacción**, en tres pasos:

```go
// shortcut: firma ilustrativa; los tipos reales salen de sqlc.
func (db *DB) EnNegocio(ctx context.Context, auth0Sub string, negocioID uuid.UUID,
	fn func(q *sqlc.Queries, rol string) error) error {

	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)

		// 1. Identidad: quién pregunta. El sub sale del JWT; con él, RLS deja ver solo su fila de usuarios.
		if _, err := tx.Exec(ctx, `SELECT set_config('app.auth0_sub', $1, true)`, auth0Sub); err != nil {
			return err
		}
		usuarioID, err := q.UsuarioPorSub(ctx, auth0Sub) // el alta del usuario la hace EnUsuario (ADR-0016)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.usuario_id', $1, true)`, usuarioID.String()); err != nil {
			return err
		}

		// 2. Autorización: ¿pertenece al negocio que pide (header X-Negocio-Id)?
		rol, err := q.RolEnNegocio(ctx, negocioID) // ... WHERE negocio_id = $1 AND baja_en IS NULL
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSinAcceso // el handler lo traduce a 403
		}
		if err != nil {
			return err
		}

		// 3. Contexto de negocio: desde acá, RLS filtra todo por este negocio.
		if _, err := tx.Exec(ctx, `SELECT set_config('app.negocio_id', $1, true)`, negocioID.String()); err != nil {
			return err
		}

		return fn(q, rol)
	})
}
```

¿Por qué `set_config(..., true)` y no `SET LOCAL`?

- El tercer argumento `true` significa **local a la transacción**: al hacer `COMMIT` o `ROLLBACK`, el valor desaparece.
- `SET LOCAL app.negocio_id = $1` **no acepta parámetros**: habría que concatenar el valor en el SQL (riesgo de inyección). `set_config` es una función común y sí los acepta.

---

## 4. Por qué importa "local a la transacción"

Neon usa un **pooler** (PgBouncer) en **modo transacción**: la misma conexión física se reutiliza para requests de **distintos** negocios, una transacción tras otra.

- Si se usara `SET` (de sesión) en vez de `set_config(..., true)`, el `app.negocio_id` del negocio A **quedaría pegado** a la conexión, y el siguiente request (quizá del negocio B, o sin contexto) heredaría el valor de A. Esa sería una fuga de datos real.
- Con `set_config(..., true)`, el valor muere con la transacción. Por eso **toda consulta con datos de negocio va dentro de una transacción**, incluidas las de solo lectura.

---

## 5. Trampas comunes

| # | Trampa | Qué pasa | Cómo se evita |
|---|--------|----------|---------------|
| 1 | La API se conecta con el rol **dueño** de las tablas | El dueño saltea RLS | Roles separados + `FORCE ROW LEVEL SECURITY` |
| 2 | El rol de la API es **superusuario** o tiene `BYPASSRLS` | RLS no aplica | `NOBYPASSRLS` y verificar con `SELECT rolname, rolsuper, rolbypassrls FROM pg_roles` |
| 3 | En Neon, los roles creados desde la consola, la API, la CLI **o Terraform** son miembros de `neon_superuser`, que tiene `BYPASSRLS` | RLS no aplica a ese rol | Crear `app_api` **solo por SQL** (`infra/sql/roles.sql`) y testear en CI, como `app_api`, que `SELECT count(*) FROM pg_roles WHERE (rolbypassrls OR rolsuper) AND pg_has_role('app_api', oid, 'MEMBER')` dé 0 (funciona también en un Postgres local, donde `neon_superuser` no existe) |
| 4 | `SET` en vez de `set_config(..., true)` | Contexto pegado a la conexión del pool | Sección 4 |
| 5 | `current_setting` devuelve `''` | Error de casteo a `uuid` | `NULLIF(..., '')` |
| 6 | **Vistas** | Por defecto, una vista se ejecuta con los permisos de su **dueño**: saltea RLS | `CREATE VIEW ... WITH (security_invoker = true)` (Postgres ≥ 15) |
| 7 | Funciones `SECURITY DEFINER` | Corren como su dueño: saltean RLS | Evitarlas, o filtrar explícitamente adentro |
| 8 | **Claves foráneas** | Los chequeos de FK **no** pasan por RLS: se puede insertar una venta que apunte a la variante de otro negocio si se conoce su UUID | FKs compuestas `(negocio_id, x_id)` → `(negocio_id, id)` |
| 9 | **Restricciones `UNIQUE` globales** | Un error de "ya existe" revela que el dato existe en otro negocio | `UNIQUE (negocio_id, sku)`, nunca `UNIQUE (sku)` |
| 10 | **`COPY FROM`** | No está soportado en tablas con RLS para roles sujetos a RLS: el `CopyFrom` de pgx falla | La importación de CSV usa `INSERT` por lotes (por ejemplo, `INSERT ... SELECT unnest($1::uuid[]), ...`) |
| 11 | `pg_dump` con un rol sujeto a RLS (con `FORCE`, **incluso el dueño**) | Falla, o con `--enable-row-security` exporta solo una parte | Rol dedicado `app_backup` con `BYPASSRLS` y `pg_read_all_data` (ver [guía de backups](backups.md)) |
| 12 | Consultas fuera de una transacción | Sin contexto: devuelven vacío (falla cerrado) y parece un bug | Pasar siempre por `EnNegocio(...)` |
| 13 | Índices sin `negocio_id` adelante | El filtro de RLS obliga a recorrer de más | Índices compuestos que empiecen por `negocio_id` |
| 14 | Funciones marcadas `LEAKPROOF` | Postgres evalúa la política **antes** que las condiciones del usuario, salvo las funciones `LEAKPROOF`, que puede adelantar. Una función propia marcada así que lance errores con el valor (`RAISE`) podría revelar filas filtradas | No marcar funciones propias como `LEAKPROOF` (requiere superusuario, y no hace falta) |

---

## 6. Cómo testearlo

Tests de integración con **testcontainers-go** (Postgres real, no mocks), conectándose **como `app_api`**:

1. Crear los negocios A y B, cada uno con ventas.
2. Con el contexto de A:
   - `SELECT` de ventas → solo ve las de A.
   - `SELECT` por ID de una venta de B → `ErrNoRows`.
   - `INSERT` con `negocio_id = B` → error de política (`new row violates row-level security policy`).
   - `UPDATE` de una venta de B → 0 filas afectadas.
   - `INSERT` de una venta de A que referencia una sucursal de B → error de FK compuesta.
3. Sin contexto: `SELECT` → 0 filas.
4. Usuario sin membresía en B que pide `X-Negocio-Id: B` → `ErrSinAcceso` (403).
5. **Test de cobertura del esquema**: **toda** tabla de `public` tiene RLS activado y forzado y al menos una política, salvo una lista explícita. No alcanza con mirar las tablas con `negocio_id`: `negocios` y `usuarios` no la tienen y también deben estar protegidas. Así, una tabla nueva sin RLS rompe el CI.

```sql
-- Tablas sin RLS forzado o sin políticas (debe devolver 0 filas)
SELECT c.relname
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = 'public'
WHERE c.relkind IN ('r', 'p')
  AND c.relname NOT IN ('goose_db_version')            -- excepciones explícitas
  AND (NOT (c.relrowsecurity AND c.relforcerowsecurity)
       OR NOT EXISTS (SELECT 1 FROM pg_policies p
                      WHERE p.schemaname = 'public' AND p.tablename = c.relname));
```

6. **Inmutabilidad**: como `app_api`, un `UPDATE ventas SET total = ...` falla con `permission denied`; solo las columnas `anulado_*` se pueden actualizar. Lo mismo con `UPDATE negocios SET plan = ...`, `UPDATE membresias SET rol = ...` y `UPDATE usuarios SET auth0_sub = ...`.
7. **Sin `UPDATE` amplio**: `information_schema.table_privileges` no tiene ninguna fila de `app_api` con `UPDATE`, `DELETE` o `TRUNCATE`: todo `UPDATE` es por columna ([ADR-0025](../adr/0025-permisos-por-columna.md)).

RLS y `GRANT` se complementan: RLS decide **qué filas** puede tocar un rol; `GRANT` decide **qué operaciones y qué columnas**.

---

## 7. Ejercicio práctico (30 minutos, local)

```bash
docker run --rm -d --name pg-rls -e POSTGRES_PASSWORD=pg -p 5432:5432 postgres:17
docker exec -it pg-rls psql -U postgres
```

1. Creá `app_api` sin `BYPASSRLS`, la tabla `ventas` de la sección 3.2 (simplificada) y la política.
2. Insertá filas de dos negocios como `postgres` (superusuario: saltea RLS).
3. `SET ROLE app_api;` y hacé `SELECT * FROM ventas;` → 0 filas (sin contexto).
4. `BEGIN; SELECT set_config('app.negocio_id', '<uuid A>', true); SELECT * FROM ventas; COMMIT;` → solo A.
5. Repetí el `SELECT` después del `COMMIT` → 0 filas otra vez.
6. Probá un `INSERT` con el `negocio_id` de B dentro del contexto de A → error.
7. Sacá el `FORCE`, conectate como dueño y fijate cómo cambia todo.

---

## 8. Bibliografía

**Documentación oficial de PostgreSQL**

- [Row Security Policies](https://www.postgresql.org/docs/current/ddl-rowsecurity.html): el capítulo base, leelo entero.
- [CREATE POLICY](https://www.postgresql.org/docs/current/sql-createpolicy.html): sintaxis, `USING` / `WITH CHECK`, permisivas y restrictivas.
- [ALTER TABLE](https://www.postgresql.org/docs/current/sql-altertable.html) (`ENABLE` / `FORCE ROW LEVEL SECURITY`).
- [CREATE ROLE](https://www.postgresql.org/docs/current/sql-createrole.html) (`BYPASSRLS`).
- [Funciones de configuración (`set_config`, `current_setting`)](https://www.postgresql.org/docs/current/functions-admin.html#FUNCTIONS-ADMIN-SET).
- [CREATE VIEW](https://www.postgresql.org/docs/current/sql-createview.html) (`security_invoker`).
- [COPY](https://www.postgresql.org/docs/current/sql-copy.html) (nota sobre RLS).

**Artículos y guías**

- AWS Database Blog, [Multi-tenant data isolation with PostgreSQL Row Level Security](https://aws.amazon.com/blogs/database/multi-tenant-data-isolation-with-postgresql-row-level-security/): exactamente nuestro patrón, con variables de sesión.
- Supabase, [Row Level Security](https://supabase.com/docs/guides/database/postgres/row-level-security): otro enfoque (RLS con el JWT dentro de la base), útil para comparar.
- AWS SaaS Factory, [SaaS Tenant Isolation Strategies (whitepaper)](https://docs.aws.amazon.com/whitepapers/latest/saas-tenant-isolation-strategies/saas-tenant-isolation-strategies.html): modelos *silo*, *pool* y *bridge*; nosotros usamos *pool*.
- Neon, [Connection pooling](https://neon.com/docs/connect/connection-pooling): por qué el modo transacción obliga a usar contexto local.

**Herramientas**

- [pgx v5](https://github.com/jackc/pgx) (`pgx.BeginFunc`).
- [testcontainers-go: módulo Postgres](https://golang.testcontainers.org/modules/postgres/).
