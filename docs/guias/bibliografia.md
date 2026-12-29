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

## 11. Respuestas grandes y trabajos asincrónicos

Para decidir cómo exportar los datos de un negocio grande (hallazgo C-5 de la [revisión del backend](../revisiones/2026-12-21-revision-backend.md)). El problema: una respuesta de Lambda por API Gateway tiene como máximo 6 MB y 25 s en nuestra configuración.
Agregado el 21/12/2026. **Estos enlaces no los pude abrir desde la sesión de trabajo**, porque la red no lo permitía: si alguno no anda, buscá el título.

**Los límites (leé esto primero)**

- 📄 AWS, [Cuotas de Lambda](https://docs.aws.amazon.com/lambda/latest/dg/gettingstarted-limits.html): el tamaño máximo de la respuesta de una invocación síncrona.
- 📄 AWS, [Cuotas de API Gateway HTTP API](https://docs.aws.amazon.com/apigateway/latest/developerguide/http-api-quotas.html): timeout de integración y tamaño de payload.

**Los patrones**

- 📄 Microsoft Azure Architecture Center, [Asynchronous Request-Reply](https://learn.microsoft.com/en-us/azure/architecture/patterns/async-request-reply): la API responde `202 Accepted` con una URL de estado y el cliente consulta hasta que el archivo está listo. Es el patrón central de esta decisión; los patrones de Azure son genéricos y aplican igual en AWS.
- 📄 Microsoft, [Valet Key](https://learn.microsoft.com/en-us/azure/architecture/patterns/valet-key): darle al cliente un permiso temporal para bajar el archivo directo del almacenamiento, sin pasar por la API. En AWS es la URL prefirmada de S3.
- 📄 Microsoft, [Queue-Based Load Leveling](https://learn.microsoft.com/en-us/azure/architecture/patterns/queue-based-load-leveling): por qué un trabajo pesado se encola en vez de hacerse dentro del request.
- 📄 IETF, [RFC 9110, `202 Accepted`](https://www.rfc-editor.org/rfc/rfc9110#name-202-accepted): qué significa el código y qué debería devolver.

**Las piezas en AWS y en Go**

- 📄 AWS, [Compartir objetos con URL prefirmadas](https://docs.aws.amazon.com/AmazonS3/latest/userguide/ShareObjectPreSignedURL.html).
- 📄 AWS, [Invocación asincrónica de Lambda](https://docs.aws.amazon.com/lambda/latest/dg/invocation-async.html): cómo la misma Lambda se invoca a sí misma para el trabajo largo, con reintentos.
- 📄 AWS, [Response streaming de Lambda](https://docs.aws.amazon.com/lambda/latest/dg/configuration-response-streaming.html): la alternativa sin S3. Ojo: funciona con Function URL, no con HTTP API, así que perderías el dominio y el throttling de API Gateway ([ADR-0017](../adr/0017-observabilidad-y-operacion.md)).
- 📄 AWS, [Carga multiparte en S3](https://docs.aws.amazon.com/AmazonS3/latest/userguide/mpuoverview.html): para escribir el ZIP en S3 mientras se genera, sin tenerlo entero en memoria.
- 📄 Go, [`archive/zip`](https://pkg.go.dev/archive/zip): escribe un ZIP en cualquier `io.Writer`, incluido el de una carga a S3.
- 📄 PostgreSQL, [`COPY ... TO`](https://www.postgresql.org/docs/current/sql-copy.html): la forma más rápida de sacar una tabla como CSV. A diferencia de `COPY FROM`, `COPY TO` sí respeta RLS ([guía de RLS](rls.md), trampa 10).

**Seguridad del archivo exportado**

- ✍️ OWASP, [CSV Injection](https://owasp.org/www-community/attacks/CSV_Injection): un nombre de producto que empieza con `=` se ejecuta como fórmula cuando el dueño abre el CSV en Excel (hallazgo M-6).

**Libro**

- 📘 *Designing Data-Intensive Applications*, de Martin Kleppmann, capítulo 10 (procesamiento por lotes): por qué un trabajo grande se separa del camino del request.

**Las opciones a comparar después de leer**

| Opción | Cómo funciona | A favor | En contra |
|--------|---------------|---------|-----------|
| A. Exportación paginada | El front pide cada tabla por partes, cada una de menos de 6 MB, y arma los archivos en el navegador | Sin infraestructura nueva | Muchos requests; si se corta a la mitad, hay que empezar de nuevo; el celular puede quedarse sin memoria |
| B. Asincrónica con S3 | `POST` → `202` con un ID; la Lambda arma el ZIP en S3; el front consulta el estado y baja el archivo con una URL prefirmada | Sin límite de tamaño ni de tiempo; es el patrón estándar | Un bucket, un permiso de IAM y una tabla o un objeto para el estado del trabajo |
| C. Response streaming | La respuesta se manda mientras se genera | Un solo request | Requiere Function URL: perdés el dominio y el throttling de API Gateway |
| D. Sincrónica con límite | Si el negocio pasa cierto tamaño, se exporta por año | Simple | La promesa de «llevate todos tus datos» queda con letra chica |

## Orden sugerido (unas 4 semanas, a ritmo tranquilo)

1. Temas 1 y 2: entender cómo están escritos los requisitos y las decisiones.
2. Temas 3 y 4: es lo más crítico del backend (aislamiento y concurrencia).
3. Temas 5, 6 y 7: lo que vas a tocar al programar.
4. Temas 8, 9 y 10: operación y dominio.
5. Tema 11: antes de decidir cómo se exportan los datos (paso 11 del orden de construcción).
