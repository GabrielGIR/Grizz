# API de Grizz

Los comandos se corren desde esta carpeta (`api/`). Hacen falta Go y Docker.

## Levantarla

```bash
docker compose up -d --wait       # Postgres local
go run ./cmd/grizz-admin migrar   # crea las tablas
go run ./cmd/api                  # http://localhost:8080
go run ./cmd/demo                 # en otra terminal: carga un comercio de ejemplo
```

No hay que configurar nada. El recorrido completo, con la app, está en la [guía de desarrollo local](../docs/guias/desarrollo-local.md).

Para probar un endpoint sin la app, en PowerShell:

```powershell
$t = go run ./cmd/token-local -email marta@lacurva.test -nombre Marta
curl.exe -H "Authorization: Bearer $t" http://localhost:8080/v1/me
```

## Comandos

| Para | Comando |
|------|---------|
| Correr todos los tests (con Docker abierto) | `go test ./...` |
| Traer las cotizaciones del dólar y el IPC a la base local | `go run ./cmd/datos-externos` |
| Dar formato al código | `gofmt -w .` |
| Regenerar, después de tocar `openapi.yaml` o un `.sql` | `go generate ./...` (la primera vez tarda unos minutos) |
| Borrar la base local y empezar de cero | `docker compose down -v` |

## El administrador

`grizz-admin` hace lo que la API no puede, a propósito: se conecta como dueño de las tablas y ve todos los negocios.

| Tarea | Qué hace |
|-------|----------|
| `migrar` | Aplica las migraciones que faltan |
| `pendientes` | Lista los planes que los dueños eligieron y falta cobrar |
| `estado ID` | El plan, los plazos y el uso de un negocio |
| `activar-plan ID PLAN VENCE [-sucursales N]` | Registra un pago |
| `exportar ID ARCHIVO.zip` | Todos los datos de un negocio, sin el límite de la app |
| `avisar` | Manda un email a quien está por perder su cuenta |
| `purgar [-confirmar] [-cuentas ARCHIVO]` | Muestra qué negocios cumplieron su plazo. Con `-confirmar`, los borra **para siempre** |

## Variables de entorno

En una compu son todas opcionales. En AWS, las tres primeras son obligatorias; `BASE_DATOS_URL` puede venir de SSM.

| Variable | Qué es | Por defecto |
|----------|--------|-------------|
| `BASE_DATOS_URL` | Conexión con el rol `app_api` | La base local |
| `AUTH0_DOMINIO` | Por ejemplo `grizz.us.auth0.com`, sin `https://` | Vacía: acepta los tokens de `token-local` |
| `AUTH0_AUDIENCIA` | El identificador de la API en Auth0. Va junto con la anterior | Vacía |
| `PUERTO` | Dónde escucha la API | `8080` |
| `BASE_DATOS_URL_SSM` | El nombre del parámetro de SSM que tiene la conexión, en lugar de la conexión. Se lee al arrancar | Vacía |
| `BASE_DATOS_ADMIN_URL` | Conexión de `app_migraciones`, para `grizz-admin` | La base local |
| `GRIZZ_PRUEBAS_PG` | Un Postgres 17 ya preparado para los tests, donde no hay Docker | Vacía: lo levantan con Docker |
| `SMTP_SERVIDOR` | Con qué servidor manda emails `grizz-admin avisar`: `host:puerto`, el 587 en SES | Vacía: no manda nada |
| `SMTP_USUARIO`, `SMTP_CLAVE` | Las credenciales SMTP de SES. Van juntas | Vacías |
| `EMAIL_REMITENTE` | Quién firma los emails, por ejemplo `Grizz <no-responder@dominio>`. Obligatoria con `SMTP_SERVIDOR` | Vacía |

## Para seguir

- Cómo funciona y por qué: [guía de la API](../docs/guias/esqueleto.md).
- Ponerla en internet: [guía para publicar](../docs/guias/publicar.md).
- Quién hace qué: [plan de trabajo](../docs/plan-de-trabajo.md) y [guías de tareas](../docs/guias/tareas/README.md).
