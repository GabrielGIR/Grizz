# Lo que tiene que existir antes que todo lo demás (ADR-0017): dónde guarda su
# estado Terraform, dónde van las imágenes y con qué permisos entra GitHub.
#
# Se aplica una sola vez, desde una compu. Ver docs/guias/publicar.md.

terraform {
  required_version = ">= 1.10"
  required_providers {
    aws = { source = "hashicorp/aws", version = "~> 6.75" }
  }
}

variable "region" {
  type    = string
  default = "sa-east-1"
}

variable "repositorio" {
  description = "El repo de GitHub que puede publicar, como dueño/nombre."
  type        = string
  default     = "GabrielGIR/Grizz"
}

variable "region_backups" {
  description = "Otra región, para que un problema en la principal no se lleve también los backups."
  type        = string
  default     = "us-east-1"
}

provider "aws" {
  region = var.region
  default_tags { tags = { proyecto = "grizz" } }
}

data "aws_caller_identity" "yo" {}

locals {
  cuenta         = data.aws_caller_identity.yo.account_id
  bucket_backups = "grizz-backups-${local.cuenta}"
}

# ---------- El estado de Terraform. Tiene secretos: cifrado, privado y con versiones ----------

resource "aws_s3_bucket" "estado" {
  bucket = "grizz-terraform-${local.cuenta}"
  lifecycle { prevent_destroy = true }
}

resource "aws_s3_bucket_versioning" "estado" {
  bucket = aws_s3_bucket.estado.id
  versioning_configuration { status = "Enabled" }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "estado" {
  bucket = aws_s3_bucket.estado.id
  rule {
    apply_server_side_encryption_by_default { sse_algorithm = "AES256" }
  }
}

resource "aws_s3_bucket_public_access_block" "estado" {
  bucket                  = aws_s3_bucket.estado.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# ---------- Las imágenes de la API ----------

resource "aws_ecr_repository" "api" {
  name                 = "grizz-api"
  image_tag_mutability = "IMMUTABLE" # la etiqueta es el commit: no puede apuntar a otra cosa después
  image_scanning_configuration { scan_on_push = true }
}

resource "aws_ecr_lifecycle_policy" "api" {
  repository = aws_ecr_repository.api.name
  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Quedan las últimas 10, para poder volver atrás"
      selection    = { tagStatus = "any", countType = "imageCountMoreThan", countNumber = 10 }
      action       = { type = "expire" }
    }]
  })
}

# ---------- GitHub Actions entra con OIDC: sin claves guardadas en ningún lado ----------

resource "aws_iam_openid_connect_provider" "github" {
  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
}

# Solo desde main: una rama o un fork no puede publicar ni leer un backup.
data "aws_iam_policy_document" "github" {
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]
    principals {
      type        = "Federated"
      identifiers = [aws_iam_openid_connect_provider.github.arn]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["repo:${var.repositorio}:ref:refs/heads/main"]
    }
  }
}

locals {
  # Un rol por tarea, cada uno con lo justo.
  roles = {
    publicar = [
      { actions = ["ecr:GetAuthorizationToken"], resources = ["*"] },
      {
        actions = [
          "ecr:BatchCheckLayerAvailability", "ecr:BatchGetImage", "ecr:CompleteLayerUpload", "ecr:DescribeImages",
          "ecr:GetDownloadUrlForLayer", "ecr:InitiateLayerUpload", "ecr:PutImage", "ecr:UploadLayerPart",
        ]
        resources = [aws_ecr_repository.api.arn]
      },
      {
        actions = [
          "lambda:GetFunction", "lambda:GetFunctionConfiguration", "lambda:PublishVersion",
          "lambda:UpdateAlias", "lambda:UpdateFunctionCode",
        ]
        resources = ["arn:aws:lambda:${var.region}:${local.cuenta}:function:grizz-*"]
      },
      {
        actions   = ["amplify:CreateDeployment", "amplify:GetJob", "amplify:StartDeployment"]
        resources = ["arn:aws:amplify:${var.region}:${local.cuenta}:apps/*"]
      },
    ]
    # Solo escribe: ni con este rol robado se puede leer o borrar un backup.
    backup = [
      { actions = ["s3:PutObject"], resources = ["arn:aws:s3:::${local.bucket_backups}/diario/*"] },
      { actions = ["cloudwatch:PutMetricData"], resources = ["*"] },
    ]
    restaurar = [
      { actions = ["s3:ListBucket"], resources = ["arn:aws:s3:::${local.bucket_backups}"] },
      { actions = ["s3:GetObject"], resources = ["arn:aws:s3:::${local.bucket_backups}/diario/*"] },
    ]
    tareas = [
      { actions = ["cloudwatch:PutMetricData"], resources = ["*"] },
      { actions = ["sns:Publish"], resources = ["arn:aws:sns:${var.region}:${local.cuenta}:grizz-avisos"] },
    ]
  }
}

data "aws_iam_policy_document" "rol" {
  for_each = local.roles
  dynamic "statement" {
    for_each = each.value
    content {
      actions   = statement.value.actions
      resources = statement.value.resources
    }
  }
}

resource "aws_iam_role" "github" {
  for_each           = local.roles
  name               = "grizz-github-${each.key}"
  assume_role_policy = data.aws_iam_policy_document.github.json
}

resource "aws_iam_role_policy" "github" {
  for_each = local.roles
  name     = each.key
  role     = aws_iam_role.github[each.key].id
  policy   = data.aws_iam_policy_document.rol[each.key].json
}

# ---------- Los backups, en otra región (docs/guias/backups.md) ----------

resource "aws_s3_bucket" "backups" {
  region              = var.region_backups
  bucket              = local.bucket_backups
  object_lock_enabled = true # solo se puede activar al crearlo
  lifecycle { prevent_destroy = true }
}

resource "aws_s3_bucket_versioning" "backups" {
  region = var.region_backups
  bucket = aws_s3_bucket.backups.id
  versioning_configuration { status = "Enabled" }
}

# COMPLIANCE: durante 30 días no lo puede borrar nadie, ni la cuenta root.
resource "aws_s3_bucket_object_lock_configuration" "backups" {
  region = var.region_backups
  bucket = aws_s3_bucket.backups.id
  rule {
    default_retention {
      mode = "COMPLIANCE"
      days = 30
    }
  }
  depends_on = [aws_s3_bucket_versioning.backups]
}

resource "aws_s3_bucket_lifecycle_configuration" "backups" {
  region = var.region_backups
  bucket = aws_s3_bucket.backups.id
  rule {
    id     = "treinta-dias"
    status = "Enabled"
    filter {}
    expiration { days = 31 }
    noncurrent_version_expiration { noncurrent_days = 1 }
  }
  depends_on = [aws_s3_bucket_versioning.backups]
}

resource "aws_s3_bucket_server_side_encryption_configuration" "backups" {
  region = var.region_backups
  bucket = aws_s3_bucket.backups.id
  rule {
    apply_server_side_encryption_by_default { sse_algorithm = "AES256" }
  }
}

resource "aws_s3_bucket_public_access_block" "backups" {
  region                  = var.region_backups
  bucket                  = aws_s3_bucket.backups.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# ---------- Lo que se copia a las variables del repo en GitHub ----------

output "cuenta_de_aws" { value = local.cuenta }
output "bucket_del_estado" { value = aws_s3_bucket.estado.id }
output "bucket_de_backups" { value = aws_s3_bucket.backups.id }
output "repositorio_de_imagenes" { value = aws_ecr_repository.api.repository_url }
