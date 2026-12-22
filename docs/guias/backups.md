# Guía de estudio: backups de PostgreSQL

> Alternativas para respaldar la base y el plan elegido para este proyecto.
> Decisión: **`pg_dump` diario a S3 desde GitHub Actions, con un test mensual de restauración** (sección 4).

---

## 1. Conceptos antes de elegir

| Concepto | Significado | Pregunta que responde |
|----------|-------------|------------------------|
| **RPO** (*Recovery Point Objective*) | Cuántos datos aceptás perder | "Si se rompe ahora, ¿vuelvo a ayer o a hace 5 minutos?" |
| **RTO** (*Recovery Time Objective*) | Cuánto tardás en volver a funcionar | "¿Cuánto tiempo está caído el sistema?" |
| **Regla 3-2-1** | 3 copias, en 2 medios distintos, 1 fuera del sitio | "¿Qué pasa si se cae todo el proveedor?" |
| **Backup ≠ réplica** | Una réplica copia también los errores: un `UPDATE` sin `WHERE` se replica al instante | "¿Puedo volver a **antes** del error?" |
| **Inmutabilidad** | Copias que nadie puede borrar ni modificar durante un período, ni siquiera con credenciales robadas | "¿Un atacante puede borrar los backups?" |
| **Test de restauración** | Un backup que nunca se restauró no está probado | "¿Sé que funciona?" |

Qué protege cada cosa en este proyecto:

- **Contra errores de la aplicación** (bug que corrompe saldos): la restauración a un momento exacto de Neon (ventana corta) y los dumps diarios.
- **Contra un error humano** (borrar el proyecto de Neon, `terraform destroy`): los dumps en S3, **en otra cuenta o región**.
- **Contra un incidente del proveedor**: los dumps en S3, fuera de Neon.
- **Lo que no está en la base**: las contraseñas viven en Auth0 y no se respaldan. Si se perdiera el tenant, la configuración se recrea con Terraform y los usuarios vuelven a registrarse con el mismo email. Sus datos y membresías siguen en la base, pero los `sub` de Auth0 cambian: hace falta un script que reasigne `usuarios.auth0_sub` por email (si no, [ADR-0016](../adr/0016-identidad-usuarios-auth0.md) los rechaza por email duplicado). Riesgo aceptado: es un escenario raro.

---

## 2. Alternativas

### 2.1 Backup lógico: `pg_dump` / `pg_restore` ✅ (elegida)

Exporta el contenido como SQL o en formato *custom* comprimido.

```bash
pg_dump "$URL" --format=custom --no-owner --file=backup.dump
pg_restore --dbname="$URL_DESTINO" --no-owner backup.dump
```

- 👍 Funciona contra cualquier Postgres, incluido uno administrado sin acceso al disco (Neon).
- 👍 Portable entre versiones y proveedores: también sirve para migrar a RDS.
- 👍 Se puede restaurar una sola tabla (`pg_restore --table`).
- 👎 RPO = frecuencia del dump (diario → hasta 24 h de pérdida si no hay otra capa).
- 👎 Con bases grandes se vuelve lento; no es el caso de este proyecto.

### 2.2 Restauración a un momento exacto (PITR) con archivado de WAL

Postgres escribe cada cambio en el WAL (*write-ahead log*). Un **backup base** más **todos los WAL** posteriores permiten volver a cualquier segundo.

