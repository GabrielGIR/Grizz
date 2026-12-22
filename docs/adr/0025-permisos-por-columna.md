---
status: aceptada
date: 2026-12-21
---

# `UPDATE` por columna en todas las tablas

Modifica [ADR-0014](0014-roles-y-endurecimiento-rls.md). Surge del hallazgo C-3 de la [revisión del backend](../revisiones/2026-12-21-revision-backend.md).

## Contexto y planteo del problema

ADR-0014 limitó por columna los documentos (ventas, compras, gastos, ajustes, transferencias), así que de ellos solo se pueden escribir las columnas `anulado_*`. El resto de las tablas quedó con `UPDATE` sobre la tabla entera. RLS decide **qué filas** puede tocar `app_api`, pero no **qué columnas**:

- En `negocios`, la política deja actualizar la fila del negocio actual a cualquier miembro, incluido un empleado. Con `UPDATE` sobre toda la tabla, `app_api` puede escribir `plan`, `plan_vence_en` y `prueba_hasta`. Lo único que impide que alguien se active un plan o se extienda la prueba es el código Go.
- En `membresias`, un `UPDATE` puede cambiar el `rol` de un empleado a `dueno`.
- En `usuarios`, un `UPDATE` puede cambiar el `auth0_sub`, es decir, con qué cuenta de Auth0 se entra.

## Factores de decisión

- Las columnas que definen el cobro, la identidad y los permisos no pueden depender solo del código.
- Que una tabla nueva no pueda quedar con un `UPDATE` amplio sin que el CI lo note.

## Opciones consideradas

1. **`GRANT UPDATE (columnas)`**: privilegios por columna de Postgres.
2. **Triggers** que rechazan cambios en ciertas columnas.
3. Dejarlo en el código.

## Decisión

Opción 1. Es declarativa, se ve en la migración y Postgres la verifica antes de ejecutar la sentencia. Los triggers son código escondido en la base.

**Regla general**: `app_api` **nunca** tiene `UPDATE` sobre una tabla entera; siempre recibe una lista de columnas. Nunca están en esa lista `id`, `negocio_id`, `creado_por` ni `creado_en`. `DELETE` y `TRUNCATE` siguen sin otorgarse.

**Columnas que `app_api` puede actualizar**

| Tabla | `UPDATE` permitido | Lo que queda fuera, y quién lo escribe |
|-------|--------------------|-----------------------------------------|
| `negocios` | `nombre`, `condicion_iva`, `baja_solicitada_en` | `plan`, `plan_vence_en`: solo `grizz-admin`. `prueba_hasta`: solo al crear. `zona_horaria`: fija al crear, porque cambiarla mueve los cortes de los meses pasados (confirmado el 22/12/2026) |
| `usuarios` | `email`, `nombre` | `auth0_sub`: solo al crear |
| `membresias` | `baja_en` | `rol`, `sucursal_id`, `usuario_id`: para cambiarlos, baja y nueva invitación |
| `invitaciones` | `usada_en`, `usada_por`, `revocada_en` | `rol`, `sucursal_id`, `token_hash`, `vence_en` |
| `sucursales`, `categorias`, `gasto_categorias`, `proveedores` | `nombre`, `archivado_en` | — |
| `productos` | `categoria_id`, `descripcion`, `atributos`, `alicuota_iva`, `archivado_en` | `unidad`: cambiarla cambia el significado de las cantidades ya vendidas (confirmado el 22/12/2026) |
| `variantes` | `valores`, `sku`, `codigo_barras`, `archivado_en` | `producto_id` |
| `precios` | `precio` | — |
| `promociones` | `activa`, `hasta`, `archivado_en` | El resto: una promoción usada en ventas no cambia sus condiciones; se archiva y se crea otra (confirmado el 22/12/2026) |
| `stock` | `cantidad`, `costo_promedio`, `minimo` | — |
| `contadores` | `ultimo` | — |
| Documentos (ADR-0014) | `anulado_por`, `anulado_en`, `motivo_anulacion` | — |

**Alta del negocio**: `INSERT` por columnas (`id`, `nombre`, `zona_horaria`, `condicion_iva`, `prueba_hasta`, `creado_por`). `plan` y `plan_vence_en` quedan en `NULL` y no se pueden insertar. `creado_en` toma su `DEFAULT now()`. Para que `prueba_hasta` no pueda ser una fecha arbitraria: `CHECK (prueba_hasta <= creado_en + interval '31 days')`. El cálculo exacto (fin del día 30 en la zona del negocio) sigue en Go.

**Test de CI** (conectado como `app_api`): ninguna tabla tiene `UPDATE` sobre la tabla entera, y ninguna tiene `DELETE` ni `TRUNCATE`.

```sql
-- Debe devolver 0 filas
SELECT table_name, privilege_type
FROM information_schema.table_privileges
WHERE grantee = 'app_api'
  AND privilege_type IN ('UPDATE', 'DELETE', 'TRUNCATE');
```

Y un test por cada columna sensible: como `app_api`, `UPDATE negocios SET plan = 'pro'`, `UPDATE membresias SET rol = 'dueno'` y `UPDATE usuarios SET auth0_sub = 'x'` fallan con `permission denied`.

### Consecuencias

- 👍 El plan, la identidad y los roles quedan protegidos por la base, no solo por el código.
- 👍 Una tabla nueva con `UPDATE` amplio rompe el CI.
- 👎 Cada columna nueva que deba poder editarse necesita su `GRANT` en la migración. Si falta, el error es `permission denied` y aparece en el primer test que la use.
- 👎 sqlc no lo detecta al generar: el error aparece recién al correr la consulta.
