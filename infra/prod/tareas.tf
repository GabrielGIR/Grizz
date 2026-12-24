# La tarea que trae el dólar y la inflación (ADR-0018, ADR-0027). Es la misma
# imagen que la API, con otro comando y otra conexión a la base.

resource "aws_lambda_function" "datos_externos" {
  function_name = "grizz-datos-externos"
  role          = aws_iam_role.lambda["datos-externos"].arn
  package_type  = "Image"
  image_uri     = var.imagen
  architectures = ["arm64"]
  memory_size   = 256
  timeout       = 120 # hasta cinco consultas a fuentes que pueden tardar 10 s cada una

  image_config { command = ["/datos-externos"] }

  environment {
    variables = {
      BASE_DATOS_URL_SSM               = local.lambdas.datos-externos.secreto
      AWS_LWA_PASS_THROUGH_PATH        = "/events"
      AWS_LWA_READINESS_CHECK_PROTOCOL = "tcp"
      # Sin esto, para Lambda un 500 es una respuesta más, y no reintenta.
      AWS_LWA_ERROR_STATUS_CODES = "500-599"
    }
  }

  lifecycle { ignore_changes = [image_uri] }
  depends_on = [aws_iam_role_policy.lambda, aws_cloudwatch_log_group.lambda]
}

# El programador invoca sin esperar la respuesta, así que quien reintenta un error
# de la tarea es Lambda, no él.
resource "aws_lambda_function_event_invoke_config" "datos_externos" {
  function_name                = aws_lambda_function.datos_externos.function_name
  maximum_retry_attempts       = 2
  maximum_event_age_in_seconds = 3600
}

resource "aws_iam_role" "programador" {
  name = "grizz-programador"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "sts:AssumeRole"
      Principal = { Service = "scheduler.amazonaws.com" }
      Condition = { StringEquals = { "aws:SourceAccount" = local.cuenta } }
    }]
  })
}

resource "aws_iam_role_policy" "programador" {
  name = "invocar"
  role = aws_iam_role.programador.id
  policy = jsonencode({
    Version   = "2012-10-17"
    Statement = [{ Effect = "Allow", Action = "lambda:InvokeFunction", Resource = aws_lambda_function.datos_externos.arn }]
  })
}

# Dos veces por día: si una falla, está la otra. Repetirla no cambia nada.
resource "aws_scheduler_schedule" "datos_externos" {
  for_each                     = { cierre = "cron(0 20 * * ? *)", respaldo = "cron(0 23 * * ? *)" }
  name                         = "grizz-datos-externos-${each.key}"
  schedule_expression          = each.value
  schedule_expression_timezone = "America/Argentina/Buenos_Aires"
  flexible_time_window { mode = "OFF" }
  target {
    arn      = aws_lambda_function.datos_externos.arn
    role_arn = aws_iam_role.programador.arn
    retry_policy {
      maximum_retry_attempts       = 3
      maximum_event_age_in_seconds = 3600
    }
  }
}
