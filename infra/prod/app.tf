# La app web: archivos estáticos en Amplify Hosting. Los sube el workflow publicar.

locals {
  # Con comodín: usar la dirección exacta de la API haría que cada una dependa de la otra.
  csp_api = var.dominio == "" ? "https://*.execute-api.${local.region}.amazonaws.com" : "https://api.${var.dominio} https://*.execute-api.${local.region}.amazonaws.com"

  # Aunque alguien lograra meter un script en la página, no se ejecuta ni puede
  # mandar datos a otro lado. Las reglas están en client/csp.json, que también usa
  # la prueba en el navegador.
  csp = join("; ", [
    for regla, valor in jsondecode(file("${path.module}/../../client/csp.json")) :
    "${regla} ${replace(replace(valor, "API", local.csp_api), "AUTH0", "https://${var.auth0_dominio}")}"
  ])
}

resource "aws_amplify_app" "app" {
  name     = "grizz"
  platform = "WEB"

  # Una dirección que no es un archivo la resuelve la app: sin esto, recargar
  # /ventas daría 404.
  custom_rule {
    source = "</^[^.]+$|\\.(?!(css|js|svg|woff2|txt|ico|png|webmanifest|json|map)$)([^.]+$)/>"
    target = "/index.html"
    status = "200"
  }

  custom_headers = <<-YAML
    customHeaders:
      - pattern: "**"
        headers:
          - { key: Strict-Transport-Security, value: "max-age=31536000; includeSubDomains" }
          - { key: X-Content-Type-Options, value: nosniff }
          - { key: X-Frame-Options, value: DENY }
          - { key: Referrer-Policy, value: strict-origin-when-cross-origin }
          - { key: Content-Security-Policy, value: "${local.csp}" }
      - pattern: /assets/*
        headers:
          - { key: Cache-Control, value: "public, max-age=31536000, immutable" }
      - pattern: /index.html
        headers:
          - { key: Cache-Control, value: no-cache }
  YAML
}

resource "aws_amplify_branch" "app" {
  app_id      = aws_amplify_app.app.id
  branch_name = "main"
  stage       = "PRODUCTION"
}
