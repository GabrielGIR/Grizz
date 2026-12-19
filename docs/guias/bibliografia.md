# Bibliografía para repasar los requisitos y la arquitectura

Material para estudiar lo que está decidido en [requisitos/mvp](../requisitos/mvp.md), los [ADR](../adr/README.md) y el [diseño del sistema](../arquitectura/diseno-del-sistema.md).
Va ordenado por tema. Dentro de cada tema, lo primero es lo que conviene leer o ver primero.
Revisé los enlaces el 2026-12-16 y todos funcionaban.

**Tipos:** 📘 libro · 📄 documentación oficial · ✍️ artículo o blog · 🎥 video

## 1. Requisitos: casos de uso y reglas de negocio

Es el formato de `mvp.md`: actores, permisos, RN-xx y CU-xx.

- 📘 *Writing Effective Use Cases*, de Alistair Cockburn. Es la referencia del formato de casos de uso que usan los CU.
- 📘 *Software Requirements Essentials*, de Karl Wiegers y Candase Hokanson. Es corto y práctico; repasá el capítulo de reglas de negocio.
- 📘 *Learning Domain-Driven Design*, de Vlad Khononov. Te ayuda a separar el dominio (ventas, stock, compras) del resto.

## 2. Decisiones de arquitectura (ADR)