- 👍 RPO de segundos.
- 👎 Requiere acceso a la configuración del servidor (`archive_command`). En un servicio administrado lo hace el proveedor.
- En **Neon**, esto es la restauración de *branches* a un momento dado, con una ventana de historia que depende del plan: **6 horas en el gratuito** (diciembre 2026, [history window](https://neon.com/docs/introduction/history-window)). Un error descubierto al día siguiente ya no se puede deshacer con esto.

### 2.3 Herramientas de backup físico: pgBackRest, WAL-G, Barman

Automatizan los backups base, el archivado de WAL, la compresión, el cifrado y la retención hacia S3 u otros destinos.

- 👍 Estándar de la industria para Postgres autoadministrado.
- 👎 **No aplican a Neon ni a RDS**: necesitan acceso al sistema de archivos del servidor.
- Para estudiar: si algún día el proyecto corre su propio Postgres (VM o Kubernetes), esto reemplaza a 2.1.

### 2.4 Snapshots del proveedor

- **Neon**: branches (copias instantáneas *copy-on-write*) y restauración dentro de la ventana de historia.
- **RDS**: backups automáticos con PITR (hasta 35 días), snapshots manuales y **AWS Backup** con copias entre cuentas y regiones.
- 👍 Cero código, RTO bajo.
- 👎 Viven **dentro** del mismo proveedor (no cumplen el "1 fuera del sitio").

### 2.5 Replicación lógica a otra base

Publicación y suscripción hacia un Postgres en otro proveedor.

- 👍 RTO casi nulo: hay una base lista para tomar el lugar.
- 👎 **No es un backup**: replica también los borrados y la corrupción.
- 👎 Más infraestructura que pagar y mantener.

### 2.6 Exportación de datos por negocio (nivel aplicación)

Un CSV o Excel por negocio, que el usuario descarga.

- 👍 Portabilidad para el cliente (y obligatorio para el modo solo lectura: nunca queda rehén).
- 👎 **No es un backup del sistema**: no incluye usuarios, membresías ni consistencia entre tablas.

### Comparación

| Opción | RPO | RTO | Fuera del proveedor | Funciona con Neon | Costo |
|--------|-----|-----|----------------------|-------------------|-------|
| **`pg_dump` a S3** | 24 h | Minutos a horas | ✅ | ✅ | Centavos |
| PITR de Neon | Segundos (dentro de la ventana de 6 h) | Minutos | ❌ | ✅ | Según plan |
| pgBackRest / WAL-G | Segundos | Minutos | ✅ | ❌ | Infraestructura propia |
| Snapshots de RDS / AWS Backup | Minutos | Minutos | Con copia entre cuentas | ❌ | Bajo |
| Replicación lógica | Segundos | Segundos | ✅ | ✅ | Otra base |
| Exportación por negocio | — | — | ✅ | ✅ | Bajo |

**Combinación del proyecto**: PITR de Neon (errores recientes, RPO bajo) + `pg_dump` diario a S3 en **otra región** (desastres, 3-2-1) + exportación por negocio (portabilidad).

---

## 3. Trampas

| # | Trampa | Cómo se evita |
|---|--------|---------------|
| 1 | **`pg_dump` y RLS**: con RLS forzado ([guía de RLS](rls.md)), incluso el dueño está sujeto a las políticas. `pg_dump` por defecto falla si RLS filtraría filas, y con `--enable-row-security` exportaría solo una parte | Rol dedicado `app_backup` con `BYPASSRLS` y el rol predefinido `pg_read_all_data` (solo lectura), creado por SQL en `infra/sql/roles.sql` ([ADR-0014](../adr/0014-roles-y-endurecimiento-rls.md)) |
| 2 | Usar el endpoint con **pooler** | Usar la URL **directa** (sin `-pooler`) |
| 3 | Versión de `pg_dump` menor que la del servidor | Cliente de la misma versión mayor que Neon (17, ver [diseño del sistema](../arquitectura/diseno-del-sistema.md), sección 9). Si se cambia la versión de Neon, actualizar los dos workflows |
| 4 | Backups en la **misma** cuenta, región y credenciales que producción | Bucket en otra región, con **Object Lock en modo compliance**: ni un administrador ni un `terraform destroy` pueden borrar un dump antes de 30 días. El rol de CI solo puede **escribir** (`s3:PutObject`) |
| 5 | Nunca probar la restauración | Job mensual automático (sección 4.3) |
| 6 | GitHub desactiva los workflows programados de repos públicos sin actividad durante 60 días. Si se apaga el backup, se apaga también el test de restauración: ninguno de los dos avisa | El backup publica la métrica `BackupOk` en CloudWatch; una alarma avisa por email si falta 26 h ([ADR-0017](../adr/0017-observabilidad-y-operacion.md)) |
| 7 | Datos personales en los backups: email y nombre de los usuarios, y nombres de proveedores que sean personas | Cifrado, acceso mínimo y retención acotada (30 días). En Argentina rige la Ley 25.326 de Protección de Datos Personales. Grizz no guarda datos de compradores |
| 8 | Cron en UTC | `0 6 * * *` = 03:00 en Argentina (UTC−3) |
| 9 | Restaurar en un Postgres que no tiene los roles de producción (`app_api`, `app_backup`, `app_datos`) | `pg_restore --no-owner --no-privileges`: sin eso, los `GRANT` fallan |

---

## 4. El plan concreto

### 4.1 Bucket S3

- En **otra región** (por ejemplo `us-east-1`; la base está en `sa-east-1`).
- **Bloqueo de acceso público**, cifrado del lado del servidor (SSE-S3 o SSE-KMS) y **versionado**.
- **Regla de ciclo de vida**: se borra a los 30 días.
- **S3 Object Lock** en modo *compliance* por 30 días (trampa 4). Se activa al crear el bucket; no se puede desactivar.
- Todo definido en Terraform ([ADR-0012](../adr/0012-terraform.md)).

### 4.2 Backup diario (GitHub Actions)

```yaml
name: backup-diario
on:
  schedule:
    - cron: "0 6 * * *"   # 03:00 Argentina
  workflow_dispatch:

permissions:
  id-token: write          # OIDC hacia AWS, sin claves fijas
  contents: read

jobs:
  backup:
    runs-on: ubuntu-latest
    steps:
      - name: Instalar pg_dump 17
        run: |
          sudo apt-get install -y postgresql-common
          sudo /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y
          sudo apt-get install -y postgresql-client-17

      - uses: aws-actions/configure-aws-credentials@v4
        with:
          role-to-assume: ${{ secrets.AWS_ROLE_BACKUP }}   # solo s3:PutObject en el bucket
          aws-region: us-east-1

      - name: Dump
        env:
          DATABASE_URL: ${{ secrets.NEON_BACKUP_URL }}     # endpoint directo, rol app_backup
        run: /usr/lib/postgresql/17/bin/pg_dump "$DATABASE_URL" --format=custom --no-owner --file=backup.dump

      - name: Subir a S3
        run: aws s3 cp backup.dump "s3://${{ vars.BUCKET_BACKUPS }}/diario/$(date -u +%F).dump"

      - name: Avisar que el backup terminó   # la alarma salta si esta métrica falta 26 h
        run: aws cloudwatch put-metric-data --region sa-east-1 --namespace Grizz --metric-name BackupOk --value 1
```

El rol `AWS_ROLE_BACKUP` necesita también `cloudwatch:PutMetricData`.

### 4.3 Test mensual de restauración

Un segundo workflow (`cron: "0 7 1 * *"`) que:

1. Descarga el dump más reciente (con un rol de solo lectura del bucket).
2. Levanta un `postgres:17` como *service container* y corre `pg_restore --no-owner --no-privileges` (trampa 9).
3. Ejecuta controles:
   - Las tablas principales tienen filas.
   - **Invariante de stock**: `SUM(movimientos_stock.cantidad) = stock.cantidad` para todo (negocio, sucursal, variante) ([ADR-0007](../adr/0007-stock-movimientos-saldo.md)).
   - Toda venta no anulada tiene líneas y su total coincide con la suma de las líneas.
4. Si algo falla, el workflow falla y GitHub te avisa por mail.

Así medís también el **RTO real**: cuánto tarda la restauración.

---

## 5. Bibliografía

**PostgreSQL**

- [Backup and Restore (capítulo completo)](https://www.postgresql.org/docs/current/backup.html)
- [pg_dump](https://www.postgresql.org/docs/current/app-pgdump.html) (fijate en `--enable-row-security`) y [pg_restore](https://www.postgresql.org/docs/current/app-pgrestore.html)
- [Continuous Archiving and Point-in-Time Recovery](https://www.postgresql.org/docs/current/continuous-archiving.html)
- [Roles predefinidos (`pg_read_all_data`)](https://www.postgresql.org/docs/current/predefined-roles.html)

**Herramientas**

- [pgBackRest](https://pgbackrest.org/), [WAL-G](https://github.com/wal-g/wal-g), [Barman](https://pgbarman.org/)

**Proveedores**

- Neon, [Branching](https://neon.com/docs/introduction/branching)
- AWS, [S3 Object Lock](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html) y [ciclo de vida de objetos](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lifecycle-mgmt.html)
- AWS, [Backup y restauración en RDS](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/CHAP_CommonTasks.BackupRestore.html)
- GitHub, [OIDC con AWS](https://docs.github.com/en/actions/deployment/security-hardening-your-deployments/configuring-openid-connect-in-amazon-web-services)

**Principios**

- Google SRE Book, [Data Integrity: What You Read Is What You Wrote](https://sre.google/sre-book/data-integrity/): por qué lo que importa es la restauración, no el backup.
- Backblaze, [The 3-2-1 Backup Strategy](https://www.backblaze.com/blog/the-3-2-1-backup-strategy/)
