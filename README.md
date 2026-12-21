# Grizz

SaaS de análisis para comercios de Argentina: con lo que el negocio ya registra (stock, compras, ventas, gastos), calcula la ganancia real del mes, el margen por producto y cuánto se comió la inflación.

> "Grizz no reemplaza tu facturador, te dice cuánto ganás."

## Estado

| Parte | Carpeta | Estado |
|-------|---------|--------|
| Documentación (requisitos, arquitectura, ADRs, guías) | [`docs/`](docs/) | Lista |
| Landing (React + Vite, prerenderizada) | [`landing/`](landing/) | Lista |
| API (Go + `net/http`, Postgres/Neon) | `api/` | Sin empezar |
| Contrato de la API (OpenAPI) | [`openapi.yaml`](openapi.yaml) | Marco, dashboard y venta |
| App web (React + Vite) | [`client/`](client/) | Marco, dashboard y venta, con API simulada ([ADR-0024](docs/adr/0024-app-con-api-simulada.md)) |
| Infraestructura (Terraform, AWS) | `infra/` | Sin empezar |

## Por dónde empezar

- Qué hace el MVP: [docs/requisitos/mvp.md](docs/requisitos/mvp.md)
- Cómo está diseñado: [docs/arquitectura/diseno-del-sistema.md](docs/arquitectura/diseno-del-sistema.md)
- Por qué se decidió cada cosa: [docs/adr/](docs/adr/README.md)
- Producto, usuarios y marca: [PRODUCT.md](PRODUCT.md)
