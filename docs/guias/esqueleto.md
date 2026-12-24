# Guía de estudio: cómo funciona el esqueleto de la API

> Qué hay en `api/`, cómo se conecta y por qué se hizo así. Pensada para leerla **con el código abierto al lado**.
> Para levantarla: [desarrollo local](desarrollo-local.md). Tus tareas: [guías de tareas](tareas/README.md).
> Las secciones 1 a 4 explican la base, que es la misma en `main-skaodj` y en `mvp`. La 5 recorre lo que se agregó en `mvp`.

---

## 1. El viaje de un request

Seguí `GET /v1/me` por estos archivos, en orden. Es la mejor forma de entender el proyecto.

| # | Dónde | Qué pasa |
|---|-------|----------|
| 1 | `cmd/api/main.go` | Lee la configuración, prepara la base y los tokens, y arranca el servidor. Solo conecta piezas |
| 2 | `plataforma/servidor/servidor.go` | Recibe el request. Lo que empieza con `/v1/` va a la API; el resto, a `rutas.go` |
| 3 | `plataforma/web/` | Los middlewares de todos los requests: ID, log, recuperarse de un panic, límite de 1 MB |
| 4 | `plataforma/auth/auth.go` | ¿El token es válido? Si no, `401`. Si sí, deja en el contexto **quién** es |
| 5 | `api/api.go` | ¿El request cumple `openapi.yaml`? Si no, `400` |
| 6 | `contrato/contrato.gen.go` | Código generado: elige el handler según la ruta y arma los tipos |
| 7 | `nucleo/usuarios/usuarios.go` | El handler. Pide una transacción a la base y arma la respuesta |
| 8 | `plataforma/db/db.go` | Abre la transacción, le dice a Postgres quién pregunta, y recién ahí corre la consulta |

(Las rutas de la tabla son desde `api/internal/`, salvo la primera.)

La respuesta vuelve por el mismo camino, al revés. Por eso el log se escribe al final aunque su middleware esté casi al principio.

**Cada paso puede cortar.** Si el token es inválido, no se llega a la validación ni a la base. Primero va lo barato y lo que protege; al final, lo caro.

---

## 2. Las carpetas

```
internal/
  plataforma/       lo técnico: serviría para cualquier otro proyecto
  nucleo/           lo que tiene cualquier negocio: equipo, ventas, gastos, análisis
  modulos/          lo propio de un rubro. Hoy, inventario: productos, stock y compras
  exportacion/      el .zip con todos los datos de un negocio
  administracion/   lo que hace grizz-admin
  contrato/         generado desde openapi.yaml, no se edita
  api/              junta todo lo de /v1
```

**La regla**: `plataforma` no puede importar `nucleo`, y `nucleo` no puede importar `modulos`. Si pudieran, un cambio en ventas podría romper la conexión a la base, y no se podría sumar una peluquería sin arrastrar el stock. No depende de acordarse: lo controla `depguard` en el CI.

---

## 3. Decisiones y por qué

### 3.1 Los errores: uno para la persona, otro para vos

Hay dos clases:

- **Esperables**: «no tenés acceso», «no hay stock». Se crean con `problema.Nuevo(estado, codigo, detalle)` y le llegan al cliente tal cual.
- **Internos**: se cayó la base, hay un bug. El cliente recibe un `500` genérico y el error completo va al log.

`web.EscribirError` decide cuál es cuál, en un solo lugar. **Lo que no conoce lo trata como interno**: si te olvidás de clasificar un error, el cliente ve un mensaje genérico, nunca un detalle de la base.

El `codigo` es para el programa y no cambia; el `detail` es para la persona y se puede reescribir. Así, corregir una frase no rompe el front.

### 3.2 No se puede consultar la base sin pasar por RLS

En `db.go`, `pool` empieza con minúscula. En Go eso significa que **ningún otro paquete puede usarlo**. Las únicas puertas son:

| Función | Cuándo | Qué deja ver RLS |
|---------|--------|------------------|
| `EnUsuario` | Antes de elegir negocio (`/v1/me`, crear un negocio) | Solo lo propio |
| `EnNegocio` | Todo lo demás | Solo ese negocio, y solo si trabaja ahí |

Reciben una función y la corren **dentro de una transacción**:

```go
err := bd.EnNegocio(ctx, quien, negocioID, func(tx pgx.Tx, m db.Membresia) error {
	// acá tx solo ve los datos de negocioID, y m trae el rol y la sucursal
	return nil // nil guarda todo; un error deshace todo
})
```

