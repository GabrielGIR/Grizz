# Producción (ADR-0011, ADR-0012, ADR-0017, ADR-0032). Se aplica desde una compu:
# docs/guias/publicar.md dice en qué orden y qué hace falta antes.

terraform {
  required_version = ">= 1.10"
  required_providers {
    aws = { source = "hashicorp/aws", version = "~> 6.75" }
  }
  # El bucket se pasa al iniciar: terraform init -backend-config="bucket=..."
  backend "s3" {
    key          = "prod/terraform.tfstate"
    region       = "sa-east-1"
    encrypt      = true
    use_lockfile = true
  }
}

provider "aws" {
  region = local.region
  default_tags { tags = { proyecto = "grizz" } }
}

data "aws_caller_identity" "yo" {}

locals {
  region = "sa-east-1" # la misma que la base en Neon (ADR-0003)
  cuenta = data.aws_caller_identity.yo.account_id

  # Con dominio, los propios; sin dominio, los que dan API Gateway y Amplify.
  url_api = local.con_dominio ? "https://api.${var.dominio}" : aws_apigatewayv2_api.api.api_endpoint
  url_app = local.con_dominio ? "https://app.${var.dominio}" : "https://${aws_amplify_branch.app.branch_name}.${aws_amplify_app.app.default_domain}"

  con_dominio = var.dominio != "" && var.dominio_verificado
}

variable "imagen" {
  description = "La primera imagen, como 1234.dkr.ecr.sa-east-1.amazonaws.com/grizz-api:<commit>. Las siguientes las pone el workflow publicar."
  type        = string
}

variable "email_avisos" {
  description = "A dónde llegan las alarmas. AWS manda un email para confirmarlo."
  type        = string
}

variable "auth0_dominio" {
  description = "Por ejemplo grizz.us.auth0.com, sin https://"
  type        = string
  validation {
    condition     = !strcontains(var.auth0_dominio, "/")
    error_message = "Va sin https:// ni barras."
  }
}

variable "auth0_audiencia" {
  description = "El identificador de la API en Auth0."
  type        = string
}

variable "dominio" {
  description = "El dominio propio, como grizz.com.ar. Vacío: se usan las direcciones de AWS."
  type        = string
  default     = ""
}

variable "dominio_verificado" {
  description = "Pasa a true cuando los registros de la salida registros_dns ya están cargados."
  type        = bool
  default     = false
}

variable "concurrencia" {
  description = "Cuántas copias de la API pueden correr a la vez. -1 no reserva: las cuentas nuevas de AWS tienen un tope total de 10 y no dejan reservar."
  type        = number
  default     = -1
}

variable "presupuesto_usd" {
  type    = number
  default = 10
}

output "url_de_la_api" { value = local.url_api }
output "url_de_la_app" { value = local.url_app }
output "id_de_amplify" { value = aws_amplify_app.app.id }
