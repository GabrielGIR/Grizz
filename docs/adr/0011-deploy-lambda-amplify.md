---
status: aceptada, modificada por ADR-0017, ADR-0028, ADR-0030 y ADR-0032
date: 2026-12-14
---

# Deploy: API en Lambda, front en Amplify Hosting

## Contexto y planteo del problema

Hay que publicar la API Go y la SPA React en AWS, con costo cercano a cero mientras no haya usuarios y baja latencia desde Argentina. El autor quería usar Amplify, pero **Amplify Gen 3** (relanzado en re:Invent 2026) trae su propio backend (Postgres + Better Auth + API tipo PostgREST), solo admite servidores Node.js mediante un adaptador y no tiene región en Sudamérica. **App Runner** no acepta clientes nuevos desde el 30/04/2026.

## Factores de decisión

- Correr un servidor `net/http` común ([ADR-0002](0002-go-net-http.md)), igual en local y en la nube.
- Costo ≈ $0 con poco tráfico.
- API y base en la misma región ([ADR-0003](0003-postgres-neon.md)).
- Que cambiar de plataforma sea solo un cambio de deploy.

## Opciones consideradas

1. **Lambda (contenedor) + Lambda Web Adapter** para la API, **Amplify Hosting** para la SPA.
2. **ECS Express Mode** (Fargate + balanceador) para la API: unos US$30–40/mes fijos.
3. **Todo en Amplify Gen 3**: no corre Go.
4. **Fly.io / Railway**: fuera de AWS.

## Decisión

Opción 1.

**API**

- Imagen Docker multi-stage con el binario Go, publicada en ECR. El mismo Dockerfile se usa en local.
- **Lambda Web Adapter** copiado a `/opt/extensions/` en la imagen: traduce los eventos de Lambda a HTTP hacia el servidor, que escucha en el puerto 8080. El código no sabe que corre en Lambda.
- Región `sa-east-1` (São Paulo), arquitectura `arm64` (más barata).
- Delante, **API Gateway HTTP API** con dominio propio (`api.<dominio>`), CORS y límites de tasa. Alternativa más simple: Lambda Function URL.
- Pool `pgxpool` chico por instancia (`MaxConns` 2–4): cada instancia concurrente de Lambda abre su propio pool, y el pooler de Neon las absorbe.
- Secretos (cadena de conexión) en **SSM Parameter Store** (`SecureString`), leídos al iniciar.

**Front**

- **Amplify Hosting** sirve el build estático de Vite por CDN, con una regla de *rewrite* de rutas a `/index.html` (SPA).
- Dominio `app.<dominio>`.

**Pipeline** (GitHub Actions, credenciales por OIDC, sin claves fijas): tests → `goose up` con el rol de migraciones → push de la imagen → actualizar la Lambda → build y deploy del front.

**Entornos**: local (Docker Compose) y producción desde la primera semana.

### Consecuencias

- 👍 Costo variable ≈ $0 con poco uso.
- 👍 Portabilidad: la imagen corre igual en ECS, Fly.io o un VPS; migrar es cambiar el destino del deploy.
- 👎 **Arranques en frío**: Lambda más Neon escalado a cero pueden sumar latencia en el primer request. Si molesta, se puede usar *provisioned concurrency* o migrar a ECS Express Mode.
- 👎 API Gateway HTTP API corta los requests a los 30 s: los procesos largos (importaciones grandes) deberán ser asincrónicos.
- 👎 Amplify acaba de relanzarse: si su hosting estático cambia, el reemplazo directo es S3 + CloudFront.

## Más información

- [AWS Lambda Web Adapter](https://github.com/awslabs/aws-lambda-web-adapter)
- AWS, [Lambda con imágenes de contenedor](https://docs.aws.amazon.com/lambda/latest/dg/images-create.html)
- AWS, [Amplify Hosting](https://docs.aws.amazon.com/amplify/latest/userguide/welcome.html)
- AWS, [Cambio de disponibilidad de App Runner](https://docs.aws.amazon.com/apprunner/latest/dg/apprunner-availability-change.html)
- InfoQ, [Relanzamiento de Amplify con Postgres](https://infoq.com/news/2026/12/aws-amplify-relaunch-postgres)
- GitHub, [OIDC con AWS](https://docs.github.com/en/actions/deployment/security-hardening-your-deployments/configuring-openid-connect-in-amazon-web-services)
