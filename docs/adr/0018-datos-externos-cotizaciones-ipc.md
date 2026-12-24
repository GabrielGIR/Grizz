---
status: aceptada, modificada por ADR-0023, ADR-0027, ADR-0028, ADR-0032 y ADR-0033
date: 2026-12-15
---

# Tareas programadas: cotizaciones del dólar, IPC y borrado de negocios

## Contexto y planteo del problema

Los [requisitos del MVP](../requisitos/mvp.md) agregan tres cosas que no ocurren dentro de un request:

1. **Dólar oficial y blue de cada día** (RN-22). [dolarapi.com](https://github.com/enzonotario/dolarapi.com) los da gratis y sin clave, pero es un proyecto comunitario y no ofrece historial: si no los guardamos cada día, se pierden.
2. **IPC mensual del INDEC** (RN-21), publicado alrededor del día 15 del mes siguiente en la [API de Series de Tiempo de datos.gob.ar](https://series-tiempo-ar-api-english.readthedocs.io/en/latest/quick_start/) (oficial y gratuita).
3. **Borrado de negocios** vencidos hace 180 días o con baja pedida hace 30 (RN-28, RN-30). `app_api` no tiene `DELETE` ([ADR-0014](0014-roles-y-endurecimiento-rls.md)), a propósito.

El [diseño del sistema](../arquitectura/diseno-del-sistema.md) dejaba las tareas programadas para cuando una función las necesitara: ese momento es este.

## Factores de decisión

- Sin servidores ni servicios nuevos que administrar.
- Que una tarea que deja de correr avise.
- El borrado no debe poder dispararse desde la API.

## Opciones consideradas

1. **EventBridge Scheduler → la misma Lambda** para los datos externos; **GitHub Actions** para el borrado.
2. **Todo en GitHub Actions** (cron).
3. **Consultar las fuentes en cada request**, con caché.

## Decisión

**Cotizaciones e IPC**: opción 1.

- Una regla de **EventBridge Scheduler** invoca la Lambda de la API todos los días a las 20:00 de Argentina (cierre del mercado cambiario). El Lambda Web Adapter entrega los eventos que no son HTTP en una ruta propia (`/events`, la que configura `AWS_LWA_PASS_THROUGH_PATH`). API Gateway **no** expone esa ruta: solo rutea `/v1/*` y `/healthz`.
- La tarea:
  - guarda en `cotizaciones_dolar (fecha, tipo, compra, venta)` el oficial y el blue del día;
  - consulta el IPC y guarda en `ipc_mensual (mes, indice)` los meses que falten (cada día, hasta que el INDEC publique el mes);
  - con `INSERT ... ON CONFLICT DO NOTHING`, para que repetirla no cambie nada;
  - publica la métrica `CotizacionOk` en CloudWatch si guardó la cotización del día.
- Una alarma avisa si falta `CotizacionOk` durante **72 h** (los fines de semana el mercado no cotiza, pero la fuente devuelve el último valor) ([ADR-0017](0017-observabilidad-y-operacion.md)).
- Ambas tablas son datos de referencia **sin `negocio_id`**, con RLS forzado como todas ([ADR-0014](0014-roles-y-endurecimiento-rls.md)): política `FOR SELECT USING (true)` y `FOR INSERT WITH CHECK (true)`. `app_api` tiene `SELECT, INSERT`, sin `UPDATE`: una cotización guardada no cambia.
- Verificar antes de construir: el ID exacto de la serie del IPC nacional nivel general en datos.gob.ar, y si el BCRA ofrece una API del oficial que sirva de respaldo de dolarapi.com.

**Borrado de negocios**: un workflow semanal de GitHub Actions corre el comando `grizz-admin purgar` con el rol `app_migraciones` (dueño de las tablas).

- Borra los negocios con `estado = vencida` hace más de 180 días o con `baja_solicitada_en` hace más de 30: `DELETE FROM negocios WHERE id = $1`.
- Todas las FK hacia `negocios` son `ON DELETE CASCADE`; las demás FK compuestas quedan con la acción por defecto (`NO ACTION`, no `RESTRICT`), que se verifica al final de la sentencia, cuando ya se borró todo el negocio.
- Borra también los `usuarios` que quedaron sin ninguna membresía.
- Registra en el log cuántos negocios borró, sin datos de ellos.

**Activación de planes** (pago manual, CU-22): el mismo binario `grizz-admin`, con el comando `activar-plan <negocio> <plan> <vence>`, corrido a mano con `app_migraciones`. No hay endpoint de administración en la API.

Se descarta la opción 2 para las cotizaciones porque GitHub puede desactivar los workflows programados ([guía de backups](../guias/backups.md), trampa 6), y la opción 3 porque la fuente no da historial: el dato de un día pasado no se puede consultar después.

### Consecuencias

- 👍 Sin infraestructura nueva: la misma imagen, un scheduler y una alarma más en Terraform.
- 👍 Ningún endpoint público puede borrar un negocio ni activar un plan.
- 👎 Depender de dolarapi.com: si desaparece, hay que cambiar de fuente (la tarea es la única que la conoce).
- 👎 Sin cotizaciones anteriores al lanzamiento: los meses previos no se ven en dólares.
- 👎 El borrado es irreversible en la base; los dumps lo conservan 30 días más ([guía de backups](../guias/backups.md)).
