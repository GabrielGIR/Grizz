---
status: aceptada
date: 2026-12-24
---

# Cómo se publica y se opera Grizz en AWS

Modifica [ADR-0011](0011-deploy-lambda-amplify.md), [ADR-0012](0012-terraform.md), [ADR-0017](0017-observabilidad-y-operacion.md), [ADR-0018](0018-datos-externos-cotizaciones-ipc.md), [ADR-0027](0027-tareas-programadas-reintentos-y-avisos.md) y [ADR-0029](0029-emails-ses-aviso-de-borrado.md). Los pasos están en la [guía para publicar](../guias/publicar.md).

## Contexto y planteo del problema

La arquitectura ya estaba decidida. Al escribir el Terraform y los workflows aparecieron cosas que los ADR no definían, o que en AWS no se pueden hacer como estaban escritas.

**Nada de esto se aplicó todavía en una cuenta real.** El plan de Terraform se prueba en el CI contra un AWS simulado, y la imagen de la API se construye y arranca de verdad. Lo que AWS rechace al aplicarlo se corrige ese día.

## Decisión

| # | Modifica | Qué se hizo | Por qué |
|---|----------|-------------|---------|
| 1 | 0012 | **Terraform se aplica desde una compu**, no desde el CI | Para aplicarlo, GitHub necesitaría permisos de administrador sobre la cuenta. Hoy cada workflow tiene un rol con lo justo, y ninguno puede crear ni borrar infraestructura. Con una persona trabajando, no se pisa nadie |
| 2 | 0011 | Publicar es **manual**: Actions → Publicar, solo desde `main` | Un push a `main` no tiene que cambiar producción sin que alguien lo decida. Corre antes todos los controles de la API y de la app |
| 3 | 0011 | El orden es migraciones → API → app. **Una migración tiene que andar también con el código anterior** | Entre un paso y el otro conviven la base nueva y la API vieja |
| 4 | 0011 | La etiqueta de la imagen es el **commit**, y no se puede reescribir. API Gateway llama al alias `prod` | Se sabe qué código corre. Volver atrás es apuntar el alias a la versión anterior, sin compilar |
| 5 | 0011 | Los secretos se cargan **a mano en SSM** (`/grizz/prod/base-datos-api` y `/grizz/prod/base-datos-externos`). La Lambda recibe el nombre, no el valor, y lee solo el suyo | Si los creara Terraform, quedarían escritos en su estado |
| 6 | 0012 | Auth0 y Neon se configuran **a mano, con la guía**, y no con Terraform | Son una docena de pasos que se hacen una vez. Dos proveedores más, con sus claves, cuestan más que lo que ahorran. Se revisa si hay un segundo entorno |
| 7 | 0018, 0027 | La purga y el aviso corren **dos veces por semana** (lunes y jueves), no una | La alarma que avisa si dejan de correr puede mirar hasta 7 días para atrás: es el máximo de CloudWatch. ADR-0027 decía 8. Con una corrida por semana, un atraso de minutos de GitHub la dispararía |
| 8 | 0027 | Si la tarea del dólar falla, la reintenta **Lambda**, no el programador | El programador la invoca y no espera la respuesta: nunca se entera de un error. El Web Adapter se configura para que un `500` cuente como error |
| 9 | 0011 | El **dominio es opcional**, y va en dos pasadas | Se puede probar todo con las direcciones que da AWS antes de comprarlo. La segunda pasada existe porque el certificado no sale hasta que están los registros DNS |
| 10 | 0017 | La concurrencia reservada es una variable, y arranca en **-1** (sin reservar) | Una cuenta nueva de AWS tiene un tope total de 10 y no deja reservar ninguna. Mientras tanto frena API Gateway: 50 requests por segundo |
| 11 | 0017 | El `request_id` lo genera **la API** y vuelve en la cabecera `X-Request-Id`. No se usa el de API Gateway | Alcanza con uno. Es el mismo en local y en AWS, y es el que ve la persona en un error |
| 12 | — | Los backups van a un bucket en `us-east-1` con **Object Lock en modo compliance por 30 días** | Ni la cuenta root puede borrar un backup antes. El rol que los sube no puede leerlos |
| 13 | — | Una sola lista de reglas de seguridad del navegador (CSP), en `client/csp.json` | La usan Amplify y la prueba en el navegador. Así se encontró que bloqueaba el inicio de sesión de Auth0 antes de publicarlo |
| 14 | 0018 | Las cuentas de Auth0 de los negocios purgados llegan **por email** (SNS) para borrarlas a mano. No se escriben en el log | Son pocas, y borrarlas solas pide una clave de administración de Auth0. El log de GitHub no es lugar para identificadores de personas |
| 15 | 0029 | `avisar` corre **antes** que `purgar`. Manda el email y después lo anota | Si el servidor de emails falla, no se borra a nadie que no haya sido avisado. En el peor caso, alguien recibe el aviso dos veces |

### Consecuencias

- 👍 Ninguna clave de AWS vive en GitHub: entra con OIDC, y solo desde `main`.
- 👍 Mientras la variable `AWS_CUENTA` no exista, los workflows programados no hacen nada: `main` no falla todas las noches antes de tener la cuenta.
- 👍 Costo fijo cercano a cero, con una alarma de presupuesto en US$10.
- 👎 Quien aplica Terraform necesita credenciales de administrador en su compu.
- 👎 Lo configurado a mano en Auth0 y Neon no queda versionado. La guía es el único registro: si se cambia algo ahí, hay que anotarlo.
- 👎 GitHub deja de correr los programados de un repo público después de 60 días sin actividad. Por eso hay una alarma para el backup y otra para la purga.

## Más información

- AWS, [CloudWatch: límites de las alarmas](https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/AlarmThatSendsEmail.html)
- AWS, [Invocación asíncrona de Lambda](https://docs.aws.amazon.com/lambda/latest/dg/invocation-async.html)
