# API de Grizz

Los comandos se corren desde esta carpeta (`api/`). Hacen falta Go y Docker.

## Levantarla

```bash
docker compose up -d --wait       # Postgres local
go run ./cmd/grizz-admin migrar   # crea las tablas
go run ./cmd/api                  # http://localhost:8080
```

No hay que configurar nada. Para probar `/v1/me` desde otra terminal, en PowerShell:

```powershell
$t = go run ./cmd/token-local
curl.exe -H "Authorization: Bearer $t" http://localhost:8080/v1/me
```

`token-local -email ana@ejemplo.com -nombre Ana` da un token de otra persona.

## Comandos

| Para | Comando |
|------|---------|
| Correr todos los tests (con Docker abierto) | `go test ./...` |
| Correr los obligatorios, sin las tareas pendientes | `go test -skip "^TestTarea" ./...` |
| Traer las cotizaciones del dólar y el IPC a la base local | `go run ./cmd/datos-externos` |
| Dar formato al código | `gofmt -w .` |
| Regenerar, después de tocar `openapi.yaml` o un `.sql` | `go generate ./...` (la primera vez tarda unos minutos) |
| Ver las tareas del administrador (planes, avisos y borrado) | `go run ./cmd/grizz-admin` |
| Borrar la base local y empezar de cero | `docker compose down -v` |

## Variables de entorno

En una compu son todas opcionales. En AWS, las tres primeras son obligatorias.

| Variable | Qué es | Por defecto |
|----------|--------|-------------|
| `BASE_DATOS_URL` | Conexión con el rol `app_api` | La base local |
| `AUTH0_DOMINIO` | Por ejemplo `grizz.us.auth0.com`, sin `https://` | Vacía: acepta los tokens de `token-local` |
| `AUTH0_AUDIENCIA` | El identificador de la API en Auth0. Va junto con la anterior | Vacía |
| `PUERTO` | Dónde escucha la API | `8080` |
| `BASE_DATOS_ADMIN_URL` | Conexión de `app_migraciones`, para `grizz-admin` | La base local |
| `SMTP_SERVIDOR` | Con qué servidor manda emails `grizz-admin avisar`: `host:puerto`, el 587 en SES | Vacía: no manda nada |
| `SMTP_USUARIO`, `SMTP_CLAVE` | Las credenciales SMTP de SES. Van juntas | Vacías |
| `EMAIL_REMITENTE` | Quién firma los emails, por ejemplo `Grizz <no-responder@dominio>`. Obligatoria con `SMTP_SERVIDOR` | Vacía |

## Para seguir

- Cómo funciona y por qué: [guía del esqueleto](../docs/guias/esqueleto.md).
- Quién hace qué: [plan de trabajo](../docs/plan-de-trabajo.md) y [guías de tareas](../docs/guias/tareas/README.md).
