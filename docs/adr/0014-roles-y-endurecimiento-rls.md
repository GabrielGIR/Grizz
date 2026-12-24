---
status: aceptada, modificada por ADR-0025, ADR-0028, ADR-0031 y ADR-0033
date: 2026-12-14
---

# Roles de base de datos y endurecimiento de RLS

Modifica [ADR-0004](0004-multi-tenant-rls.md).

## Contexto y planteo del problema

Revisando ADR-0004 y la [guía de RLS](../guias/rls.md) aparecieron huecos:

1. **Migraciones mudas**: con `FORCE ROW LEVEL SECURITY`, el dueño (`app_migraciones`) también queda sujeto a las políticas. Un `UPDATE` de datos en una migración, sin contexto de negocio, afecta **0 filas sin error**.
2. **Roles creados por Neon**: los roles creados desde la consola, la API, la CLI **o Terraform** (que usa la API) son miembros de `neon_superuser`, que tiene `BYPASSRLS`. Si `app_api` se crea así, RLS no protege nada.
3. **Tablas sin política**: `negocios` no tiene columna `negocio_id` y `usuarios` es global, así que el test de cobertura no las ve. Un error en una consulta a `usuarios` expone emails de todos los clientes.
4. **`membresias`**: la política `USING (propia OR del negocio actual) WITH CHECK (del negocio actual)` permite tomar una membresía propia de otro negocio y moverla al actual con un `UPDATE`.
5. **Sin bajas**: sin `DELETE` y sin columna de baja, no hay forma de quitarle el acceso a un empleado.
6. **`UPDATE` amplio**: `app_api` puede reescribir el total de una venta, contra la regla "nada se edita, se anula".

## Factores de decisión

- RLS debe fallar cerrado aunque se equivoque el código.
- Ningún rol de la API puede obtener `BYPASSRLS`, ni directa ni indirectamente.
- Lo mínimo que cierre cada hueco.

## Decisión

**Roles**

| Rol | Cómo se crea | `BYPASSRLS` | Uso |
|-----|--------------|-------------|-----|
| `app_migraciones` | Terraform (rol de Neon, miembro de `neon_superuser`) | Sí, heredable | goose. Dueño de las tablas. Necesita saltear RLS para migrar datos |
| `app_api` | **SQL**, script `infra/sql/roles.sql` | No | La API |
| `app_backup` | **SQL**, mismo script | Sí | `pg_dump`. Con `pg_read_all_data` y `default_transaction_read_only = on` |

- `infra/sql/roles.sql` es idempotente y lo corre el pipeline con `app_migraciones` antes de `goose up`. Las contraseñas vienen de secretos de GitHub, no del repo.
- Verificar en el primer despliegue que `app_migraciones` pueda crear un rol con `BYPASSRLS` en Neon (requiere tener ese atributo). Si no, `app_backup` se crea por Terraform y se le quitan privilegios de escritura.

**Test de CI** (funciona igual en Postgres local y en Neon): conectado como `app_api`,

```sql
-- Debe devolver 0: app_api no es ni puede volverse un rol que saltea RLS
SELECT count(*) FROM pg_roles
WHERE (rolbypassrls OR rolsuper) AND pg_has_role('app_api', oid, 'MEMBER');
```

**Contexto por request**: se agrega `app.auth0_sub`, fijado antes que todo lo demás. Orden: `app.auth0_sub` → buscar o crear el usuario → `app.usuario_id` → verificar membresía activa → `app.negocio_id`.

**Políticas nuevas o corregidas**

- `usuarios`: visible si `auth0_sub = app.auth0_sub`, o si el usuario tiene una membresía activa en el negocio actual (el dueño ve a su equipo). `WITH CHECK (auth0_sub = app.auth0_sub)`.
- `negocios`: visible si `id = app.negocio_id`, o si existe una membresía activa del usuario actual en ese negocio (para listar "mis negocios" antes de elegir uno). `INSERT` y `UPDATE` solo con `id = app.negocio_id`. Al crear un negocio, el ID se genera en Go y se fija como contexto antes del `INSERT` del negocio y de la membresía de dueño.
- `membresias`: tres políticas separadas.
  - `FOR SELECT USING (usuario_id = app.usuario_id OR negocio_id = app.negocio_id)`
  - `FOR INSERT WITH CHECK (negocio_id = app.negocio_id)`
  - `FOR UPDATE USING (negocio_id = app.negocio_id) WITH CHECK (negocio_id = app.negocio_id)`
- `membresias.baja_en timestamptz`: una membresía con `baja_en` no da acceso. Las políticas y `RolEnNegocio` filtran `baja_en IS NULL`.

**Permisos por columna** en documentos (ventas, compras, gastos, transferencias, ajustes):

```sql
GRANT SELECT, INSERT ON ventas TO app_api;
GRANT UPDATE (anulado_por, anulado_en, motivo_anulacion) ON ventas TO app_api;
```

Los datos maestros (productos, variantes, clientes, proveedores, sucursales) mantienen `UPDATE` completo y se archivan con `archivado_en`.

**Test de cobertura**: en vez de "toda tabla con `negocio_id`", **toda tabla del esquema `public` tiene RLS activado y forzado**, salvo una lista explícita en el test (`goose_db_version`). Una tabla nueva sin RLS rompe el CI aunque no tenga `negocio_id`.

### Consecuencias

- 👍 Ningún rol creado por Neon atiende requests.
- 👍 Las migraciones de datos funcionan.
- 👍 El historial de documentos es inmutable a nivel de base, no solo por convención.
- 👎 Un script SQL más fuera de Terraform (`infra/sql/roles.sql`).
- 👎 Una variable de contexto más por request.