¿Por qué una función y no devolver la transacción? Porque así nadie se puede olvidar de cerrarla ni de fijar el contexto.

### 3.3 Dos barreras, no una

La consulta filtra por `negocio_id` **y además** RLS filtra. Parece repetido, pero cada una cubre el error de la otra: si te olvidás del `WHERE`, está RLS; y hay un caso donde RLS deja ver de más a propósito (tus membresías en otros negocios), y ahí te cuida el `WHERE`.

Lo mismo con los permisos: la API **no puede** escribir `negocios.plan`, aunque el código lo intente. Postgres le responde `permission denied`.

### 3.4 Las políticas no usan `negocio_id = ...` a secas

```sql
negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid
```

Si nadie fijó el negocio, la expresión da `NULL`, y comparar con `NULL` nunca es verdadero: **no se ve nada**. Un olvido deja la pantalla vacía, no muestra datos ajenos. A eso se le dice *fallar cerrado*. El detalle está en la [guía de RLS](rls.md).

### 3.5 El token: fijar el algoritmo

`auth.go` acepta solo `RS256`. El token trae escrito con qué algoritmo se firmó, y una API que le cree se puede engañar: con `none` (sin firma) o firmando con la clave **pública**, que es pública. Los tests de `auth_test.go` prueban los dos ataques.

En tu compu no hay Auth0: `cmd/token-local` firma tokens con una clave que se crea sola en `api/.local/`. La API los acepta solo si no está en AWS.

### 3.6 Contrato primero

Se escribe `openapi.yaml` y de ahí sale el código. Si el contrato dice que existe una operación y falta su handler, **no compila**. Agregar un endpoint es:

1. Escribirlo en `openapi.yaml`.
2. `go generate ./...`
3. Compilar: el error te dice qué método falta escribir.

Con las consultas es igual: se escribe SQL en `consultas.sql`, y sqlc genera una función de Go con los tipos correctos. Si la columna no existe, falla al generar y no en producción.

Los archivos generados **se commitean**, para que el repo compile sin instalar nada. El CI los vuelve a generar y falla si no coinciden.

### 3.7 El log sale en una sola línea

Un request escribe **una** línea, con todo lo que se supo de él. El problema: el log se escribe afuera, pero el usuario y el negocio se conocen adentro. `peticion.Anotar` resuelve eso: el middleware deja un lugar donde anotar y los de adentro van completando.

Se registra el patrón `/v1/ventas/{id}` y no la URL, para poder agrupar. Nunca el cuerpo ni el token.

### 3.8 Tests con un Postgres de verdad

Una base simulada no tiene RLS, ni permisos, ni bloqueos: justo lo que hay que probar. `dbtest.Nueva(t)` levanta un Postgres 17 en Docker con **los mismos** roles y migraciones que el real. Donde no hay Docker, usa el que diga `GRIZZ_PRUEBAS_PG`.

Te da dos conexiones, y elegir bien es lo más importante:

| | Rol | Para qué |
|---|-----|----------|
| `base.Admin` | `app_migraciones`, saltea RLS | Preparar datos y mirar qué quedó |
| `base.API` y `db.Abrir(base.URL)` | `app_api`, con RLS | Probar qué se puede y qué no |

Un test de aislamiento hecho con `Admin` no sirve: ve todo siempre.

`esquema_test.go` revisa **todas** las tablas, también las que todavía no existen: que tengan RLS, que la API no pueda borrar y que las claves foráneas incluyan `negocio_id`. Una tabla nueva mal hecha lo hace fallar, aunque nadie le escriba un test.

### 3.9 Reglas de negocio que no tocan la base

`planes`, `ventas/total.go` e `ids` reciben datos y devuelven un resultado, sin base ni HTTP. Por eso se pudieron escribir antes que las tablas, y sus tests corren en milisegundos: uno prueba 3.000 ventas al azar.

Siempre que puedas, separá **la cuenta** de **ir a buscar los datos**. La cuenta queda fácil de probar.

Fijate que reciben `ahora` como parámetro en lugar de llamar a `time.Now()`. Así un test puede preguntar qué pasa el día 180 sin esperar 180 días.

En `ventas`, una línea tiene **un** campo `Descuento`, no una lista. La regla «un solo descuento por línea» no hace falta controlarla: no hay forma de escribir dos.

---

## 4. Lo que me equivoqué, y qué test lo encontró

Sirve para ver para qué están los tests:

