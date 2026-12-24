# La API: una Lambda detrás de API Gateway.

data "aws_iam_policy_document" "lambda" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["lambda.amazonaws.com"]
    }
  }
}

locals {
  # Cada una lee solo su conexión: la API no puede usar la de la tarea, ni al revés.
  lambdas = {
    api            = { secreto = "/grizz/prod/base-datos-api" }
    datos-externos = { secreto = "/grizz/prod/base-datos-externos" }
  }
}

resource "aws_iam_role" "lambda" {
  for_each           = local.lambdas
  name               = "grizz-${each.key}"
  assume_role_policy = data.aws_iam_policy_document.lambda.json
}

resource "aws_iam_role_policy" "lambda" {
  for_each = local.lambdas
  name     = "lo-justo"
  role     = aws_iam_role.lambda[each.key].id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      { Effect = "Allow", Action = ["logs:CreateLogStream", "logs:PutLogEvents"], Resource = "${aws_cloudwatch_log_group.lambda[each.key].arn}:*" },
      { Effect = "Allow", Action = "ssm:GetParameter", Resource = "arn:aws:ssm:${local.region}:${local.cuenta}:parameter${each.value.secreto}" },
    ]
  })
}

resource "aws_cloudwatch_log_group" "lambda" {
  for_each          = local.lambdas
  name              = "/aws/lambda/grizz-${each.key}"
  retention_in_days = 30
}

resource "aws_lambda_function" "api" {
  function_name = "grizz-api"
  role          = aws_iam_role.lambda["api"].arn
  package_type  = "Image"
  image_uri     = var.imagen
  architectures = ["arm64"]
  memory_size   = 512
  timeout       = 25 # menos que los 30 s de API Gateway: corta primero y queda en el log
  publish       = true

  reserved_concurrent_executions = var.concurrencia

  environment {
    variables = {
      BASE_DATOS_URL_SSM           = local.lambdas.api.secreto # el nombre del secreto, no el valor
      AUTH0_DOMINIO                = var.auth0_dominio
      AUTH0_AUDIENCIA              = var.auth0_audiencia
      AWS_LWA_READINESS_CHECK_PATH = "/healthz"
    }
  }

  lifecycle { ignore_changes = [image_uri] } # la cambia el workflow publicar
  depends_on = [aws_iam_role_policy.lambda, aws_cloudwatch_log_group.lambda]
}

# API Gateway llama siempre a este alias. Volver atrás es apuntarlo a la versión
# anterior, sin compilar nada.
resource "aws_lambda_alias" "prod" {
  name             = "prod"
  function_name    = aws_lambda_function.api.function_name
  function_version = aws_lambda_function.api.version
  lifecycle { ignore_changes = [function_version] }
}

resource "aws_lambda_permission" "api_gateway" {
  statement_id  = "api-gateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  qualifier     = aws_lambda_alias.prod.name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.api.execution_arn}/*/*"
}

resource "aws_apigatewayv2_api" "api" {
  name          = "grizz"
  protocol_type = "HTTP"
  cors_configuration {
    allow_origins  = [local.url_app]
    allow_methods  = ["GET", "POST", "PATCH", "PUT"]
    allow_headers  = ["authorization", "content-type", "x-negocio-id"]
    expose_headers = ["content-disposition", "x-request-id"]
    max_age        = 3600
  }
}

resource "aws_apigatewayv2_integration" "api" {
  api_id                 = aws_apigatewayv2_api.api.id
  integration_type       = "AWS_PROXY"
  integration_uri        = aws_lambda_alias.prod.invoke_arn
  payload_format_version = "2.0"
}

# Un token inválido se rechaza acá, sin gastar una invocación (ADR-0028, M-4).
resource "aws_apigatewayv2_authorizer" "auth0" {
  api_id           = aws_apigatewayv2_api.api.id
  name             = "auth0"
  authorizer_type  = "JWT"
  identity_sources = ["$request.header.Authorization"]
  jwt_configuration {
    issuer   = "https://${var.auth0_dominio}/"
    audience = [var.auth0_audiencia]
  }
}

# Un método por ruta y no ANY: OPTIONS caería en el authorizer, que no deja pasar
# un pedido sin token, y el navegador nunca los manda en un preflight.
resource "aws_apigatewayv2_route" "v1" {
  for_each           = toset(["GET", "POST", "PATCH", "PUT"])
  api_id             = aws_apigatewayv2_api.api.id
  route_key          = "${each.key} /v1/{proxy+}"
  target             = "integrations/${aws_apigatewayv2_integration.api.id}"
  authorization_type = "JWT"
  authorizer_id      = aws_apigatewayv2_authorizer.auth0.id
}

resource "aws_apigatewayv2_route" "healthz" {
  api_id    = aws_apigatewayv2_api.api.id
  route_key = "GET /healthz"
  target    = "integrations/${aws_apigatewayv2_integration.api.id}"
}

resource "aws_apigatewayv2_stage" "unico" {
  api_id      = aws_apigatewayv2_api.api.id
  name        = "$default"
  auto_deploy = true
  default_route_settings {
    throttling_rate_limit  = 50
    throttling_burst_limit = 100
  }
}
