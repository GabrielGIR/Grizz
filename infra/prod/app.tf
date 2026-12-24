# La app web: archivos estáticos en Amplify Hosting. Los sube el workflow publicar.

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

  custom_headers = yamlencode({
    customHeaders = [
      {
        pattern = "**"
        headers = [
          { key = "Strict-Transport-Security", value = "max-age=31536000; includeSubDomains" },
          { key = "X-Content-Type-Options", value = "nosniff" },
          { key = "X-Frame-Options", value = "DENY" },
          { key = "Referrer-Policy", value = "strict-origin-when-cross-origin" },
          {
            # Aunque alguien lograra meter un script en la página, no se ejecuta ni
            # puede mandar datos a otro lado. pruebas/verificar.mjs prueba la app con
            # estas mismas reglas. La API va con comodín: usar su dirección exacta
            # haría que cada recurso dependa del otro.
            key = "Content-Security-Policy"
            value = join("; ", [
              "default-src 'self'",
              "connect-src 'self' https://${var.auth0_dominio} ${var.dominio == "" ? "" : "https://api.${var.dominio} "}https://*.execute-api.${local.region}.amazonaws.com",
              "frame-src https://${var.auth0_dominio}",
              "img-src 'self' data: blob:",
              "style-src 'self' 'unsafe-inline'",
              "object-src 'none'",
              "base-uri 'none'",
              "form-action 'self'",
              "frame-ancestors 'none'",
            ])
          },
        ]
      },
      { pattern = "/assets/*", headers = [{ key = "Cache-Control", value = "public, max-age=31536000, immutable" }] },
      { pattern = "/index.html", headers = [{ key = "Cache-Control", value = "no-cache" }] },
    ]
  })
}

resource "aws_amplify_branch" "app" {
  app_id      = aws_amplify_app.app.id
  branch_name = "main"
  stage       = "PRODUCTION"
}
