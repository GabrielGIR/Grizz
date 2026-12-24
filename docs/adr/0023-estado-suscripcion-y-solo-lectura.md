---
status: aceptada, modificada por ADR-0033
date: 2026-12-21
---

# Estado de la suscripción calculado y salida del modo solo lectura

Modifica [ADR-0018](0018-datos-externos-cotizaciones-ipc.md) (criterio de la purga) y la [guía de permisos](../guias/permisos-por-plan.md), sección 4. Surge de los hallazgos C-1, C-2 y C-4 de la [revisión del backend](../revisiones/2026-12-21-revision-backend.md).

## Contexto y planteo del problema

1. `negocios.estado` se guardaba, pero ningún proceso lo pasaba a `vencida`. Tampoco se guardaba **desde cuándo** estaba vencido, así que la purga de ADR-0018 («vencida hace más de 180 días») no tenía con qué calcularse y no hubiera borrado nada.
2. Una cuenta vencida solo permitía leer, exportar y elegir plan. Para pasar a un plan más chico, RN-29 exige archivar sucursales o dar de baja usuarios, y esas dos operaciones eran escrituras rechazadas con `402`. El dueño no tenía forma de salir.
3. El conteo de usuarios para el límite del plan dependía de RLS para filtrar por negocio. La política de `membresias` deja ver además todas las membresías del usuario actual, y al aceptar una invitación ese usuario es el invitado: se contaban sus membresías en otros negocios.

## Factores de decisión

- Un solo lugar que diga en qué estado está un negocio, sin procesos que lo actualicen.
- Ningún camino sin salida para el dueño que quiere seguir pagando un plan más chico.
- El modo solo lectura no puede regalar funciones: lo que se permite tiene que reducir el negocio, nunca agregarle algo.

## Opciones consideradas

**Estado**: (1) guardarlo y actualizarlo con una tarea diaria; (2) **calcularlo** a partir de fechas que ya existen.
**Bajar de plan vencido**: (1) habilitar archivar y dar de baja como excepciones sueltas; (2) **una sola operación** en la que el dueño elige el plan y, en el mismo pedido, qué sucursales archiva y a qué miembros da de baja.

## Decisión

**Estado calculado** (opción 1 descartada: una tarea más que puede fallar sin avisar).

- Se elimina la columna `negocios.estado`. Quedan `prueba_hasta`, `plan`, `plan_vence_en` y `baja_solicitada_en`.
- Una función pura en Go, `planes.Estado(negocio, ahora)`:
  - `vence = max(prueba_hasta, plan_vence_en)` (un `null` cuenta como el pasado).
  - `baja_pedida` si `baja_solicitada_en` no es nulo; si no, `en_prueba` si `ahora < prueba_hasta` y no hay plan pago; `activa` si `ahora < vence`; `vencida` en otro caso.
  - `dias_vencida = ahora − vence`, en días de la zona horaria del negocio.
- La usan el middleware de solo lectura, `GET /v1/me/permisos`, el aviso de los 150 días (RN-28) y la purga.
- **Purga** (`grizz-admin purgar`): borra los negocios con `vence` anterior a 180 días o con `baja_solicitada_en` anterior a 30 días. La misma condición se escribe una vez en SQL y tiene un test que la compara con `planes.Estado` en los bordes (día 179, 180 y 181).

**Bajar de plan desde una cuenta vencida o en prueba** (opción 2).

- `POST /v1/plan/eleccion` recibe el plan elegido y, si sobran recursos, las **sucursales a archivar** y los **miembros a dar de baja**. El dueño decide cuáles (decidido el 21/12/2026).
- Todo ocurre en una transacción, con la fila del negocio bloqueada: se valida que lo que queda entre en el plan nuevo, se archivan las sucursales, se dan de baja sus miembros y se revocan sus invitaciones pendientes. Si lo que queda no entra, se responde `409` con lo que sigue sobrando, y no se cambia nada.
- **Una sucursal archivada así conserva su stock** y no se exige dejarlo en cero (excepción a RN-08). Archivar es reversible: si el negocio vuelve a un plan que la incluya, el dueño la desarchiva con su stock intacto. Se elige así porque transferir y ajustar son escrituras que el modo solo lectura no permite (confirmado el 23/12/2026).
- Los miembros de una sucursal que se archiva tienen que estar en la lista de bajas. Si no están, la respuesta es `409` y los nombra: nada se da de baja sin que el dueño lo vea.
- El plan queda **elegido**, y sigue activándolo el administrador cuando recibe el pago (CU-22).

**Excepciones del modo solo lectura** (todas solo para el dueño): exportar datos, elegir plan (con los ajustes de arriba), revocar invitaciones, pedir la baja y cancelarla. El resto de las escrituras responde `402`.

**Límites**: toda consulta a `membresias` o a `sucursales` filtra **siempre** por `negocio_id = $1` en el SQL. RLS es la segunda barrera, no el filtro.

### Consecuencias

- 👍 No hay estado que se desincronice: el mismo cálculo da el mismo resultado en todos lados.
- 👍 El dueño siempre puede pasar a un plan más chico, y elige qué conserva.
- 👍 Nada se archiva ni se da de baja sin que el dueño lo marque.
- 👎 Una sucursal archivada puede tener stock. Los reportes de stock y la invariante de CI tienen que contemplarlo.
- 👎 La condición de la purga existe dos veces (Go y SQL): el test de bordes las mantiene iguales.

**Tests obligatorios**: estado en los bordes de la prueba y del vencimiento; un Pro vencido con 2 sucursales elige Básico y archiva una (sin transferir su stock); elegir Básico sin marcar los miembros de la sucursal archivada da `409`; contar el límite de usuarios cuando el invitado es miembro de otros 2 negocios.
