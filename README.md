# Grizz

SaaS de análisis para comercios de Argentina: con lo que el negocio ya registra (stock, compras, ventas, gastos), calcula la ganancia real del mes, el margen por producto y cuánto se comió la inflación.

> "Grizz no reemplaza tu facturador, te dice cuánto ganás."

## Estado

| Parte | Carpeta | Estado |
|-------|---------|--------|
| API (Go + `net/http`, Postgres) | [`api/`](api/) | Los 24 casos de uso del MVP |
| App web (React + Vite) | [`client/`](client/) | Todas las pantallas del MVP |
| Landing (React + Vite, prerenderizada) | [`landing/`](landing/) | Lista |
| Infraestructura (Terraform, GitHub Actions) | [`infra/`](infra/) | Escrita. Falta aplicarla con las cuentas de verdad |
| Documentación | [`docs/`](docs/) | Al día |

## Verlo andando

Con Docker, Go y Node, sin crear ninguna cuenta: [guía de desarrollo local](docs/guias/desarrollo-local.md). Trae un comercio de ejemplo con cinco meses de ventas.

## Por dónde empezar

| Quiero | Leer |
|--------|------|
| Saber qué hace | [Requisitos del MVP](docs/requisitos/mvp.md) |
| Saber cómo está diseñado | [Diseño del sistema](docs/arquitectura/diseno-del-sistema.md) |
| Entender el código de la API | [Guía de la API](docs/guias/esqueleto.md) |
| Entender el código de la app | [Guía de la app](docs/guias/app-web.md) |
| Ponerlo en internet | [Guía para publicar](docs/guias/publicar.md) |
| Saber por qué se decidió algo | [Decisiones (ADR)](docs/adr/README.md) |
| Saber quién hace qué, y qué falta confirmar | [Plan de trabajo](docs/plan-de-trabajo.md) |
| Conocer el producto y la marca | [PRODUCT.md](PRODUCT.md) |
