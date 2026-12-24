# Guía: levantar Grizz en tu compu

> Todo corre en tu máquina, sin cuentas y sin configurar nada. Lo que toques acá no afecta a nadie.
> Los comandos son los mismos que corre el CI. Donde PowerShell cambia, está aclarado.

---

## 1. Qué hace falta

| Qué | Para qué | Cómo sé si está |
|-----|----------|-----------------|
| [Docker Desktop](https://www.docker.com/products/docker-desktop/), abierto | La base de datos | `docker version` |
| [Go](https://go.dev/dl/) 1.26 | La API. Si tu Go es más viejo, baja solo el que falta | `go version` |
| [Node](https://nodejs.org/) 24 | La app | `node --version` |

## 2. Levantar todo

Desde la carpeta del repo, en la rama `mvp`:

```bash
docker compose up -d --wait          # la base
cd api
go run ./cmd/grizz-admin migrar      # crea las tablas
go run ./cmd/api                     # la API, en http://localhost:8080. Queda ocupando esta terminal
```

En **otra** terminal, cargá el comercio de ejemplo. Una sola vez:

```bash
cd api
go run ./cmd/demo                    # cinco meses de ventas, compras y gastos inventados
```

Y en una **tercera**, la app:

```bash
cd client
npm install                          # la primera vez, y cuando cambien las dependencias
npm run dev                          # http://localhost:5174
```

**Los días siguientes** alcanza con `docker compose up -d --wait`, `go run ./cmd/api` y `npm run dev`. Si trajiste cambios con `git pull`, corré también `migrar`: si no falta nada, no hace nada.

## 3. Entrar

No hay contraseñas: en tu compu alcanza con un email.

| Email | Quién es | Para ver |
|-------|----------|----------|
| `marta@lacurva.test` | Dueña | Todo: ganancia, costos, equipo y plan |
| `nahuel@lacurva.test` | Encargado de Norte | Stock, compras y promociones de su sucursal. Sin costos |
| `luz@lacurva.test` | Empleada del Centro | Vender y mirar |
| Cualquier otro | Alguien nuevo | Crear un negocio de cero |

Para ver dos personas a la vez, abrí una en una ventana de incógnito.

## 4. Un recorrido para comprobar que anda

Diez minutos, y pasás por casi todo:

1. **Marta**: mirá Inicio. Fijate en «sin inflación» y en dólares.
2. En **Vender**, cobrá un producto pagando una parte en efectivo y el resto con otro medio. Abrí el comprobante.
3. En **Stock**, buscá ese producto y mirá sus movimientos: tu venta es la última.
4. Volvé a esa venta y registrá una **devolución** de una unidad. El stock sube.
5. En **Compras**, cargá una a un costo más alto. El costo promedio del producto cambia.
6. En **Equipo**, invitá a alguien. Abrí el link en una ventana de incógnito y entrá con un email nuevo.
7. **Luz**: comprobá que no ve Inicio, ni costos, ni el botón de anular.
8. Con Marta, en **Negocio y plan**, elegí un plan. Después hacé de administrador:

```bash
cd api
go run ./cmd/grizz-admin pendientes                                  # quién eligió un plan, con el ID del negocio
go run ./cmd/grizz-admin activar-plan EL_ID pro 2027-12-31           # como si hubiera pagado
go run ./cmd/grizz-admin estado EL_ID
```

El dólar y la inflación de la demo son inventados. Para traer los reales (acá sí hace falta internet): `go run ./cmd/datos-externos`.

## 5. Correr las pruebas

| Qué prueba | Dónde | Comando |
|------------|-------|---------|
| La API completa, contra un Postgres de verdad que se crea y se borra solo | `api/` | `go test ./...` |
| Lo mismo, buscando errores de concurrencia. Es lo que corre el CI | `api/` | `go test -race ./...` |
| Un solo test | `api/` | `go test ./internal/nucleo/ventas -run TestCobrar -v` |
| La app en un navegador de verdad, con cada rol | `client/` | `npm run build && npm run verificar` |
| Solo una parte de la app | `client/` | `npm run verificar -- vender stock` |
| El ingreso con un Auth0 simulado | `client/` | `npm run verificar:auth0` |

Las dos últimas del navegador:

- Necesitan la API andando con el comercio de ejemplo, y la primera vez, `npx playwright install chromium`.
- **Escriben en tu base**: venden, compran e invitan. Después conviene empezar de cero (punto 6).
- Dejan capturas en `client/pruebas/capturas/`.

`-race` necesita un compilador de C, que Windows no trae. Si te da error, dejáselo al CI y usá `go test ./...`.

¿Sin Docker? Los tests aceptan otro Postgres 17, vacío, en la variable `GRIZZ_PRUEBAS_PG`. Tiene que tener los roles de `infra/local/01-preparar.sh`.

## 6. Empezar de cero

```bash
docker compose down -v               # borra la base local, con todo lo que cargaste
docker compose up -d --wait
cd api && go run ./cmd/grizz-admin migrar
```

Levantá la API y volvé a cargar la demo. Hacelo también si pasaron unos meses: las fechas de la demo se calculan el día que la cargás.

## 7. Cambiar algo

| Si tocás | Corré | Por qué |
|----------|-------|---------|
| `api/openapi.yaml` | `go generate ./...` en `api/` y `npm run api` en `client/` | De ahí salen los tipos de los dos lados. Si te olvidás, el CI falla |
| Un `consultas.sql` | `go generate ./...` en `api/` | sqlc escribe la función de Go |
| Código de Go | `gofmt -w .` y reiniciar la API | No se recarga sola |
| Código de la app | Nada | Vite lo muestra al guardar |
| Una tabla | Un archivo **nuevo** en `api/migraciones/`, y `migrar` | Una migración que ya corrió en otra compu no se edita: ahí no volvería a correr |

## 8. Si algo no anda

| Qué ves | Qué es | Qué hacer |
|---------|--------|-----------|
| `connection refused` en el puerto 5433 | La base está apagada | Abrí Docker Desktop y `docker compose up -d --wait` |
| `relation "..." does not exist` | Faltan las tablas | `go run ./cmd/grizz-admin migrar` |
| La app dice que no se pudo conectar | La API está apagada | Mirá la terminal de `go run ./cmd/api` |
| `address already in use` en el 8080 | Hay otra API andando | Cerrala, o usá otro puerto (abajo) |
| Entraste, y de golpe pide entrar otra vez | El ingreso local dura 12 horas, o se borró `api/.local/` | Entrá de nuevo |
| «Algo falló de nuestro lado», con un código | Un error de la API que nadie previó | Buscá ese código en la terminal de la API: ahí está el motivo completo |

Para usar otro puerto, la app tiene que saberlo:

```powershell
# PowerShell
$env:PUERTO = "9000"; go run ./cmd/api
$env:API_LOCAL = "http://localhost:9000"; npm run dev
```

```bash
# bash
PUERTO=9000 go run ./cmd/api
API_LOCAL=http://localhost:9000 npm run dev
```

Para probar la API sin la app:

```powershell
$t = go run ./cmd/token-local -email marta@lacurva.test -nombre Marta
curl.exe -H "Authorization: Bearer $t" http://localhost:8080/v1/me
```

Para mirar la base por dentro: `docker compose exec base psql -U app_migraciones grizz`. Ese rol ve los datos de todos los negocios. Con `-U app_api` ves lo que ve la API: nada, hasta decir de qué negocio.

## 9. Para seguir

- Cómo está hecha la API: [guía del esqueleto](esqueleto.md).
- Cómo está hecha la app: [guía de la app](app-web.md).
- Ponerlo en internet: [guía para publicar](publicar.md).