| Error | Cómo apareció |
|-------|---------------|
| Supuse que pgx siempre detecta una conexión cortada. Solo lo hace si pasó más de un segundo | Un test corta la conexión a propósito y pide de nuevo |
| Dos requests simultáneos de una persona nueva podían responder «ya tenés cuenta» | Un test manda 8 juntos. Fallaba **a veces**: repetirlo 60 veces mostró que era un error real y no un test caprichoso |
| Un test probaba su propio SQL y no el código de verdad: no podía fallar | Me di cuenta al preparar errores a propósito, para ver si algún test se quejaba |

De ahí salen dos costumbres: si un test falla a veces, **no lo ignores**; y antes de confiar en un test, **hacelo fallar**.

---

## 5. Lo que se agregó en `mvp`

### 5.1 Por dónde leerlo

De lo más simple a lo más difícil. Cada uno usa lo del anterior:

| # | Qué abrir | Qué muestra |
|---|-----------|-------------|
| 1 | `modulos/inventario/etiquetas.go` | El CRUD más chico: listar, crear, renombrar y archivar categorías y proveedores |
| 2 | `nucleo/negocios/sucursales.go` | Un CRUD con reglas: el límite del plan, y qué impide archivar |
| 3 | `nucleo/acceso/` | Cómo se pregunta «¿esta persona puede?» en una línea |
| 4 | `modulos/inventario/compras.go` | Varias tablas en una transacción, y el costo promedio |
| 5 | `nucleo/ventas/ventas.go` | Todo junto: precios, promociones, pagos, stock y reintentos |

### 5.2 Un caso de uso tiene siempre la misma forma

1. **¿Puede?** El rol, la sucursal y el plan. Si no, `403` o `402`.
2. **Bloquear** lo que va a cambiar, siempre en el mismo orden: negocio → sucursal → producto → stock.
3. **Mirar** el estado, ahora que nadie lo puede tocar.
4. **Escribir**, y armar la respuesta.

El orden del 2 y el 3 no es un detalle. Si primero mirás y después bloqueás, entre las dos cosas otro pudo vender la última unidad.

### 5.3 Cómo se crea algo sin duplicarlo

Una venta, una compra o un gasto llevan un ID que genera la app. `acceso.CrearDocumento` hace lo repetido: busca si ese ID ya está, y si está devuelve lo registrado en lugar de crear otro. Si no, valida el ID y lo crea con una huella del pedido. Con el mismo ID y **otro** contenido, lo rechaza.

### 5.4 Los tests que más encontraron

| Test | Qué hace |
|------|----------|
| `api/matriz_test.go` | Llama a **todos** los endpoints con cada rol. Si agregás uno y no lo ponés en la tabla, falla |
| Los que terminan en `ALaVez` o dicen `Mientras` | Hacen competir operaciones de verdad: vender dos veces la última unidad, archivar un producto mientras entra una compra. Todos juntos: `go test -run "ALaVez\|Mientras" ./...` |
| `api/reintentos_test.go` | Manda lo mismo dos veces, incluso a la vez |
| `infra/sql/controles.sql` | No es de Go: controla que todos los números de la base cierren. Corre después de usar la app en el navegador, y al restaurar un backup |

### 5.5 Agregar un endpoint

1. Escribirlo en `openapi.yaml` y correr `go generate ./...`.
2. Compilar: el error dice qué método falta.
3. El SQL en `consultas.sql`, y `go generate` de nuevo.
4. El método, con la forma de 5.2.
5. Una fila en la tabla de `matriz_test.go`: quién puede y quién no.
6. Sus tests, y `npm run api` en `client/` para que la app lo vea.

Qué se decidió en el camino y por qué: [ADR-0031](../adr/0031-decisiones-del-esqueleto.md) y [ADR-0033](../adr/0033-decisiones-al-construir-el-mvp.md).

---

## 6. Para leer

- [Go by Example](https://gobyexample.com/): ejemplos cortos de cada cosa del lenguaje.
- [Errors are values](https://go.dev/blog/errors-are-values) y [Working with Errors](https://go.dev/blog/go1.13-errors): por qué hay tantos `if err != nil`, y qué hacen `%w`, `errors.Is` y `errors.As`.
- [Contexts and structs](https://go.dev/blog/context-and-structs): qué es ese `ctx` que aparece en todos lados.
- [sqlc](https://docs.sqlc.dev/), [goose](https://pressly.github.io/goose/) y [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) (formato de errores).
