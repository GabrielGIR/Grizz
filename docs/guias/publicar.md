# Guía: poner Grizz en internet

> En este orden: **Neon** (la base) → **Auth0** (el ingreso) → **AWS** (la API y la app) → **dominio y emails**.
> Cada parte termina con una comprobación. No pases a la siguiente si no da bien.
> El porqué de cada decisión está en el [ADR-0032](../adr/0032-publicacion-y-operacion-en-aws.md).

**Nadie siguió todavía esta guía de punta a punta**, porque hacen falta tus cuentas. Lo que se pudo ensayar en una compu está ensayado; lo que no, está en la [sección 8](#8-lo-que-todavía-no-se-probó). Si un paso no coincide con lo que ves, anotalo acá.

---

## Antes de empezar

- El código tiene que estar en **`main`**: AWS solo le abre la puerta a esa rama. Cómo se junta `mvp` con `main` está en el [plan de trabajo](../plan-de-trabajo.md#cómo-se-junta-con-main).
- Un lugar para guardar claves (Bitwarden, 1Password o similar). Van a ser unas ocho. **Ninguna va al repo ni a un chat.**
- Docker Desktop abierto. Vamos a usar el `psql` que viene en la imagen de la base local.
- Tiempo: calculá una tarde. El dominio y los emails pueden tardar días en verificarse.

---

## 1. Neon: la base de datos

### 1.1 Crear el proyecto

1. En [console.neon.tech](https://console.neon.tech), proyecto nuevo: Postgres **17**, región **AWS São Paulo** (`sa-east-1`). La región no se puede cambiar después.
2. **Roles** → agregar `app_migraciones`. Este sí se crea desde la consola. Guardá su clave.
3. **Databases** → agregar `grizz`, con dueño **`app_migraciones`**.

### 1.2 Armar las direcciones

Neon te da una dirección con esta forma, y hay dos versiones de cada una:

```
postgresql://ROL:CLAVE@ep-algo-123.sa-east-1.aws.neon.tech/grizz?sslmode=require          ← directa
postgresql://ROL:CLAVE@ep-algo-123-pooler.sa-east-1.aws.neon.tech/grizz?sslmode=require   ← con pooler
```

Vas a terminar con cuatro. Guardalas con estos nombres:

| Nombre | Rol | Cuál | Quién la usa |
|--------|-----|------|--------------|
| `BASE_DATOS_ADMIN_URL` | `app_migraciones` | Directa | Migraciones y `grizz-admin` |
| `BASE_DATOS_BACKUP_URL` | `app_backup` | Directa | El backup diario |
| `base-datos-api` | `app_api` | **Con pooler** | La API |
| `base-datos-externos` | `app_datos` | **Con pooler** | La tarea del dólar y la inflación |

### 1.3 Crear los otros tres roles

**Nunca desde la consola**: Neon les daría permiso para saltear RLS, y un negocio podría ver los datos de otro. Se crean con el script.

Inventá tres claves largas, solo con letras y números (un símbolo rompe la dirección). Después, con la base local levantada:

```powershell
docker compose exec base psql "LA_BASE_DATOS_ADMIN_URL" -v ON_ERROR_STOP=1 -v clave_api=CLAVE1 -v clave_backup=CLAVE2 -v clave_datos=CLAVE3 -f /infra/sql/roles.sql
```

**Si falla en la última línea**, con `permission denied to grant role "pg_read_all_data"`, Neon no deja dar ese permiso. Lo anterior ya quedó hecho; reemplazá solo esa línea por esto, **antes** de crear las tablas:

```powershell
docker compose exec base psql "LA_BASE_DATOS_ADMIN_URL" -c "ALTER DEFAULT PRIVILEGES GRANT SELECT ON TABLES TO app_backup" -c "ALTER DEFAULT PRIVILEGES GRANT SELECT ON SEQUENCES TO app_backup"
```

### 1.4 Crear las tablas

```powershell
cd api
$env:BASE_DATOS_ADMIN_URL = "LA_BASE_DATOS_ADMIN_URL"
go run ./cmd/grizz-admin migrar
Remove-Item Env:BASE_DATOS_ADMIN_URL
```

La última línea importa: mientras esa variable exista, **`grizz-admin` trabaja sobre la base de verdad**, no sobre la tuya.

### ✔️ Comprobar

```powershell
docker compose exec base psql "LA_BASE_DATOS_ADMIN_URL" -c "SELECT rolname, rolbypassrls FROM pg_roles WHERE rolname LIKE 'app_%' ORDER BY 1"
```

| Rol | `rolbypassrls` tiene que dar | Si no |
|-----|------------------------------|-------|
| `app_api` | **`f`** | **Pará.** Los negocios no estarían aislados. Borrá el rol y crealo con el script |
| `app_datos` | `f` | Lo mismo |
| `app_backup` | `t` | El backup saldría incompleto |
| `app_migraciones` | `t` | `grizz-admin` no vería ningún negocio |

Y que la API, sin decir quién pregunta, no vea nada (tiene que dar `0`):

```powershell
docker compose exec base psql "LA_DE_base-datos-api" -c "SELECT count(*) FROM negocios"
```

---

## 2. Auth0: quién entra

En [manage.auth0.com](https://manage.auth0.com), un *tenant* nuevo. La región de Estados Unidos es la más cercana de las gratuitas. **Anotá cuál elegiste**: la política de privacidad la tiene que nombrar.

### 2.1 La API

**Applications → APIs → Create API**

| Campo | Valor |
|-------|-------|
| Name | Grizz |
| Identifier | `https://api.grizz`. No es una dirección que exista: es un nombre, y **no se puede cambiar** |
| Signing Algorithm | RS256 |

En sus *Settings*, prendé **Allow Offline Access**. Sin eso, la sesión se corta a cada rato.

### 2.2 La app

**Applications → Create Application → Single Page Application**. En *Settings*:

| Campo | Valor (separados por coma) |
|-------|----------------------------|
| Allowed Callback URLs | `http://localhost:5174` |
| Allowed Logout URLs | `http://localhost:5174` |
| Allowed Web Origins | `http://localhost:5174` |
| Refresh Token Rotation | Prendido |

En el paso 3 se agrega la dirección de verdad a las tres listas.

### 2.3 La regla de ingreso

**Actions → Library → Create Action**, con el disparador *Login / Post Login*. Pegá esto, *Deploy*, y después arrastrala al flujo en **Actions → Triggers → post-login**:

```js
exports.onExecutePostLogin = async (event, api) => {
  // Sin esto, cualquiera podría registrarse con el email de otra persona.
  if (!event.user.email_verified) {
    api.access.deny('Verificá tu email antes de entrar: te mandamos un link cuando te registraste.');
    return;
  }
  // La API lee estos dos datos del token. Los nombres tienen que ser exactamente estos.
  api.accessToken.setCustomClaim('https://grizz/email', event.user.email);
  // Quien se registra con contraseña no tiene nombre: Auth0 repite el email.
  if (event.user.name && event.user.name !== event.user.email) {
    api.accessToken.setCustomClaim('https://grizz/nombre', event.user.name);
  }
};
```

Si te olvidás de arrastrarla al flujo, nadie puede entrar: la API rechaza un token sin email.

### 2.4 Lo demás

- **Español**: Settings → Languages, español por defecto.
- **Google**: Authentication → Social. Auth0 trae claves de prueba, que muestran un cartel de advertencia y fallan en producción. Hay que crear las propias en Google Cloud ([pasos de Auth0](https://marketplace.auth0.com/integrations/google-social-connection)).
- **Emails**: los que manda Auth0 sin configurar nada son para probar y tienen un límite bajo. Se cambia en el paso 5.
- **El nombre de quien se registra con contraseña**: Auth0 solo deja agregar ese campo al formulario si tenés un dominio propio conectado a Auth0 ([documentación](https://auth0.com/docs/customize/login-pages/universal-login/customize-signup-and-login-prompts)). Hasta entonces, esas personas figuran con su email.

### ✔️ Comprobar, en tu compu

La API, en una terminal (con la base local, no la de Neon):

```powershell
cd api
$env:AUTH0_DOMINIO = "tu-tenant.us.auth0.com"; $env:AUTH0_AUDIENCIA = "https://api.grizz"
go run ./cmd/api
```

La app: creá `client/.env.local` (git lo ignora) y corré `npm run dev`:

```
VITE_AUTH0_DOMAIN=tu-tenant.us.auth0.com
VITE_AUTH0_CLIENT_ID=el Client ID de la aplicación
VITE_AUTH0_AUDIENCE=https://api.grizz
```

1. Registrate con email y contraseña. **Antes** de verificarlo tiene que decir «Verificá tu email antes de entrar».
2. Verificalo y entrá. Tiene que ofrecerte crear un negocio.
3. Recargá la página: seguís adentro.
4. Salí y entrá con Google, con **otro** email.

En `localhost`, Auth0 pregunta si autorizás a la app. En la dirección de verdad no aparece.

Para volver al ingreso sin contraseña, borrá `.env.local` y abrí otra terminal para la API.

---

## 3. AWS: la API y la app

### 3.1 La cuenta

1. Creala y activá **MFA en el usuario root**. Ese usuario no se usa más.
2. En IAM, creá un usuario para vos con la política `AdministratorAccess`, MFA y una clave de acceso.
3. Instalá [AWS CLI](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html) y [Terraform](https://developer.hashicorp.com/terraform/install) 1.10 o más nuevo.
4. `aws configure`, con esa clave y la región `sa-east-1`. Probalo: `aws sts get-caller-identity`.

### 3.2 Lo primero: dónde guardar todo

```powershell
cd infra/bootstrap
terraform init
terraform apply
```

Leé el plan antes de decir que sí. Anotá las cuatro salidas.

Queda un archivo `terraform.tfstate` en esa carpeta. Git lo ignora: **guardá una copia con tus claves**. Es la única parte cuyo estado no vive en AWS, porque es la que crea el lugar donde vive el resto.

### 3.3 Las conexiones a la base

```powershell
aws ssm put-parameter --region sa-east-1 --type SecureString --name /grizz/prod/base-datos-api --value "LA_DE_base-datos-api"
aws ssm put-parameter --region sa-east-1 --type SecureString --name /grizz/prod/base-datos-externos --value "LA_DE_base-datos-externos"
```

Para cambiar una más adelante, lo mismo con `--overwrite`. Después publicá de nuevo: la API la lee solo al arrancar.

### 3.4 GitHub

En el repo: **Settings → Secrets and variables → Actions**.

| Variables | Valor | Cuándo |
|-----------|-------|--------|
| `AWS_CUENTA` | La salida `cuenta_de_aws` | Ahora. **Desde acá, el backup y la purga empiezan a correr solos** |
| `AUTH0_DOMINIO`, `AUTH0_CLIENTE`, `AUTH0_AUDIENCIA` | Los del paso 2 | Ahora |
| `CONTACTO` | A dónde te escriben para pagar: un email o un WhatsApp | Ahora |
| `URL_API`, `ID_AMPLIFY` | Las salidas del paso 3.6 | Después |
| `EMAIL_REMITENTE` | `Grizz <no-responder@tu-dominio>` | En el paso 5 |

| Secretos | Valor | Cuándo |
|----------|-------|--------|
| `BASE_DATOS_ADMIN_URL`, `BASE_DATOS_BACKUP_URL` | Las directas del paso 1 | Ahora |
| `SMTP_USUARIO`, `SMTP_CLAVE` | Las salidas de Terraform | En el paso 5 |

La tarea **Tareas** (avisar y purgar) va a fallar hasta el paso 5, porque no tiene con qué mandar emails. Está bien: antes de avisar no se borra a nadie, y faltan meses para que haya algo que borrar.

### 3.5 La primera imagen

La Lambda no se puede crear sin una imagen. **Actions → Publicar → Run workflow**, marcando **Solo subir la imagen**. Al terminar, el resumen dice su dirección completa: copiala.

### 3.6 Todo lo demás

```powershell
cd infra/prod
copy terraform.tfvars.ejemplo terraform.tfvars      # completalo; git lo ignora
terraform init -backend-config="bucket=EL_BUCKET_DEL_ESTADO"
terraform apply
```

- Copiá `url_de_la_api` e `id_de_amplify` a las variables `URL_API` e `ID_AMPLIFY` de GitHub.
- Agregá `url_de_la_app` a las tres listas de Auth0 (paso 2.2), sin barra al final.
- AWS te manda un email para confirmar los avisos. **Si no lo confirmás, no te llega ninguna alarma.**

### 3.7 Publicar

**Actions → Publicar → Run workflow**, sin marcar nada. Corre todos los controles, las migraciones, la API y la app.

### ✔️ Comprobar

1. `curl.exe https://LA_URL_DE_LA_API/healthz` responde.
2. `curl.exe -i https://LA_URL_DE_LA_API/v1/me` da `401`. Nadie entra sin token.
3. Abrí la app, registrate, creá un negocio, cargá un producto con stock y vendelo.
4. Traé el dólar y la inflación: `aws lambda invoke --region sa-east-1 --function-name grizz-datos-externos --payload "{}" salida.json`. Tiene que decir `StatusCode: 200` **sin** `FunctionError`. En Inicio aparecen los dólares.
5. Actions → **Backup** → Run workflow. Después, **Restauración** → Run workflow. Si las dos dan verde, el backup sirve.
6. En CloudWatch → Alarms, al día siguiente, las tres que empiezan con `grizz-falta-` tienen que estar en OK. Las de cotización y purga pueden arrancar en alarma hasta que corran por primera vez.

---

## 4. El dominio (cuando lo tengas)

Un `.com.ar` se compra en [nic.ar](https://nic.ar), que no deja cargar registros DNS: solo delegar el dominio en otro servicio. Cloudflare lo hace gratis.

Va en dos pasadas, porque AWS primero comprueba que el dominio es tuyo:

1. En `terraform.tfvars`, poné `dominio = "tudominio.com.ar"` y `terraform apply`.
2. Con `terraform output registros_dns` ves qué cargar. Copialos en tu servicio de DNS, **sin el proxy** de Cloudflare (la nube gris).
3. Esperá unos minutos, poné `dominio_verificado = true` y `terraform apply`.
4. Mirá `registros_dns` de nuevo: aparecieron los de `api.` y `app.`. Cargalos.
5. Cambiá `URL_API` en GitHub por `https://api.tudominio.com.ar`, agregá `https://app.tudominio.com.ar` a las tres listas de Auth0, y publicá.

Si el dominio ya tenía un registro SPF (un `TXT` que empieza con `v=spf1`), no agregues otro: sumá `include:amazonses.com` al que está.

---

## 5. Los emails (necesitan el dominio)

1. En la consola de SES, región São Paulo, pedí **salir del sandbox**. Tarda uno o dos días; hasta entonces solo se puede escribir a direcciones verificadas.
2. `terraform output smtp_usuario` y `terraform output -raw smtp_clave`: van a los secretos `SMTP_USUARIO` y `SMTP_CLAVE`.
3. La variable `EMAIL_REMITENTE`: `Grizz <no-responder@tudominio.com.ar>`. AWS solo deja mandar desde esa casilla.
4. En Auth0, **Branding → Email Provider → SMTP**: servidor `email-smtp.sa-east-1.amazonaws.com`, puerto `587`, la misma casilla y las mismas credenciales.

✔️ Actions → **Tareas** → Run workflow da verde, y el email de verificación de Auth0 llega desde tu dominio.

---

## 6. El día a día

### Cobrar y activar un plan

Los planes se cobran por fuera. `grizz-admin` trabaja sobre la base de verdad solo si definís `BASE_DATOS_ADMIN_URL` en esa terminal (como en 1.4).

```powershell
go run ./cmd/grizz-admin pendientes                              # quién eligió un plan y espera
go run ./cmd/grizz-admin activar-plan EL_ID pro 2027-01-31       # vence es el último día pago
```

**Al renovar, si paga sucursales extra, poné siempre `-sucursales N`** con el total. Sin esa opción se usan las que el dueño acaba de elegir, y si no eligió nada, solo las que incluye el plan: ahí el comando rechaza el pago si tiene más abiertas.

### Publicar un cambio

Se junta en `main` y se corre **Publicar**. Una migración tiene que andar también con el código viejo, porque conviven unos minutos. Para borrar una columna, primero publicá el código que ya no la usa, y en otra publicación la migración que la saca.

**Si cambiás algo de la API en Terraform** (memoria, una variable), corré `terraform apply` **y después Publicar**. Sin lo segundo el cambio no llega: el alias `prod` sigue en la versión anterior.

### Volver atrás

La API, en segundos. El comando exacto queda en el resumen de cada publicación:

```powershell
aws lambda update-alias --region sa-east-1 --function-name grizz-api --name prod --function-version LA_ANTERIOR
```

La app: en la consola de Amplify, *Redeploy this version* sobre la anterior. La base **no** vuelve atrás; por eso las migraciones tienen que ser compatibles.

### Cuando llega un aviso

| Email | Qué hacer |
|-------|-----------|
| Una alarma `grizz-…` | La descripción dice por dónde empezar |
| «Cuentas para borrar en Auth0» | User Management → Users, buscá cada una por `user_id:"…"` y borrala. Es lo que falta para cumplir con el borrado de datos |
| Un workflow falló (lo manda GitHub) | Abrilo y mirá el paso en rojo |

### Buscar qué le pasó a alguien

Cuando algo falla de nuestro lado, la app muestra un código de 8 letras y números. En CloudWatch → Logs Insights, grupo `/aws/lambda/grizz-api`:

```
fields @timestamp, msg, ruta, estado, error
| filter request_id like /^EL_CODIGO/
```

### Un negocio demasiado grande para exportar

La app avisa si pasa de 4,5 MB. Se saca a mano, sin tope: `go run ./cmd/grizz-admin exportar EL_ID datos.zip`. Mandáselo **solo** al email del dueño, que figura en `grizz-admin estado EL_ID`.

### Si se pierde la base

[Guía de backups](backups.md#44-restaurar-de-verdad).

---

## 7. Cuánto cuesta

Sin clientes, casi nada: Neon, Auth0, GitHub y la mayor parte de AWS entran en lo gratuito, y S3, ECR y CloudWatch suman centavos. Hay una alarma si el mes va a pasar los US$10 (`presupuesto_usd`).

Lo que se paga seguro es el dominio. **Lo primero que se va a quedar corto es Neon**: su plan gratuito duerme la base cuando nadie la usa, y el primer pedido después de un rato tarda unos segundos.

---

## 8. Lo que todavía no se probó

| Qué | Qué se hizo en su lugar | Qué puede pasar |
|-----|-------------------------|-----------------|
| Terraform en una cuenta de verdad | El plan completo se arma en el CI contra un AWS simulado | Que AWS rechace algún valor. Se corrige y se vuelve a correr `apply` |
| Los workflows que tocan AWS | Se revisó su sintaxis; la imagen se construye y arranca en el CI | Que a un rol le falte un permiso: el error dice cuál |
| Auth0 de verdad | La app y la API se probaron contra un Auth0 simulado | Alguna opción que cambió de nombre o de lugar |
| Que Neon deje dar `pg_read_all_data` | La alternativa de 1.3 está probada en un Postgres 17 | Se usa la alternativa |
| Las direcciones del dólar y del INDEC | Los tests usan respuestas de ejemplo | Que cambió una dirección o un campo. Está todo en `api/internal/nucleo/externos/` |
| Las consultas detrás del pooler de Neon | — | Si aparece `prepared statement … does not exist`, agregá `&default_query_exec_mode=exec` a la dirección |
