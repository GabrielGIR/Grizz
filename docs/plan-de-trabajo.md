# Plan de trabajo: quién hace qué

> Reparto acordado el 23/12/2026 entre Gabriel (aprende Go y SQL construyendo) y Claude.
> El orden sale de los [requisitos](requisitos/mvp.md#5-orden-de-construcción) (12 pasos) y del [ADR-0030](adr/0030-orden-de-arranque-y-ubicacion-contrato.md) (los 6 puntos del paso 1).

**La idea**: lo de Claude consume lo de Gabriel, así cada tarea se comprueba viéndola funcionar dentro de otra parte. Claude toma lo delicado (seguridad, concurrencia, plata); Gabriel, tareas que enseñan de a poco.

## Cómo se trabaja cada tarea

1. Claude explica qué hay que hacer, qué leer y en qué archivo va.
2. Claude escribe antes un test para la parte de Gabriel, que empieza fallando.
3. La hace Gabriel. Está lista cuando el test pasa.
4. Claude la revisa y dice qué mejorar, **sin reescribirla**.

## Antes de empezar

- [ ] Go y Docker instalados, y un editor
- [ ] Repo clonado, en la rama `main-skaodj`
- [ ] [A Tour of Go](https://go.dev/tour/), al menos hasta métodos e interfaces

## Paso 1: esqueleto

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

## Pasos 2 a 7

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
