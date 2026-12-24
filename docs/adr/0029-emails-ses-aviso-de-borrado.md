---
status: aceptada, modificada por ADR-0032
date: 2026-12-23
---

# Emails con Amazon SES: autenticación y aviso de borrado

Modifica [ADR-0016](0016-identidad-usuarios-auth0.md) y [ADR-0027](0027-tareas-programadas-reintentos-y-avisos.md). Resuelve el hallazgo C-7 de la [revisión del backend](../revisiones/2026-12-21-revision-backend.md), que había quedado como propuesta.

## Contexto y planteo del problema

Los requisitos dejaban el envío de emails fuera del MVP. Dos cosas lo cambian:

1. **Auth0 ya manda emails**: la verificación de la cuenta y la recuperación de contraseña. Su proveedor incluido está pensado para pruebas, con un límite bajo de envíos *(verificar el límite actual en la documentación de Auth0)*. Si un usuario no recibe la verificación, [ADR-0016](0016-identidad-usuarios-auth0.md) no lo deja entrar.
2. **Aviso de borrado** (RN-28): a los 150 días de vencida la cuenta, el dueño tiene que enterarse de que a los 180 se borran sus datos. Sin email, solo se entera si entra a la app, y quien dejó de pagar justamente no entra (decidido el 23/12/2026: se manda por email).

## Decisión

**Amazon SES en `sa-east-1`**, configurado con Terraform:

- Dominio verificado, con SPF, DKIM y DMARC, y un remitente `no-responder@<dominio>`.
- Salir del modo *sandbox* de SES antes del lanzamiento (es un pedido a AWS que puede tardar unos días).
- **Auth0 usa SES** como proveedor de email, para la verificación y la recuperación de contraseña.

**Aviso de borrado**: el comando `grizz-admin avisar`, en el mismo workflow semanal que la purga ([ADR-0027](0027-tareas-programadas-reintentos-y-avisos.md)):

- Busca los negocios con 150 días o más de vencidos ([ADR-0023](0023-estado-suscripcion-y-solo-lectura.md)) y sin aviso enviado (`negocios.aviso_borrado_en IS NULL`).
- Manda un email al dueño: cuándo se borran los datos, cómo exportarlos y cómo elegir un plan.
- Guarda `aviso_borrado_en`. Si el negocio vuelve a tener un plan, `grizz-admin activar-plan` lo pone en `NULL`, para que un vencimiento futuro vuelva a avisar.
- El email no incluye datos del negocio más allá de su nombre.

**Alcance**: este es el **único** email propio de Grizz en el MVP. Invitaciones, alertas de stock y demás siguen dentro de la app.

### Consecuencias

- 👍 El dueño se entera del borrado aunque no entre a la app.
- 👍 Los emails de Auth0 llegan con un proveedor de producción.
- 👍 Agregar más emails después (por ejemplo, el aviso del fin de la prueba) es un comando más sobre la misma configuración.
- 👎 Hay que mantener la reputación del dominio: rebotes y quejas se miran en la consola de SES.
- 👎 Salir del sandbox de SES es un trámite con AWS: pedirlo con tiempo antes del lanzamiento.
