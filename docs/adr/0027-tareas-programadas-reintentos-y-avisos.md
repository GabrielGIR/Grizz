---
status: aceptada, modificada por ADR-0029, ADR-0032 y ADR-0033
date: 2026-12-22
---

# Tareas programadas: reintentos, fuente de respaldo y avisos de la purga

Modifica [ADR-0018](0018-datos-externos-cotizaciones-ipc.md). Surge de los hallazgos I-13 e I-14 de la [revisión del backend](../revisiones/2026-12-21-revision-backend.md).

## Contexto y planteo del problema

1. **Cotizaciones**: la tarea corre una vez por día. Si dolarapi.com falla ese día, el dato se pierde para siempre (no da historial), y la alarma de 72 h avisa cuando ya no hay forma de recuperarlo.
2. **Purga**: ADR-0018 la pone en un workflow programado de GitHub Actions. El mismo ADR descarta ese mecanismo para las cotizaciones porque GitHub puede desactivar los workflows programados. Si la purga deja de correr, nadie se entera, y no se borran los datos de quien pidió la baja. Además, borrar la fila de `usuarios` deja la cuenta (email y nombre) en Auth0.

## Decisión

**Cotizaciones**

- EventBridge Scheduler con **política de reintentos** (hasta 3, con espera creciente) y una **segunda corrida a las 23:00** de Argentina. Como la tarea usa `ON CONFLICT DO NOTHING`, correrla de más no cambia nada.
- **Fuentes de respaldo con historial**, consultadas cuando falta un día:
  - Dólar oficial: la API de Estadísticas Cambiarias del **BCRA**.
  - Dólar blue: **ArgentinaDatos** (`api.argentinadatos.com`), del mismo autor que dolarapi.com.

  Antes de construir hay que verificar que existan, qué endpoints tienen y si dan historial. Si lo dan, sirven además para cargar los meses anteriores al lanzamiento, que ADR-0018 daba por perdidos.
- La tarea rellena los días faltantes de los últimos 7 cada vez que corre.

**Purga: el sistema avisa y el administrador actúa** (decidido el 22/12/2026)

- `grizz-admin purgar` publica la métrica `PurgaOk` al terminar. Una alarma avisa por email si falta durante **8 días** (corre una vez por semana).
- Al terminar, manda un **resumen por email** al administrador por el tópico SNS de las alarmas: cuántos negocios borró y la lista de **cuentas de Auth0 que quedaron sin ningún negocio** (solo el `sub`, sin email ni nombre).
- El administrador borra esas cuentas de Auth0. Automatizarlo con la Management API de Auth0 queda para cuando la lista sea larga.

**Alarmas por métrica faltante**: `BackupOk`, `CotizacionOk` y `PurgaOk` se configuran con `treat_missing_data = breaching`. Sin eso, una métrica que nunca llega deja la alarma en `INSUFFICIENT_DATA` y no avisa nunca.

### Consecuencias

- 👍 Un día de falla de la fuente se recupera solo.
- 👍 Si la purga se apaga, el administrador se entera en una semana.
- 👎 Dos fuentes externas más que conocer, aunque solo se usan como respaldo.
- 👎 Borrar en Auth0 es una tarea manual del administrador. Si se olvida, quedan cuentas sin negocio, que no pueden ver datos de nadie.
