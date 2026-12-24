---
status: aceptada, modificada por ADR-0033
date: 2026-12-23
---

# Decisiones tomadas al construir el esqueleto de la API

Modifica [ADR-0014](0014-roles-y-endurecimiento-rls.md), [ADR-0015](0015-convenciones-api.md), [ADR-0016](0016-identidad-usuarios-auth0.md), [ADR-0028](0028-ajustes-menores-revision.md) y [ADR-0030](0030-orden-de-arranque-y-ubicacion-contrato.md). El código explicado paso a paso está en la [guía del esqueleto](../guias/esqueleto.md).

## Contexto y planteo del problema

Al escribir el código aparecieron detalles que los ADR no definían, o que definían de una forma que en la práctica no convenía. Se registran juntos porque ninguno cambia la arquitectura.

## Decisión

| # | Modifica | Qué se hizo | Por qué |
|---|----------|-------------|---------|
| 1 | 0030 | `GET /healthz` **no está** en `openapi.yaml` | El contrato es para los clientes de la API. `/healthz` lo usa quien opera el servidor, y no lleva token ni formato de error |
| 2 | 0016 | Los tokens locales se aceptan **siempre que no se corra en AWS**, sin activarlos con una variable. En AWS no hay valores por defecto: si falta la base o Auth0, la API no arranca | Lambda define `AWS_LAMBDA_FUNCTION_NAME` siempre, así que nadie se puede olvidar de apagarlos. Y en una compu, `go run ./cmd/api` anda sin configurar nada. La clave que los firma se genera en cada compu y git la ignora |
| 3 | 0028 (M-3) | En lugar de reintentar, el pool **prueba la conexión antes de cada uso** (`ShouldPing`) | Cubre el mismo caso sin código de reintento propio. Por defecto, pgx solo prueba las que llevan más de un segundo libres, y un test mostró que no alcanza. Cuesta un viaje más a la base por request |
| 4 | 0015 | Lo que no cumple el contrato da siempre **`400`**. El **`422`** queda para reglas que el contrato no puede expresar, como un ID con la hora corrida | «`400`/`422`» no decía cuándo usar cada uno |
| 5 | 0016 | El usuario se crea con `ON CONFLICT DO NOTHING`, **sin nombrar la columna**, y se vuelve a buscar | Con `ON CONFLICT (auth0_sub)`, dos primeros requests simultáneos de la misma persona a veces chocaban por el email y ella veía «ya tenés cuenta». Pasaba en unas 3 de cada 60 corridas del test |
| 6 | 0014 | Si en Neon `app_migraciones` no puede otorgar `pg_read_all_data`, se le da a `app_backup` `SELECT` sobre las tablas con `ALTER DEFAULT PRIVILEGES` | Desde Postgres 16, para otorgar ese rol hay que tenerlo con `ADMIN OPTION`. En local se lo damos; en Neon **falta verificarlo** |
| 7 | — | El descuento por medio de pago se reparte por **diferencia de acumulados**, no ajustando todo en la última línea ([RN-15](../requisitos/mvp.md#3-reglas-de-negocio)) | Con muchas líneas chicas, ajustar solo la última la podía dejar con un descuento negativo. Así suma igual de exacto y ninguna línea se aleja más de un centavo |
| 8 | — | Los tests de tareas sin terminar se llaman `TestTarea...` y en CI corren aparte, sin frenar | Fallan a propósito. Mezclados con los demás, el CI estaría siempre en rojo y taparía un error de verdad |

## Queda abierto

| Qué | Cuándo se define |
|-----|------------------|
| Ver el nombre de quien **ya no trabaja** en el negocio. La política de `usuarios` (ADR-0014) muestra solo al equipo activo, y CU-04 dice que lo que registró «sigue a su nombre» | Paso 5, al listar ventas |
| Dónde se guarda el plan **elegido** que todavía no se pagó. El modelo no tiene columna y la API no puede escribir `plan` | Paso 8 |
| El `request_id` lo genera la API. ADR-0017 pide usar el de API Gateway | Paso 12, al conectar AWS |
| Test de la clave JSON repetida con otra capitalización ([ADR-0024](0024-versiones-minimas-validacion.md)) | Con el primer `POST` del contrato, en el paso 2 |

### Consecuencias

- 👍 Todo el esqueleto se prueba en una compu sin cuentas externas ni variables de entorno.
- 👍 Los puntos 3 y 5 salieron de tests que fallaron: quedan cubiertos.
- 👎 Si algún día la API corre fuera de Lambda (por ejemplo, en un servidor propio), hay que revisar el punto 2: aceptaría tokens locales.
- 👎 Un viaje más a la base por request.
