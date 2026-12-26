# Plan de trabajo: quién hace qué

> Reparto acordado el 23/12/2026 entre Gabriel (aprende Go y SQL construyendo) y Claude.
> El orden sale de los [requisitos](requisitos/mvp.md#5-orden-de-construcción) (12 pasos) y del [ADR-0030](adr/0030-orden-de-arranque-y-ubicacion-contrato.md) (los 6 puntos del paso 1).

## Las dos ramas

El 24/12/2026 Gabriel pidió avanzar el MVP completo en una rama aparte. Desde entonces hay dos caminos, y **no se pisan**:

| Rama | Qué es | Para qué |
|------|--------|----------|
| `mvp` | El MVP terminado: los 24 casos de uso, la API, la app y la infraestructura escrita | Lo que se publica |
| `main-skaodj` | El esqueleto, con las tareas de Gabriel sin resolver y sus tests esperando | Aprender. **No se tocó** |

En `mvp` está hecho también lo que en el reparto le tocaba a Gabriel, porque lo demás dependía de eso. Las tareas siguen valiendo igual: se hacen en `main-skaodj`, y recién después se compara con cómo quedó en `mvp`.

**`main-skaodj` no se junta con `mvp`**: las dos crean las mismas tablas y chocarían. Queda como rama de práctica. Lo nuevo que quieras sumar al producto sale de `mvp`, y ahí las tareas siguen siendo reales. Buenas para empezar, de más fácil a más difícil:

1. Avisar cuando al plan **pago** le quedan pocos días. El de la prueba ya avisa: está en `AvisoPlan`, en `client/src/componentes/Marco.tsx`.
2. Que cada persona pueda cambiar **su nombre** en la app. Hoy quien se registra con contraseña figura con su email. El detalle: al entrar, el nombre se actualiza con el de Auth0, y no tiene que pisar el que la persona eligió.

### Cómo se junta con `main`

`mvp` ya tiene adentro lo último de `main` (la landing nueva y la política de privacidad). Se junta con un *pull request* en GitHub, de `mvp` a `main`, y no debería tener conflictos. Hacelo cuando hayas probado la app: desde `main` se puede publicar.

Al traer `main` hubo que **renumerar un ADR**: el de las páginas de la landing era el 0023, igual que el de las suscripciones. Ahora es el [0034](adr/0034-paginas-y-fuentes-propias-landing.md).

La rama `front-testing` quedó reemplazada: la app salió de ahí. Antes de borrarla, fijate si querés rescatar los acuerdos de trabajo de su `CLAUDE.md` y su bitácora, en `docs/registro/`.

---

## Para confirmar

Lo resolví por defecto para no frenar. Cada una se cambia en poco tiempo; decime cuáles.

| # | Hoy | La alternativa |
|---|-----|----------------|
| 1 | La primera importación es gratis y las demás son de Pro, todas con tope de 5.000 filas | El límite para Básico que anotaste en el vault (D-6). **Falta que me lo pases** |
| 2 | La prueba gratis se puede repetir: pedir la baja, esperar 30 días y volver a registrarse | Guardar una huella del email para impedirlo. Hay que decirlo en la política de privacidad |
| 3 | Un ajuste o una transferencia mal cargados se corrigen con otro al revés | Un botón para anularlos |
| 4 | A quien eligió un plan y no pagó no se le borran nunca los datos | Un plazo, por ejemplo 60 días desde que eligió |
| 5 | Se puede vender a $0 y comprar a $0 | Pedir confirmación, o no dejar |

### Ya confirmadas

| Decisión | Cuándo |
|----------|--------|
| Con la cuenta vencida, el dueño **no puede dar de baja a un empleado** hasta que se activa un plan. La excepción es elegir un plan donde no entran todos: ahí marca quiénes salen, y la baja corre en el momento, sin esperar el pago. Es el punto 23 del [ADR-0033](adr/0033-decisiones-al-construir-el-mvp.md) | 26/12/2026 |

## Lo que depende de vos

| Qué | Para qué | Dónde |
|-----|----------|-------|
| Cuentas de Neon, Auth0 y AWS | Publicar | [Guía para publicar](guias/publicar.md) |
| Un dominio | Los emails, y que Auth0 pida el nombre al registrarse | [Paso 4](guias/publicar.md#4-el-dominio-cuando-lo-tengas) |
| A dónde te escriben para pagar | La variable `CONTACTO` | [Paso 3.4](guias/publicar.md#34-github) |
| Términos y condiciones, y completar la política de privacidad con un abogado | Lanzar | [Pendientes de la política](negocio/politica-privacidad.md) |
| Pasar al vault un resumen: los ADR 0032 a 0034 y las guías nuevas | Desde la nube no puedo abrirlo. Hasta entonces, la memoria del proyecto está en `docs/` | [Decisiones](adr/README.md) |
| Abrir las pantallas en Safari y en un celular de verdad, e imprimir un comprobante | Yo solo pude probar en Chromium | [Guía de la app](guias/app-web.md) |

---

## El reparto original

Vale para `main-skaodj`.

**La idea**: lo de Claude consume lo de Gabriel, así cada tarea se comprueba viéndola funcionar dentro de otra parte. Claude toma lo delicado (seguridad, concurrencia, plata); Gabriel, tareas que enseñan de a poco.

### Cómo se trabaja cada tarea

1. Claude explica qué hay que hacer, qué leer y en qué archivo va.
2. Claude escribe antes un test para la parte de Gabriel, que empieza fallando.
3. La hace Gabriel. Está lista cuando el test pasa.
4. Claude la revisa y dice qué mejorar, **sin reescribirla**.

### Antes de empezar

- [ ] Go y Docker instalados, y un editor
- [ ] Repo clonado, en la rama `main-skaodj` (para el producto terminado, `mvp`)
- [ ] [A Tour of Go](https://go.dev/tour/), al menos hasta métodos e interfaces

### Paso 1: esqueleto

Cada tarea de Gabriel tiene su [guía paso a paso](guias/tareas/README.md). Lo de Claude está explicado en la [guía del esqueleto](guias/esqueleto.md).

| Punto | Claude | | Gabriel | | Qué enseña | Cómo se comprueba |
|---|---|:---:|---|:---:|---|---|
| 1 | Servidor y configuración | ✅ | [`GET /healthz`](guias/tareas/01-healthz.md) | ⬜ | Handlers y rutas | Responde en el navegador |
| 2 | Docker Compose y roles | ✅ | [Ejercicio de RLS](guias/tareas/02-ejercicio-rls.md) | ⬜ | SQL y RLS | Sin negocio elegido se ven 0 filas |
| 3 | Migraciones de `usuarios`, `negocios`, `membresias` | ✅ | [Migración de `sucursales`](guias/tareas/03-migracion-sucursales.md) | ⬜ | Tablas, claves, permisos | El test de cobertura detecta si falta RLS |
| 4 | `EnUsuario` y `EnNegocio` | ✅ | [Test: el negocio A no ve las sucursales de B](guias/tareas/04-test-aislamiento.md) | ⬜ | Tests en Go | Con una política que deja pasar todo, el test falla |
| 5 | JWT, contrato y `GET /v1/me` | ✅ | [Middleware de `request_id`](guias/tareas/05-middleware-request-id.md) | ⬜ | Middlewares | El ID aparece en los logs y en los errores |
| 6 | CI | ✅ | [Control de formato en el CI](guias/tareas/06-formato-en-ci.md) | ⬜ | GitHub Actions | Un archivo mal formateado frena el CI |

**Adelantado por Claude**, porque no necesita tablas: el estado y los límites del plan (`nucleo/planes`), la validación de los IDs del cliente (`plataforma/ids`) y el total de una venta con sus descuentos (`nucleo/ventas`).

### Pasos 2 a 7

| Paso | Gabriel | Claude, usando lo de Gabriel | Hecho |
|---|---|---|:---:|
| 2 | Listar, crear y renombrar sucursales | Alta de negocio, invitaciones (se hacen a una sucursal), archivar sucursales y límites del plan | ⬜ |
| 3 | CRUD de categorías, después productos | Variantes, precios por sucursal y carga CSV | ⬜ |
| 4 | CRUD de proveedores, después ajustes de stock | Movimientos de stock, compras y su anulación | ⬜ |
| 5 | Listado y detalle de ventas, sin costos | Registrar y anular ventas, con los productos cargados | ⬜ |
| 6 | Crear, activar y archivar promociones | Validar y aplicar promociones (el cálculo ya está) y devoluciones | ⬜ |
| 7 | Gastos y sus categorías | Dashboard (resta los gastos) y reporte del día | ⬜ |

El primer CRUD es el de sucursales. Los siguientes repiten el patrón, cada vez con menos ayuda. "Borrar" siempre es archivar o anular (RN-01): la API no tiene `DELETE`.

La guía de cada tarea se escribe al empezar su paso, junto con el test. Los pasos 8 a 12 se reparten al llegar.
