---
status: aceptada, modificada por ADR-0031
date: 2026-12-22
---

# Ajustes menores de la revisión del backend

Modifica [ADR-0007](0007-stock-movimientos-saldo.md), [ADR-0011](0011-deploy-lambda-amplify.md), [ADR-0013](0013-anulacion-compras-y-concurrencia-stock.md), [ADR-0014](0014-roles-y-endurecimiento-rls.md), [ADR-0015](0015-convenciones-api.md), [ADR-0017](0017-observabilidad-y-operacion.md) y [ADR-0018](0018-datos-externos-cotizaciones-ipc.md). Reúne los hallazgos menores (M) de la [revisión del backend](../revisiones/2026-12-21-revision-backend.md).

## Contexto y planteo del problema

La revisión encontró detalles que no cambian ninguna decisión, pero que dejados así producen un error concreto al construir. Cada uno es chico; se registran juntos para no abrir un ADR por cada línea.

## Decisión

| # | Modifica | Qué cambia | Por qué |
|---|----------|------------|---------|
| M-1 | 0007 | `movimientos_stock.tipo` suma **`devolucion`** | El diseño lo usaba y la lista de tipos no lo tenía |
| M-3 | 0011, 0017 | `pgxpool`: **`MaxConns` 2**, `MaxConnIdleTime` de 1 minuto, y reintento ante un error de conexión **antes de escribir nada** en la transacción | Una instancia de Lambda atiende un request por vez: 4 conexiones son de más. Además, al congelarse la instancia quedan conexiones muertas |
| M-4 | 0017 | **JWT authorizer** nativo de API Gateway HTTP API (valida firma, `iss`, `aud` y `exp`), además de la validación en Go | Un token inválido no llega a invocar la Lambda: un flood sin autenticar no cuesta invocaciones |
| M-7 | 0014, 0018 | Rol **`app_datos`**, creado por `infra/sql/roles.sql`, sin `BYPASSRLS`: `SELECT, INSERT` en `cotizaciones_dolar` e `ipc_mensual`. **`app_api` solo `SELECT`** en esas tablas | La tarea programada usa su propia conexión (otra cadena en SSM). Un bug en un endpoint no puede escribir cotizaciones falsas que ven todos los negocios |
| M-9 | 0015 | La importación CSV tiene que entrar en **25 s** (el timeout de la Lambda), no en 30. Esquemas separados **`MontoPositivo`** (precios, costos, pagos) y `Monto` (con signo, solo donde haga falta) | Corrige un número que no coincidía con ADR-0017, y evita aceptar precios negativos por contrato |
| M-10 | 0013 | `movimientos_stock.orden` es `GENERATED ALWAYS AS IDENTITY` con **`CACHE 1`**, con un comentario en la migración que dice que no se cambia | Con caché, cada conexión reserva su propio rango de números y `orden` deja de reflejar el orden real de los bloqueos |

### Consecuencias

- 👍 Cada punto deja de ser una trampa al escribir la primera migración o el primer Terraform.
- 👎 Un rol de base más (`app_datos`) y una cadena de conexión más en SSM.
- 👎 El JWT se valida dos veces: en API Gateway y en Go. Se mantienen los dos porque Go necesita el `sub` y los claims, y el entorno local no tiene API Gateway.
