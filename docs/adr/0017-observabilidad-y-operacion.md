---
status: aceptada, modificada por ADR-0028 y ADR-0032
date: 2026-12-14
---

# Observabilidad y operación del despliegue

Modifica [ADR-0011](0011-deploy-lambda-amplify.md).

## Contexto y planteo del problema

ADR-0011 define dónde corre el sistema, pero no cómo se entera el autor de que algo anda mal, ni cómo se vuelve atrás un deploy. Hoy solo hay logs JSON (`slog`), sin retención definida (CloudWatch los guarda para siempre y se cobran) y sin ninguna alarma. Con una sola persona, el sistema tiene que avisar solo.

Tampoco están definidos el timeout de la Lambda, el tope de concurrencia (cada instancia abre conexiones a Neon y cuesta plata), el rollback ni qué recursos hay que crear antes del primer `terraform apply`.

## Factores de decisión

- Enterarse por un mail, no por un cliente.
- Costo ≈ $0 y nada de servicios nuevos para administrar.
- Todo en Terraform.

## Opciones consideradas

1. **CloudWatch** (logs, métricas y alarmas nativas de Lambda y API Gateway) + **SNS por email**.
2. **Datadog, Grafana Cloud, Sentry**: más potentes, otra cuenta, otro proveedor.
3. **OpenTelemetry + X-Ray**: trazas distribuidas, para un sistema de un solo servicio.

## Decisión

Opción 1. Las opciones 2 y 3 se revisan si aparece un problema que los logs no explican.

**Logs**

- Retención de **30 días** en el log group de la Lambda.
- Una línea `slog` por request con: `request_id` (el de API Gateway), `metodo`, `ruta` (el patrón, no la URL con IDs), `estado`, `duracion_ms`, `negocio_id`, `usuario_id`. Nunca el cuerpo, tokens ni datos de clientes.
- Errores 5xx con el error completo en el log; al cliente solo `problem+json` con el `request_id`.

**Alarmas** (todas a un tópico SNS con suscripción de email):

| Alarma | Condición | Qué hacer |
|--------|-----------|-----------|
| Errores 5xx | API Gateway `5xx` ≥ 5 en 5 min | Buscar el `request_id` en los logs |
| Errores de la Lambda | `Errors` ≥ 1 en 5 min | Panic o timeout: logs de esa invocación |
| Throttling | `Throttles` ≥ 1 en 5 min | Se alcanzó el tope de concurrencia: ¿tráfico real o abuso? |
| Latencia | `Duration` p95 > 3 s durante 15 min | Neon frío, consulta lenta, o falta un índice |
| Backup faltante | Sin la métrica `BackupOk` en 26 h | Ver la [guía de backups](../guias/backups.md) |
| Presupuesto | AWS Budgets: gasto previsto del mes > US$10 | Revisar qué recurso creció |

**Healthcheck**: `GET /healthz` responde `200` **sin consultar la base**, para no despertar a Neon ni contar como tráfico. El estado de la base se ve en las alarmas de errores.

**Lambda**

- Timeout de **25 s** (menor que los 30 s de API Gateway: la Lambda corta primero y queda en el log).
- **Concurrencia reservada: 10**. Limita conexiones a Neon (10 × `MaxConns` 4 = 40) y el costo de un abuso. Se sube cuando la alarma de throttling lo muestre.
- `http.Server` con `ReadHeaderTimeout` de 5 s y contexto de request propagado a `pgx`, para que una consulta lenta se cancele con el request.

**Throttling de API Gateway**: límite por stage (50 rps, ráfaga 100). Es global, no por cliente: HTTP API no tiene límites por cliente ni AWS WAF. Se descarta pasar a REST API por esto en el MVP; el tope de concurrencia ya acota el daño.

**Rollback**: cada deploy publica una **versión** de la Lambda y mueve el alias `prod`. API Gateway invoca el alias. Volver atrás es mover el alias a la versión anterior (un comando, sin rebuild). Una migración no se revierte: se corrige hacia adelante ([ADR-0005](0005-goose-sqlc.md)).

**Pipeline**

- `concurrency: produccion` en los workflows de deploy de la app y de Terraform: nunca corren dos a la vez.
- Las migraciones deben ser compatibles con la versión anterior del código (aditivas), porque hay unos segundos en que el código viejo corre contra el esquema nuevo, y el rollback deja código viejo contra el esquema nuevo.

**Bootstrap** (`infra/bootstrap/`, aplicado una vez a mano): bucket del estado de Terraform, proveedor OIDC de GitHub y roles de IAM del pipeline, repositorio de ECR. Sin estos recursos el pipeline no puede arrancar.

**Se descarta** la Lambda Function URL como alternativa a API Gateway: pierde el dominio propio y el throttling.

### Consecuencias

- 👍 Cada falla relevante llega por mail con una acción concreta.
- 👍 Rollback en segundos.
- 👍 Costo acotado aunque alguien abuse de la API.
- 👎 Sin trazas: diagnosticar se hace con logs y `request_id`.
- 👎 El throttling global permite que un cliente agote el límite de todos. Revisar si aparece un cliente abusivo.
