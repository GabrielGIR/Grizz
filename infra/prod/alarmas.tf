# Lo que avisa por email que algo anda mal (ADR-0017, ADR-0027).

resource "aws_sns_topic" "avisos" { name = "grizz-avisos" }

resource "aws_sns_topic_subscription" "email" {
  topic_arn = aws_sns_topic.avisos.arn
  protocol  = "email"
  endpoint  = var.email_avisos
}

# La tarea escribe esta línea solo si guardó todo.
resource "aws_cloudwatch_log_metric_filter" "cotizacion_ok" {
  name           = "grizz-cotizacion-ok"
  log_group_name = aws_cloudwatch_log_group.lambda["datos-externos"].name
  pattern        = "{ $.msg = \"datos externos: al día\" }"
  metric_transformation {
    namespace = "Grizz"
    name      = "CotizacionOk"
    value     = "1"
  }
}

locals {
  api_gateway = { ApiId = aws_apigatewayv2_api.api.id }
  lambda_api  = { FunctionName = aws_lambda_function.api.function_name }

  # Avisan cuando pasa algo.
  alarmas = {
    errores-5xx   = { espacio = "AWS/ApiGateway", metrica = "5xx", dimensiones = local.api_gateway, estadistica = "Sum", periodo = 300, veces = 1, desde = 5, que_hacer = "Buscar en los logs de la API los requests con estado 500 o más." }
    errores-api   = { espacio = "AWS/Lambda", metrica = "Errors", dimensiones = local.lambda_api, estadistica = "Sum", periodo = 300, veces = 1, desde = 1, que_hacer = "Un panic o un corte por tiempo: mirar los logs de esa invocación." }
    api-frenada   = { espacio = "AWS/Lambda", metrica = "Throttles", dimensiones = local.lambda_api, estadistica = "Sum", periodo = 300, veces = 1, desde = 1, que_hacer = "Se llegó al tope de copias a la vez. ¿Es tráfico real o abuso?" }
    api-lenta     = { espacio = "AWS/Lambda", metrica = "Duration", dimensiones = local.lambda_api, estadistica = "p95", periodo = 300, veces = 3, desde = 3000, que_hacer = "La base arrancando en frío, una consulta lenta o un índice que falta." }
    errores-tarea = { espacio = "AWS/Lambda", metrica = "Errors", dimensiones = { FunctionName = aws_lambda_function.datos_externos.function_name }, estadistica = "Sum", periodo = 86400, veces = 1, desde = 3, que_hacer = "La tarea del dólar y la inflación falló con todos sus reintentos: mirar sus logs." }
  }

  # Avisan cuando algo deja de pasar. CloudWatch mira hasta 7 días para atrás: por
  # eso la purga corre dos veces por semana y no una (ADR-0032).
  silencios = {
    backup     = { metrica = "BackupOk", periodo = 3600, veces = 26, que_hacer = "No hubo backup en 26 horas: docs/guias/backups.md." }
    cotizacion = { metrica = "CotizacionOk", periodo = 86400, veces = 3, que_hacer = "Tres días sin dólar ni inflación nuevos: mirar los logs de grizz-datos-externos." }
    purga      = { metrica = "PurgaOk", periodo = 86400, veces = 7, que_hacer = "La purga no corre hace una semana: mirar el workflow tareas en GitHub." }
  }
}

resource "aws_cloudwatch_metric_alarm" "pasa" {
  for_each            = local.alarmas
  alarm_name          = "grizz-${each.key}"
  alarm_description   = each.value.que_hacer
  namespace           = each.value.espacio
  metric_name         = each.value.metrica
  dimensions          = each.value.dimensiones
  statistic           = each.value.estadistica == "Sum" ? "Sum" : null
  extended_statistic  = each.value.estadistica == "Sum" ? null : each.value.estadistica
  period              = each.value.periodo
  evaluation_periods  = each.value.veces
  threshold           = each.value.desde
  comparison_operator = "GreaterThanOrEqualToThreshold"
  treat_missing_data  = "notBreaching"
  alarm_actions       = [aws_sns_topic.avisos.arn]
}

resource "aws_cloudwatch_metric_alarm" "no_pasa" {
  for_each            = local.silencios
  alarm_name          = "grizz-falta-${each.key}"
  alarm_description   = each.value.que_hacer
  namespace           = "Grizz"
  metric_name         = each.value.metrica
  statistic           = "Sum"
  period              = each.value.periodo
  evaluation_periods  = each.value.veces
  threshold           = 1
  comparison_operator = "LessThanThreshold"
  treat_missing_data  = "breaching" # si no, una métrica que nunca llega no avisa nunca
  alarm_actions       = [aws_sns_topic.avisos.arn]
  ok_actions          = [aws_sns_topic.avisos.arn]
}

resource "aws_budgets_budget" "mes" {
  name         = "grizz"
  budget_type  = "COST"
  limit_amount = var.presupuesto_usd
  limit_unit   = "USD"
  time_unit    = "MONTHLY"
  notification {
    comparison_operator        = "GREATER_THAN"
    threshold                  = 100
    threshold_type             = "PERCENTAGE"
    notification_type          = "FORECASTED"
    subscriber_email_addresses = [var.email_avisos]
  }
}
