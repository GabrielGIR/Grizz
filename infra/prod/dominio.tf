# El dominio propio y los emails. Con dominio = "" no se crea nada de esto.
#
# Va en dos pasadas: la primera pide los certificados y dice qué registros cargar
# donde se compró el dominio; cuando están, dominio_verificado = true hace el resto.

locals {
  pedido     = var.dominio == "" ? 0 : 1
  verificado = local.con_dominio ? 1 : 0
}

resource "aws_acm_certificate" "api" {
  count             = local.pedido
  domain_name       = "api.${var.dominio}"
  validation_method = "DNS"
  lifecycle { create_before_destroy = true }
}

resource "aws_acm_certificate_validation" "api" {
  count           = local.verificado
  certificate_arn = aws_acm_certificate.api[0].arn
}

resource "aws_apigatewayv2_domain_name" "api" {
  count       = local.verificado
  domain_name = "api.${var.dominio}"
  domain_name_configuration {
    certificate_arn = aws_acm_certificate_validation.api[0].certificate_arn
    endpoint_type   = "REGIONAL"
    security_policy = "TLS_1_2"
  }
}

resource "aws_apigatewayv2_api_mapping" "api" {
  count       = local.verificado
  api_id      = aws_apigatewayv2_api.api.id
  domain_name = aws_apigatewayv2_domain_name.api[0].id
  stage       = aws_apigatewayv2_stage.unico.id
}

resource "aws_amplify_domain_association" "app" {
  count                 = local.verificado
  app_id                = aws_amplify_app.app.id
  domain_name           = var.dominio
  wait_for_verification = false
  sub_domain {
    branch_name = aws_amplify_branch.app.branch_name
    prefix      = "app"
  }
}

# ---------- Emails (ADR-0029) ----------

resource "aws_sesv2_email_identity" "dominio" {
  count          = local.pedido
  email_identity = var.dominio
}

resource "aws_iam_user" "smtp" {
  count = local.pedido
  name  = "grizz-smtp"
}

resource "aws_iam_user_policy" "smtp" {
  count = local.pedido
  name  = "mandar-emails"
  user  = aws_iam_user.smtp[0].name
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "ses:SendRawEmail"
      Resource  = "*"
      Condition = { StringEquals = { "ses:FromAddress" = "no-responder@${var.dominio}" } }
    }]
  })
}

# La clave queda en el estado de Terraform, que está cifrado y es privado.
resource "aws_iam_access_key" "smtp" {
  count = local.pedido
  user  = aws_iam_user.smtp[0].name
}

output "smtp_usuario" { value = one(aws_iam_access_key.smtp[*].id) }

output "smtp_clave" {
  value     = one(aws_iam_access_key.smtp[*].ses_smtp_password_v4)
  sensitive = true
}

output "registros_dns" {
  description = "Los registros que hay que cargar donde se compró el dominio."
  value = var.dominio == "" ? [] : concat(
    [for o in aws_acm_certificate.api[0].domain_validation_options : { tipo = "CNAME", nombre = o.resource_record_name, valor = o.resource_record_value }],
    [for t in flatten(aws_sesv2_email_identity.dominio[0].dkim_signing_attributes[*].tokens) : { tipo = "CNAME", nombre = "${t}._domainkey.${var.dominio}", valor = "${t}.dkim.amazonses.com" }],
    [
      { tipo = "TXT", nombre = var.dominio, valor = "v=spf1 include:amazonses.com ~all" },
      { tipo = "TXT", nombre = "_dmarc.${var.dominio}", valor = "v=DMARC1; p=quarantine; rua=mailto:${var.email_avisos}" },
    ],
    [for d in aws_apigatewayv2_domain_name.api : { tipo = "CNAME", nombre = "api.${var.dominio}", valor = one(d.domain_name_configuration[*].target_domain_name) }],
    [for a in aws_amplify_domain_association.app : { tipo = "CNAME", nombre = "app.${var.dominio} y su certificado", valor = "${join(" ", [for s in a.sub_domain : s.dns_record])} | ${a.certificate_verification_dns_record}" }],
  )
}
