# Grizz

SaaS de análisis para comercios de Argentina: con lo que el negocio ya registra (stock, compras, ventas, gastos), calcula la ganancia real del mes, el margen por producto y cuánto se comió la inflación.

> "Grizz no reemplaza tu facturador, te dice cuánto ganás."

## Estado

| Parte | Carpeta | Estado |
|-------|---------|--------|
| Documentación (requisitos, arquitectura, ADRs, guías) | [`docs/`](docs/) | Lista |
| Landing (React + Vite, prerenderizada) | [`landing/`](landing/) | Lista |
| API (Go + `net/http`, Postgres/Neon) | [`api/`](api/) | En construcción |
| App web (React + Vite) | `client/` | Sin empezar |
| Infraestructura | [`infra/`](infra/) | Roles de la base y Postgres local; Terraform y AWS, sin empezar |

## Por dónde empezar

- Qué hace el MVP: [docs/requisitos/mvp.md](docs/requisitos/mvp.md)
- Cómo está diseñado: [docs/arquitectura/diseno-del-sistema.md](docs/arquitectura/diseno-del-sistema.md)
- Quién hace qué, y en qué orden: [docs/plan-de-trabajo.md](docs/plan-de-trabajo.md)
- Cómo funciona el código de la API: [docs/guias/esqueleto.md](docs/guias/esqueleto.md)
- Por qué se decidió cada cosa: [docs/adr/](docs/adr/README.md)
- Producto, usuarios y marca: [PRODUCT.md](PRODUCT.md)
