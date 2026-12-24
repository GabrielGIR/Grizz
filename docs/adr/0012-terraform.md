---
status: aceptada, modificada por ADR-0032
date: 2026-12-14
---

# Infraestructura como código con Terraform

## Contexto y planteo del problema

La infraestructura abarca tres proveedores: **AWS** (Lambda, ECR, API Gateway, Amplify, SSM, S3 de backups, roles IAM), **Auth0** (aplicación SPA, API, conexiones) y **Neon** (proyecto, base, roles). Configurarla a mano en tres consolas no es reproducible ni revisable.

## Factores de decisión

- Toda la infraestructura en código, versionada y revisada en PRs.
- Un solo lenguaje y una sola herramienta para los tres proveedores.
- Valor en el mercado laboral (portfolio).

## Opciones consideradas

1. **Terraform** (o su fork abierto **OpenTofu**, compatible).
2. **AWS SAM**: simple para Lambda, solo AWS.
3. **AWS CDK**: código TypeScript/Go, solo AWS de forma nativa.
4. **Pulumi**: multi-proveedor, en lenguajes de programación.

## Decisión

Opción 1, en `infra/`.

- Providers: `hashicorp/aws`, `auth0/auth0`, `kislerdm/neon` (comunitario).
- **Estado remoto** en S3 con bloqueo nativo (`use_lockfile = true`, Terraform ≥ 1.10, sin DynamoDB). El bucket de estado se crea una sola vez, a mano o con un mini-módulo `bootstrap/`.
- Un solo entorno gestionado (`infra/prod`); el entorno local usa Docker Compose y no pasa por Terraform.
- **CI**: `terraform plan` en cada PR (el resultado se comenta en el PR), `terraform apply` al hacer merge a `main`. Autenticación en AWS por OIDC; los tokens de Auth0 y Neon van como secretos de GitHub.
- Terraform crea la infraestructura; la **imagen** de la Lambda la actualiza el pipeline de la aplicación (Terraform ignora cambios de `image_uri` con `lifecycle { ignore_changes }`).

### Consecuencias

- 👍 La infraestructura completa se puede recrear desde el repo.
- 👍 Los cambios de infraestructura se revisan como código.
- 👎 El provider de Neon es comunitario: puede quedar atrás de la API de Neon.
- 👎 El estado de Terraform contiene secretos: el bucket va cifrado, privado y con versionado.
- 👎 Hay que aprender HCL, además de Go y React.

## Más información

- [Terraform: documentación](https://developer.hashicorp.com/terraform/docs)
- [Backend S3 con bloqueo nativo](https://developer.hashicorp.com/terraform/language/backend/s3)
- Registry: [aws](https://registry.terraform.io/providers/hashicorp/aws/latest), [auth0](https://registry.terraform.io/providers/auth0/auth0/latest), [neon](https://registry.terraform.io/providers/kislerdm/neon/latest)
- [OpenTofu](https://opentofu.org/)
