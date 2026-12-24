# Arma el plan completo con un AWS simulado: sin cuenta, sin credenciales y sin
# crear nada. No prueba que AWS lo acepte; eso lo dice el primer apply.
#
#   terraform init -backend=false && terraform test

mock_provider "aws" {
  mock_resource "aws_iam_role" {
    defaults = { arn = "arn:aws:iam::123456789012:role/simulado" }
  }
  mock_resource "aws_lambda_function" {
    defaults = { arn = "arn:aws:lambda:sa-east-1:123456789012:function:simulada" }
  }
  mock_resource "aws_lambda_alias" {
    defaults = { invoke_arn = "arn:aws:apigateway:sa-east-1:lambda:path/2015-03-31/functions/arn:aws:lambda:sa-east-1:123456789012:function:simulada/invocations" }
  }
  mock_resource "aws_sns_topic" {
    defaults = { arn = "arn:aws:sns:sa-east-1:123456789012:simulado" }
  }
  mock_resource "aws_acm_certificate" {
    defaults = { arn = "arn:aws:acm:sa-east-1:123456789012:certificate/simulado" }
  }
  mock_resource "aws_acm_certificate_validation" {
    defaults = { certificate_arn = "arn:aws:acm:sa-east-1:123456789012:certificate/simulado" }
  }
  mock_resource "aws_apigatewayv2_api" {
    defaults = { api_endpoint = "https://simulada.execute-api.sa-east-1.amazonaws.com", execution_arn = "arn:aws:execute-api:sa-east-1:123456789012:simulada" }
  }
  mock_resource "aws_amplify_app" {
    defaults = { default_domain = "simulada.amplifyapp.com" }
  }
  mock_data "aws_iam_policy_document" {
    defaults = { json = "{}" }
  }
}

variables {
  imagen          = "123456789012.dkr.ecr.sa-east-1.amazonaws.com/grizz-api:abc"
  email_avisos    = "avisos@prueba.test"
  auth0_dominio   = "prueba.us.auth0.com"
  auth0_audiencia = "https://api.prueba"
}

run "sin_dominio_anda_con_las_direcciones_de_aws" {
  command = apply
  assert {
    condition     = output.url_de_la_api == "https://simulada.execute-api.sa-east-1.amazonaws.com" && output.url_de_la_app == "https://main.simulada.amplifyapp.com"
    error_message = "api: ${output.url_de_la_api}, app: ${output.url_de_la_app}"
  }
  assert {
    condition     = length(output.registros_dns) == 0
    error_message = "no tiene que pedir registros"
  }
  assert {
    condition     = toset(aws_apigatewayv2_api.api.cors_configuration[0].allow_origins) == toset(["https://main.simulada.amplifyapp.com"])
    error_message = "la API solo le contesta a la app"
  }
  assert {
    condition     = alltrue([for r in aws_apigatewayv2_route.v1 : r.authorization_type == "JWT"])
    error_message = "hay una ruta de /v1 sin token"
  }
}

run "con_dominio_primero_pide_los_registros" {
  command = apply
  variables { dominio = "prueba.test" }
  assert {
    condition     = length(aws_apigatewayv2_domain_name.api) == 0 && output.url_de_la_api != "https://api.prueba.test"
    error_message = "usa el dominio antes de que esté verificado"
  }
  assert {
    condition     = strcontains(yamldecode(aws_amplify_app.app.custom_headers).customHeaders[0].headers[4].value, "connect-src 'self' https://api.prueba.test https://*.execute-api.sa-east-1.amazonaws.com https://prueba.us.auth0.com")
    error_message = "la app no podría hablar con la API o con Auth0: ${aws_amplify_app.app.custom_headers}"
  }
}

run "con_los_registros_cargados_usa_el_dominio" {
  command = apply
  variables {
    dominio            = "prueba.test"
    dominio_verificado = true
  }
  assert {
    condition     = output.url_de_la_api == "https://api.prueba.test" && output.url_de_la_app == "https://app.prueba.test"
    error_message = "api: ${output.url_de_la_api}, app: ${output.url_de_la_app}"
  }
}

run "auth0_va_sin_https" {
  command = plan
  variables { auth0_dominio = "https://prueba.us.auth0.com/" }
  expect_failures = [var.auth0_dominio]
}