- ✍️ [Documenting Architecture Decisions](https://cognitect.com/blog/2011/11/15/documenting-architecture-decisions), de Michael Nygard. Es el artículo que originó los ADR.
- 📄 [adr.github.io](https://adr.github.io/): plantillas y prácticas para escribir ADR.
- 📘 *Fundamentals of Software Architecture*, de Mark Richards y Neal Ford. Explica los trade-offs, las características de arquitectura y los estilos.

## 3. SaaS multi-tenant y Row Level Security

Cubre los ADR de RLS y roles (0014) y la guía [rls](rls.md).

- 📄 [PostgreSQL: Row Security Policies](https://www.postgresql.org/docs/current/ddl-rowsecurity.html)
- 📄 [PostgreSQL: funciones de administración](https://www.postgresql.org/docs/current/functions-admin.html). Ahí está `set_config(..., true)`, que deja la variable con alcance de la transacción.
- 📘 *Building Multi-Tenant SaaS Architectures*, de Tod Golding (O'Reilly). Cubre aislamiento de tenants, planes y onboarding.
- 📄 [AWS SaaS Lens](https://docs.aws.amazon.com/wellarchitected/latest/saas-lens/saas-lens.html)
- 📄 [Neon: connection pooling](https://neon.com/docs/connect/connection-pooling). Explica por qué el contexto del tenant va con alcance de la transacción y no de la sesión.

## 4. Base de datos, concurrencia y consistencia

Cubre la anulación de compras, la escritura concurrente de stock (ADR-0013) y el costo promedio.

- 📘 *Designing Data-Intensive Applications*, de Martin Kleppmann ([dataintensive.net](https://dataintensive.net/)). Leé el capítulo de transacciones como mínimo.
- 📄 [PostgreSQL: niveles de aislamiento](https://www.postgresql.org/docs/current/transaction-iso.html) y [locks explícitos](https://www.postgresql.org/docs/current/explicit-locking.html) (`SELECT ... FOR UPDATE`).
- 🎥 [Hussein Nasser](https://www.youtube.com/@hnasr): videos cortos sobre bases de datos, transacciones, locks y pooling.
- 🎥 [Distributed Systems](https://www.youtube.com/playlist?list=PLeKd45zvjcDFUEv_ohr_HdUFe97RItdiB), de Martin Kleppmann (Cambridge). Sirve para entender idempotencia y reintentos.
- 📘 *The Art of PostgreSQL*, de Dimitri Fontaine. Enseña SQL bien escrito, que es lo que después genera sqlc.

## 5. Go en el backend

- 📘 *Let's Go* y *Let's Go Further*, de Alex Edwards ([sitio](https://lets-go.alexedwards.net/)). Arman una API con net/http sin framework, como el proyecto.
- 📄 [Effective Go](https://go.dev/doc/effective_go)
- 📄 [Routing enhancements (Go 1.22)](https://go.dev/blog/routing-enhancements): el router de `net/http` que usamos.
- 📄 [sqlc](https://docs.sqlc.dev/en/latest/) y [goose](https://pressly.github.io/goose/).
- 🎥 [Gopher Academy](https://www.youtube.com/@GopherAcademy): charlas de GopherCon.

## 6. Convenciones de API

Cubre la API spec-first, la idempotencia, los decimales y los errores (ADR-0015).

- 📄 [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) y el [validador para net/http](https://github.com/oapi-codegen/nethttp-middleware).
- ✍️ [Designing robust and predictable APIs with idempotency](https://stripe.com/blog/idempotency), de Stripe.
- ✍️ [Implementing Stripe-like Idempotency Keys in Postgres](https://brandur.org/idempotency-keys), de Brandur Leach. Es la versión práctica en Postgres.
- 📄 [RFC 9562 – UUIDv7](https://www.rfc-editor.org/rfc/rfc9562): el ID que genera el cliente.
- 📄 [RFC 9457 – Problem Details](https://www.rfc-editor.org/rfc/rfc9457): un formato estándar para respuestas de error.
- ✍️ [Money pattern](https://martinfowler.com/eaaCatalog/money.html), de Martin Fowler, y [shopspring/decimal](https://github.com/shopspring/decimal). Explican por qué el dinero nunca va en float.
- 📘 *API Design Patterns*, de JJ Geewax.

## 7. Identidad, roles y permisos

Cubre Auth0 (ADR-0016), los tres roles, la invitación por link y los límites del plan.

- 📄 [JWT: introducción](https://jwt.io/introduction)
- 📄 [Auth0 Actions](https://auth0.com/docs/customize/actions): la Action de post-login.
- 📄 [Auth0 Organizations](https://auth0.com/docs/manage-users/organizations): sirve para entender las invitaciones y para comparar con lo que decidimos.
- 📄 [go-jwt-middleware](https://github.com/auth0/go-jwt-middleware)
- 📄 [OWASP Authorization Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html) y [OWASP API Security Top 10](https://owasp.org/API-Security/). Leé con atención BOLA: es justo lo que cubre RLS.
- 📘 *OAuth 2 in Action*, de Justin Richer y Antonio Sanso.

## 8. Infraestructura y operación

Cubre Lambda, Terraform, la observabilidad (ADR-0017) y las tareas programadas (ADR-0018).

- 📄 [AWS Lambda Web Adapter](https://github.com/awslabs/aws-lambda-web-adapter)
- 📄 [EventBridge Scheduler](https://docs.aws.amazon.com/scheduler/latest/UserGuide/what-is-scheduler.html)
- 📄 [Tutoriales de Terraform](https://developer.hashicorp.com/terraform/tutorials) y 📘 *Terraform: Up & Running*, de Yevgeniy Brikman.
- 📄 [Google SRE: Monitoring Distributed Systems](https://sre.google/sre-book/monitoring-distributed-systems/) y [Alerting on SLOs](https://sre.google/workbook/alerting-on-slos/). Explican qué conviene alertar y qué no.
- 📘 *Observability Engineering*, de Majors, Fong-Jones y Miranda.
- 📘 *Release It!*, de Michael Nygard. Cubre timeouts, reintentos y fallas de dependencias externas como BCRA o INDEC.

## 9. Dominio: costos, inflación y dólar

Cubre la ganancia, el costo promedio, el IPC y el tipo de cambio.

- 📄 [NIC 2 / IAS 2 – Inventarios](https://www.ifrs.org/issued-standards/list-of-standards/ias-2-inventories/): explica el costo promedio ponderado. En Argentina, el equivalente es la RT 17 de la FACPCE.
- 📄 [INDEC – Índice de precios al consumidor](https://www.indec.gob.ar/indec/web/Nivel4-Tema-3-5-31)
- 📄 [BCRA – Catálogo de APIs](https://www.bcra.gob.ar/BCRAyVos/catalogo-de-APIs-banco-central.asp): las cotizaciones y las series.
- 📄 [Mercado Pago Developers](https://www.mercadopago.com.ar/developers/es/docs): cuotas y medios de pago.

## 10. Legal: datos personales

Cubre la baja de cuenta, la purga y los pendientes legales de `mvp.md`.

- 📄 [Ley 25.326 – Protección de Datos Personales](https://www.argentina.gob.ar/normativa/nacional/ley-25326-64790)
- 📄 [AAIP – Datos personales](https://www.argentina.gob.ar/aaip/datospersonales): cómo inscribir bases de datos y cuáles son los derechos del titular.

## Orden sugerido (unas 4 semanas, a ritmo tranquilo)

1. Temas 1 y 2: entender cómo están escritos los requisitos y las decisiones.
2. Temas 3 y 4: es lo más crítico del backend (aislamiento y concurrencia).
3. Temas 5, 6 y 7: lo que vas a tocar al programar.
4. Temas 8, 9 y 10: operación y dominio.
