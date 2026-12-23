---
status: aceptada, modificada por ADR-0029 y ADR-0031
date: 2026-12-14
---

# Identidad de usuarios con Auth0: claims, email verificado y una cuenta por email

Modifica [ADR-0010](0010-auth0.md).

## Contexto y planteo del problema

ADR-0010 deja tres cosas sin resolver:

1. El **access token** de Auth0 trae `sub`, pero no `email` ni `name`. La API no puede completar `usuarios` sin otra llamada.
2. "Verificación de email obligatoria" no se cumple sola: Auth0 deja entrar a un usuario sin verificar salvo que una regla lo impida.
3. La misma persona que entra una vez con Google y otra con email y contraseña recibe **dos `sub` distintos**: tendría dos usuarios, y el negocio creado con uno no aparece con el otro.

Además, `auth0/go-jwt-middleware` publicó la v3 (enero de 2026, Go ≥ 1.24, nuevo módulo `/v3`).

## Factores de decisión

- Sin llamadas extra a Auth0 por request.
- Nadie usa la app con un email sin verificar.
- La menor cantidad de lógica de vinculación de cuentas.

## Opciones consideradas

**Datos del usuario**: (1) Action de Auth0 que agrega claims al access token; (2) llamar a `/userinfo` en el primer request.
**Cuentas duplicadas**: (1) un email = un usuario; el segundo método se rechaza con un mensaje claro; (2) vincular cuentas en Auth0 (Action de *account linking*); (3) tabla de identidades en nuestra base.

## Decisión

**Action post-login** (en Terraform, provider `auth0/auth0`):

- Si `event.user.email_verified` es falso → `api.access.deny("verificá tu email")`.
- Agrega al access token `https://grizz/email` y `https://grizz/nombre` (claims con namespace, como exige Auth0).

**Usuarios**: `usuarios.email` es `UNIQUE` (guardado en minúsculas), además de `auth0_sub UNIQUE`.

- Primer request de un `sub` nuevo: `INSERT` del usuario. Si choca con el `UNIQUE` del email, la persona ya tiene cuenta con otro método → `409` con `"ya tenés cuenta: entrá con el método que usaste la primera vez"`.
- Se descarta vincular cuentas (opción 2 o 3) para el MVP: es código y casos de borde por un problema que el mensaje resuelve. Revisar si los tickets de soporte lo piden.
- Si un usuario cambia su email en Auth0, se actualiza en el siguiente request (los claims son la fuente).

**Librería**: `github.com/auth0/go-jwt-middleware/v3` (reemplaza la v2 citada en ADR-0002 y ADR-0010).

**Desarrollo local y tests**: un validador que acepta tokens firmados por una clave generada en el test, activado solo por una variable de entorno que el build de producción rechaza al arrancar.

### Consecuencias

- 👍 La API completa el usuario solo con el token.
- 👍 Email verificado garantizado por el proveedor, no por la API.
- 👎 Quien quiera usar los dos métodos de login no puede; tiene que elegir uno.
- 👎 La Action vive en Auth0: un error en ella bloquea todos los logins. Se versiona en Terraform y se prueba en el tenant de desarrollo antes de aplicarla.
