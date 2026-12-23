# Revisión del backend — 21/12/2026

> Segunda revisión completa de la documentación del backend: ADR 0001 a 0018, [diseño del sistema](../arquitectura/diseno-del-sistema.md), [requisitos del MVP](../requisitos/mvp.md), guías de [RLS](../guias/rls.md), [permisos por plan](../guias/permisos-por-plan.md) y [backups](../guias/backups.md), y la [estrategia de precios](../negocio/estrategia-precios.md).
> Todavía no hay código. Por eso cada hallazgo es un error de diseño o un hueco que conviene cerrar **antes** de escribir la parte afectada.
> Cada hallazgo indica dónde corregirlo. Los que se apoyan en datos externos que no pude verificar desde acá están marcados **(verificar)**.

## Resumen

| Severidad | Cantidad | Qué significa |
|-----------|---------:|---------------|
| 🔴 Crítico | 9 | Bloquea un flujo, pierde datos o abre un agujero de seguridad. Corregir antes del paso que lo toca |
| 🟠 Importante | 14 | Resultado incorrecto en casos reales, o costo u operación mal estimados |
| 🟡 Menor | 12 | Inconsistencias entre documentos, detalles de implementación |
| ❓ Decisión de negocio | 7 | Huecos en las reglas que no se pueden resolver con un criterio técnico |

**Lo que está bien** (y no cambiaría): monolito modular, RLS con `FORCE` y FK compuestas, stock como movimientos + saldo con un único punto de escritura, el orden de bloqueo de ADR-0013, la idempotencia por UUID del cliente, `numeric` y decimales como `string` en el contrato, la purga fuera de la API, el pago manual en el MVP y la separación entre plan (`402`) y rol (`403`). La base del diseño es sólida. Los problemas están en los bordes: estados de la suscripción, permisos por columna y límites de AWS.

**Pendiente cerrado**: la afirmación de ADR-0015 de que `oapi-codegen` no valida la entrada **es correcta**. Su README lo dice explícitamente («The generated code that oapi-codegen produces has some validation for some incoming data… However, this leaves a lot of validation that needs to be done») y remite al middleware. Pero el mismo README trae una trampa nueva: ver C-9.

---

## 🔴 Críticos

**Estado al 21/12/2026**

| # | Estado |
|---|--------|
| C-1 | ✅ Resuelto en [ADR-0023](../adr/0023-estado-suscripcion-y-solo-lectura.md): el dueño elige qué sucursales archiva y a quién da de baja al bajar de plan, también con la cuenta vencida |
| C-2 | ✅ Resuelto en [ADR-0023](../adr/0023-estado-suscripcion-y-solo-lectura.md): el estado se calcula |
| C-3 | ✅ Resuelto en [ADR-0025](../adr/0025-permisos-por-columna.md): `UPDATE` por columna en todas las tablas |
| C-4 | ✅ Resuelto en [ADR-0023](../adr/0023-estado-suscripcion-y-solo-lectura.md) y la guía de permisos: filtrar siempre por negocio |
| C-5 | ⏳ Sin decidir: material de estudio en la [bibliografía](../guias/bibliografia.md), sección 11 |
| C-6 | 📝 Documentado como riesgo conocido en el [diseño](../arquitectura/diseno-del-sistema.md), sección 11; se actúa si pasa |
| C-7 | ✅ [ADR-0029](../adr/0029-emails-ses-aviso-de-borrado.md): SES para Auth0 y para el aviso de borrado (23/12/2026) |
| C-8 | ✅ Resuelto en el diseño, sección 5 |
| C-9 | ✅ Resuelto en [ADR-0024](../adr/0024-versiones-minimas-validacion.md) |

### C-1. Una cuenta vencida no puede cumplir la condición para bajar de plan

- **Dónde**: RN-28, RN-29, CU-22; [guía de permisos](../guias/permisos-por-plan.md), sección 4 («Solo lectura tras la prueba»).
- **Problema**: Una cuenta vencida solo permite leer, exportar y elegir plan. Si el dueño elige un plan más chico, RN-29 rechaza el cambio hasta que archive sucursales o dé de baja usuarios, pero archivar y dar de baja son escrituras y reciben `402`.
- **Caso**: La prueba (con permisos de Pro) termina con 2 sucursales y 4 empleados. El dueño quiere Básico: `409` "te sobran 1 sucursal y 2 usuarios". Intenta archivar una sucursal: `402`. No tiene salida, y la primera venta posible se pierde.
- **Propuesta**: Agregar a las excepciones del modo solo lectura: archivar una sucursal, dar de baja a un miembro, revocar una invitación y cancelar la baja de la cuenta. Ninguna crea datos ni da valor sin pagar.

### C-2. El estado `vencida` se guarda, pero ningún proceso lo actualiza

- **Dónde**: diseño, sección 6 (`negocios.estado`); ADR-0018 (purga: «`estado = vencida` hace más de 180 días»); RN-28.
- **Problema**: Ningún documento dice quién pasa un negocio a `vencida` ni cuándo. Además, «vencida hace 180 días» necesita la fecha del cambio de estado, y esa fecha no existe en el modelo.
- **Consecuencia**: Si el estado no se actualiza, la purga nunca borra nada y RN-28 no se cumple. Si se actualiza al leer, aparece un estado distinto según quién consulte.
- **Propuesta**: No guardar el estado. Calcularlo con una función pura: `vence = max(prueba_hasta, plan_vence_en)`, `vencida = ahora ≥ vence`, `días vencida = ahora − vence`. Lo usan el middleware, `GET /me/permisos`, el aviso de los 150 días y la purga. Guardar solo `baja_solicitada_en`.

### C-3. Cualquier usuario puede escribir el plan, la prueba y el estado en `negocios`

- **Dónde**: diseño, sección 6 (`negocios`: `app_api` tiene `SELECT, INSERT, UPDATE` sin restricción de columnas); ADR-0014 (política de `negocios`: `UPDATE` con `id = app.negocio_id`).
- **Problema**: La política permite que cualquier miembro del negocio, incluido un empleado, actualice su fila. Y `app_api` puede escribir `plan`, `plan_vence_en` y `prueba_hasta`. Solo el código impide que alguien se extienda la prueba o se active un plan. Para las ventas, ADR-0014 ya resolvió esto con permisos por columna, pero no lo aplicó a la tabla que define lo que se cobra.
- **Propuesta**:
  ```sql
  GRANT INSERT (id, nombre, zona_horaria, creado_por) ON negocios TO app_api;
  GRANT UPDATE (nombre, baja_solicitada_en) ON negocios TO app_api;
  -- prueba_hasta con DEFAULT now() + interval '30 days'; plan y plan_vence_en solo los escribe grizz-admin
  ```
  Aplicar lo mismo a `membresias` (`UPDATE` solo de `baja_en`) y a `invitaciones` (`UPDATE` solo de `usada_en`, `usada_por`, `revocada_en`). Agregar a la guía de RLS el test «`UPDATE negocios SET plan = 'pro'` como `app_api` da `permission denied`».

### C-4. El conteo de usuarios para el límite del plan cuenta membresías de otros negocios

- **Dónde**: [guía de permisos](../guias/permisos-por-plan.md), «Límites bajo concurrencia» (cuenta `baja_en IS NULL AND rol <> 'dueno'` sin filtrar por negocio); diseño, sección 5, «Invitación».
- **Problema**: La política `membresias_ver` deja ver las membresías del negocio actual **y todas las del usuario actual** (`usuario_id = app.usuario_id`). Al aceptar una invitación, el usuario actual es el invitado. Si ya es empleado en otros negocios, esas membresías entran en el conteo.
- **Caso**: Un Básico con dueño + 1 empleado invita a alguien que trabaja en otros 2 negocios. El conteo da 3 en vez de 1, y la invitación se rechaza con `402`.
- **Propuesta**: Toda consulta a `membresias` filtra `WHERE negocio_id = $1` explícitamente. RLS es la segunda barrera, no el filtro. Agregar este caso al test 11 del diseño.

### C-5. La exportación de datos supera los límites de respuesta de Lambda

- **Dónde**: RN-31, CU-23; ADR-0011 y ADR-0017 (respuesta síncrona por API Gateway, timeout de 25 s).
- **Problema**: Una invocación síncrona de Lambda devuelve como máximo **6 MB**. El CSV de «todas las tablas» de un negocio con un año de ventas pasa ese tamaño con facilidad: unas 30.000 líneas de venta a 150 bytes ya son 4,5 MB, sin contar movimientos ni pagos. Además debe terminar en 25 s. HTTP API no admite la respuesta en *streaming* de Lambda.
- **Consecuencia**: El dueño que más usa el producto es justo el que no puede exportar, y la promesa «nunca quedás rehén de tus datos» falla.
- **Propuesta**: Exportar a S3: la API arma un ZIP con un CSV por tabla, lo sube a un bucket privado con vencimiento de 24 h y devuelve una URL prefirmada. Si tarda más de lo que permite un request, se procesa de forma asincrónica con una invocación de la misma Lambda. Aplica también a Excel (Pro). Es un cambio a ADR-0011 y ADR-0015, y conviene registrarlo en un ADR.

### C-6. La concurrencia reservada de 10 puede no poder configurarse en una cuenta nueva **(verificar)**

- **Dónde**: ADR-0017, «Concurrencia reservada: 10».
- **Problema**: AWS exige dejar sin reservar una parte mínima de la cuota de concurrencia de la cuenta, y las cuentas nuevas suelen tener una cuota baja. Si es así, reservar 10 hace fallar el `terraform apply` del paso 1.
- **Propuesta**: Pedir el aumento de cuota de concurrencia de Lambda en `sa-east-1` como parte de `infra/bootstrap/`, antes del primer apply. Hasta tenerlo, limitar la concurrencia con el throttling de API Gateway (que ya existe) en lugar de la reservada.

### C-7. Auth0 manda emails, y su proveedor incluido no sirve para producción **(verificar)**

- **Dónde**: ADR-0010 y ADR-0016 (verificación de email obligatoria, recuperación de contraseña); requisitos y diseño («Envío de emails: No»).
- **Problema**: El login con email y contraseña depende de dos emails que manda Auth0: verificación y recuperación de contraseña. Según la documentación de Auth0, el proveedor de email incluido es solo para pruebas y tiene un límite bajo por hora. Si se lanza así, parte de los registros nunca reciben la verificación, y ADR-0016 les niega el acceso.
- **Propuesta**: Configurar en Auth0 un proveedor propio (Amazon SES en `sa-east-1`, con el dominio verificado con SPF, DKIM y DMARC) desde Terraform. Aclarar en los requisitos que «sin emails» significa que Grizz no manda emails propios, aunque sí hay emails de autenticación. Aunque sea poco frecuente, esos emails pueden dejar a alguien sin poder entrar.

### C-8. Anular una venta concurrente con una devolución puede pasar las dos

- **Dónde**: diseño, sección 5 («Anular una venta: `UPDATE ventas … WHERE anulado_en IS NULL` y sin devoluciones»); RN-16, RN-17.
- **Problema**: En `READ COMMITTED`, cuando un `UPDATE` espera un bloqueo y después vuelve a evaluar su `WHERE`, una subconsulta como `NOT EXISTS (SELECT … FROM devoluciones)` puede no ver la devolución que se confirmó mientras esperaba. Por otro lado, ninguna regla dice que una devolución deba rechazarse si la venta ya está anulada.
- **Caso**: El encargado anula la venta mientras el dueño registra una devolución de la misma venta. Las dos se confirman y el stock reingresa dos veces.
- **Propuesta**: Las dos operaciones empiezan con `SELECT … FROM ventas WHERE id = $1 FOR UPDATE`. Después, en sentencias separadas que ven los datos confirmados, la anulación verifica que no haya devoluciones y la devolución verifica que `anulado_en IS NULL`. Agregar esa regla a RN-16 y el caso al test 10.

### C-9. El doble decodificado de JSON permite saltear la validación del contrato

- **Dónde**: ADR-0015 (middleware `nethttp-middleware` delante de `strict-server`).
- **Problema**: El README de `oapi-codegen` lo advierte: el middleware decodifica el cuerpo para validarlo y el handler lo decodifica otra vez. `encoding/json` no distingue mayúsculas en los nombres de campo, así que `{"rol":"empleado","ROL":"dueno"}` se valida como `empleado` y llega al handler como `dueno`, sin pasar por las restricciones del esquema.
- **Propuesta**: Fijar en ADR-0015 `nethttp-middleware` ≥ v1.3.1, `kin-openapi` ≥ v0.151.0 y `oapi-codegen/runtime` ≥ v1.8.0, que conservan el valor validado por defecto, y no activar `DiscardValidatedValue`. Agregar un test con un cuerpo que repita una clave con otra capitalización. Una segunda trampa del mismo README: si el spec declara `security`, el middleware llama a `AuthenticationFunc`. Como el JWT ya lo valida `go-jwt-middleware`, hay que pasar `openapi3filter.NoopAuthenticationFunc` explícitamente.

---

## 🟠 Importantes

**Estado al 22/12/2026**

| # | Estado |
|---|--------|
| I-1 | ✅ [ADR-0026](../adr/0026-ids-del-cliente-y-venta-idempotente.md) y diseño, sección 5 |
| I-2 | ✅ [ADR-0026](../adr/0026-ids-del-cliente-y-venta-idempotente.md): UUID v7 a ±10 minutos; orden por `(creado_en, id)` |
| I-3 | ✅ CU-12: el empleado no manda precios |
| I-4 | ✅ RN-16 |
| I-5 | ✅ Por la decisión D-1 (precios por sucursal) |
| I-6 | ✅ CU-09: el ajuste positivo entra al costo promedio vigente |
| I-7 | ✅ Diseño, sección 4, y matriz de roles |
| I-8 | ✅ RN-27: se sigue el MVP, prueba sin tarjeta y una por persona (22/12/2026) |
| I-9 | ✅ Diseño, sección 6: único solo entre membresías activas |
| I-10 | ✅ RN-08 y CU-05 |
| I-11 | ✅ RN-33 y CU-05: sucursales contratadas |
| I-12 | ✅ Por la decisión D-2 (RN-32) |
| I-13 | ✅ [ADR-0027](../adr/0027-tareas-programadas-reintentos-y-avisos.md); las fuentes de respaldo hay que verificarlas |
| I-14 | ✅ [ADR-0027](../adr/0027-tareas-programadas-reintentos-y-avisos.md): la purga avisa al administrador y él borra en Auth0 |

**I-8, resuelto el 22/12/2026** (se siguió el MVP). Planteo original: la respuesta fue «la prueba gratuita va con tarjeta de crédito y usuario». Hoy `PRODUCT.md`, la [estrategia de precios](../negocio/estrategia-precios.md) y la landing dicen «prueba **sin tarjeta**», y el MVP no cobra con tarjeta (el pago es manual, CU-22). Pedir tarjeta obliga a integrar Mercado Pago en el MVP.

### I-1. El orden de la venta idempotente contradice el esquema

- **Dónde**: diseño, sección 5, pasos 1 y 2.
- **Problema**: El paso 1 inserta la venta y el paso 2 obtiene el número, pero `numero` y `total` son `NOT NULL`. Si el `INSERT` va al final, una venta repetida ya descontó stock antes de detectar el duplicado.
- **Propuesta**: (a) calcular precios y total, que son solo lecturas; (b) incrementar el contador; (c) `INSERT` de la cabecera `ON CONFLICT (id) DO NOTHING`. Si no insertó, `ROLLBACK`, que también deshace el contador, y devolver la venta existente; (d) descontar stock e insertar líneas y pagos. Un reintento que llega mientras el primero sigue en curso queda esperando en el índice de la PK hasta que el primero confirma, así que nunca se descuenta dos veces.
- **Además**: si el mismo `id` llega con otro cuerpo, hoy se devuelve la venta existente sin aviso. Guardar un hash del cuerpo y responder `422` si no coincide.

### I-2. Los UUID que genera el cliente rompen el orden por tiempo

- **Dónde**: ADR-0009 («ordenados por tiempo»), ADR-0015 (idempotencia con el UUID del cliente; paginación por `id`).
- **Problema**: Un UUID v7 lleva la hora del reloj del dispositivo que lo genera. Un celular con la hora corrida, o un cliente que manda un v4, desordena los listados y la paginación, y anula la ventaja de insertar al final del índice.
- **Propuesta**: Validar en el borde que el `id` sea versión 7 y que su marca de tiempo esté dentro de ±10 minutos de la hora del servidor; si no, `422`. Paginar por `(creado_en, id)`, no solo por `id`.

### I-3. El empleado recibe `403` cuando cambia un precio de lista

- **Dónde**: CU-12 («un empleado que manda un precio distinto del de lista sin promoción: `403`»).
- **Problema**: Si el encargado aplica un aumento masivo mientras el empleado tiene la venta abierta, el empleado manda el precio viejo sin haber hecho nada indebido.
- **Propuesta**: El empleado no manda precio: el servidor usa el de lista. Si el cliente manda `precio_esperado` (o un total) y no coincide, responder `409 precio_actualizado` con los precios nuevos, para todos los roles. El `403` queda solo para un `precio_manual` enviado por un empleado.

### I-4. Las devoluciones parciales pierden centavos

- **Dónde**: RN-16 (se reintegra «lo efectivamente cobrado por esa cantidad»).
- **Caso**: Una línea de 3 unidades cobrada a $100 se devuelve en tres veces: $33,33 × 3 = $99,99. El centavo restante queda como venta y el reporte del día no cierra.
- **Propuesta**: Reintegro = `round(total_línea × cant_devuelta / cant_vendida)`, salvo cuando la devolución completa lo que faltaba de la línea: en ese caso, `total_línea − ya_reintegrado`. Es la misma técnica que RN-15. Agregar el caso al test 9.

### I-5. El encargado de una sucursal modifica precios de todas

- **Dónde**: matriz de roles («el encargado y el empleado operan solo sobre su sucursal») contra el modelo (precio en `variantes`, por negocio; promociones por negocio).
- **Problema**: Los productos, los precios de lista, las promociones y las categorías son de todo el negocio. Un encargado de la sucursal A que aplica un aumento masivo cambia los precios de B, que no maneja.
- **Propuesta**: Decidirlo (ver D-1). Las opciones son: (a) aceptarlo y escribirlo en la matriz, o (b) que el encargado solo pueda crear productos y promociones de su sucursal, lo que necesita precio por sucursal y es un cambio grande. Recomiendo (a) para el MVP.

### I-6. El ajuste positivo del encargado puede falsear el costo promedio

- **Dónde**: CU-09 («un ajuste positivo pide costo»); matriz (el encargado no ve el costo promedio).
- **Problema**: El encargado tiene que escribir un costo que no puede ver. Si escribe $1 o $1.000.000, el promedio cambia para todas las ventas futuras, y es un número que nadie revisa.
- **Propuesta**: El ajuste positivo entra **al costo promedio vigente**, sin pedir costo. Si el stock es 0 y no hay promedio, solo el dueño puede ajustar, y con costo. Para meter mercadería con costo nuevo está la compra.

### I-7. Las respuestas filtran costos a quien no debe verlos

- **Dónde**: matriz (empleado y encargado no ven costos); `venta_lineas.costo_unitario`; CU-16 (el comprobante devuelve «los datos de la venta» a todos los roles).
- **Problema**: Si `GET /v1/ventas/{id}` usa el mismo esquema para todos los roles, el empleado recibe `costo_unitario` en cada línea, y lo mismo pasa con `costo_promedio` en el stock. El front no debe ser quien esconde un dato.
- **Propuesta**: Esquemas separados en el contrato (`VentaLinea` y `VentaLineaConCosto`) o campos que el servidor omite según el rol, decididos en un solo lugar. Agregar al test 7: «como empleado, ninguna respuesta contiene `costo`».

### I-8. Un usuario puede encadenar pruebas gratis

- **Dónde**: CU-01; ADR-0014 (`app_api` puede insertar negocios sin límite).
- **Problema**: Cada negocio nuevo trae 30 días de Pro. Un usuario puede crear un negocio por mes y no pagar nunca, y como la importación CSV del alta es gratis, mudar sus datos le cuesta poco.
- **Propuesta**: Un usuario puede ser dueño de **un** negocio con prueba. El segundo negocio arranca sin prueba, en solo lectura hasta que elige un plan. Se controla al crear el negocio, con un conteo bloqueado por la fila del usuario.

### I-9. Un empleado dado de baja no puede volver

- **Dónde**: diseño, sección 6 (`membresias`: `UNIQUE (negocio_id, usuario_id)` y baja con `baja_en`); CU-03 («si ya pertenece: `409`»).
- **Problema**: La fila dada de baja sigue ocupando la restricción única. Un empleado que se va y vuelve no puede aceptar una invitación nueva.
- **Propuesta**: Índice único parcial `UNIQUE (negocio_id, usuario_id) WHERE baja_en IS NULL`. Volver crea una membresía nueva, y la historia queda.

### I-10. Una sucursal archivada sigue teniendo empleados e invitaciones

- **Dónde**: RN-08 (solo exige stock en cero), RN-25.
- **Problema**: Archivar una sucursal no dice qué pasa con sus empleados, que siguen pudiendo vender en ella, ni con las invitaciones pendientes. Tampoco con el stock que reingresa a ella por una anulación o una devolución posterior.
- **Propuesta**: Para archivar, exigir además cero miembros activos y revocar las invitaciones pendientes. Una devolución sobre una venta de una sucursal archivada reingresa el stock en la sucursal que elija quien la registra.

### I-11. El cobro de las sucursales extra no tiene dónde guardarse

- **Dónde**: guía de permisos, sección 5 («Pro → se crea y se suma al cobro»); CU-05; cobro manual (CU-22).
- **Problema**: Con el pago manual nada «se suma al cobro». No hay una columna que diga cuántas sucursales pagó el negocio, así que un Pro puede crear 10 sucursales y pagar una. Tampoco está definido si la prueba permite crear sucursales extra.
- **Propuesta**: `negocios.sucursales_contratadas`, que fija `grizz-admin activar-plan`. Crear una sucursal por encima de ese número responde `402` con «pedí una sucursal extra». Durante la prueba, 1 sucursal (la de Pro sin extras).

### I-12. La ganancia está mal para un Responsable Inscripto

- **Dónde**: RN-02 (todo con IVA incluido, Grizz no separa IVA); RN-19.
- **Problema**: Para un monotributista, el IVA es parte del costo y la cuenta es correcta. Para un Responsable Inscripto, el IVA de las ventas no es ingreso y el de las compras no es costo: la «ganancia real» aparece inflada en aproximadamente la diferencia de IVA. Como es la promesa central del producto, el error no pasaría desapercibido.
- **Propuesta**: Para el MVP, decir en el alta y en la landing que los números son «con IVA incluido, pensados para monotributistas». Guardar `negocios.condicion_iva` desde el día uno, para poder separar el IVA más adelante sin migrar datos. Ver D-2.

### I-13. Las cotizaciones que no se guardan un día se pierden **(verificar)**

- **Dónde**: ADR-0018 (una corrida diaria; alarma a las 72 h; «sin cotizaciones anteriores al lanzamiento»).
- **Problema**: Si dolarapi.com falla el día de la corrida, ese día se pierde para siempre: la alarma avisa cuando ya no se puede recuperar.
- **Propuesta**:
  1. Política de reintentos en EventBridge Scheduler y una segunda corrida a las 23:00.
  2. Para el oficial, la API de Estadísticas Cambiarias del BCRA da historial por rango de fechas y sirve como fuente de respaldo y para rellenar huecos **(verificar el endpoint)**.
  3. Para el blue, ArgentinaDatos (`api.argentinadatos.com`, del mismo autor que dolarapi) publica historial **(verificar)**. Si lo tiene, resuelve también «sin datos antes del lanzamiento».

### I-14. La purga corre en el mismo mecanismo que ADR-0018 descartó por no ser confiable

- **Dónde**: ADR-0018 (purga semanal en GitHub Actions); guía de backups, trampa 6.
- **Problema**: ADR-0018 descarta GitHub Actions para las cotizaciones porque GitHub puede desactivar los workflows programados, pero usa GitHub Actions para la purga, sin alarma. Si se apaga, los datos de quien pidió la baja no se borran, que es justo lo que la política de privacidad le va a prometer.
- **Propuesta**: La purga publica la métrica `PurgaOk`, con una alarma si falta 8 días. La alarma necesita `treat_missing_data = breaching` (ver M-2). Además, la purga debe borrar los usuarios de Auth0 que quedan sin membresías, por la API de administración: borrar solo la fila de `usuarios` deja el email y el nombre en Auth0.

---

## 🟡 Menores

**Estado al 22/12/2026**: todos resueltos.

| # | Dónde quedó |
|---|-------------|
| M-1, M-3, M-4, M-7, M-9, M-10 | [ADR-0028](../adr/0028-ajustes-menores-revision.md) |
| M-2 | [ADR-0027](../adr/0027-tareas-programadas-reintentos-y-avisos.md) (`treat_missing_data = breaching`) |
| M-5 | Diseño, sección 5: el token va en el fragmento del link |
| M-6 | CU-23: celdas con `'` adelante |
| M-8 | Diseño, sección 10: «Verificar antes de construir» |
| M-11 | Guía de backups, trampas 7 a 9 |
| M-12 | Índice de ADR: 0002 modificada por 0016, y nota sobre las menciones a clientes y caja |

| # | Dónde | Hallazgo | Corrección |
|---|-------|----------|------------|
| M-1 | ADR-0007 | La lista de `tipo` de `movimientos_stock` no tiene `devolucion`, que el diseño sí usa | Agregarlo, con un ADR o una nota en el diseño (los ADR aceptados no se editan) |
| M-2 | ADR-0017, ADR-0018 | Las alarmas por métrica faltante (`BackupOk`, `CotizacionOk`) no saltan nunca si no se configura `treat_missing_data = breaching`: quedan en `INSUFFICIENT_DATA` | Escribirlo en ADR-0017 o en el Terraform del paso 1 |
| M-3 | ADR-0011, ADR-0017 | Una instancia de Lambda atiende un request por vez: un pool de 4 conexiones por instancia es de más. Además, tras un congelamiento quedan conexiones muertas | `MaxConns` 2, `MaxConnIdleTime` corto y reintento ante un error de conexión al empezar la transacción (antes de escribir nada) |
| M-4 | ADR-0017 | Un token inválido igual invoca la Lambda: un flood sin autenticar cuesta invocaciones | Activar el *JWT authorizer* nativo de HTTP API (valida `iss`, `aud` y firma antes de invocar) y mantener la validación en Go |
| M-5 | Diseño, sección 5 | El link `app.dominio/invitacion/<negocio>.<token>` lleva el secreto en la ruta, así que queda en el historial y en los logs del hosting | Ponerlo en el fragmento (`/invitacion#<negocio>.<token>`), que no llega al servidor, y agregar `Referrer-Policy: no-referrer` |
| M-6 | CU-23, RN-31 | Exportación a CSV: un nombre de producto como `=HYPERLINK(...)` se ejecuta cuando el dueño abre el archivo en Excel (inyección de fórmulas) | Anteponer `'` a las celdas que empiezan con `=`, `+`, `-`, `@`, tabulación o retorno de carro (OWASP CSV Injection) |
| M-7 | ADR-0018 | `cotizaciones_dolar` e `ipc_mensual` con `INSERT WITH CHECK (true)` para `app_api`: un bug en cualquier endpoint puede escribir cotizaciones falsas para todos los negocios | Que la tarea programada use un rol propio (`app_datos`) con `INSERT`, y `app_api` solo `SELECT` |
| M-8 | ADR-0014 | La tabla dice que el `BYPASSRLS` de `app_migraciones` es «heredable». En Postgres, los atributos de rol **no** se heredan por membresía: si Neon no le pone el atributo al rol mismo, las migraciones de datos vuelven a afectar 0 filas. El test de CI está bien igual, porque mira el rol y sus grupos | Agregar a «verificar en Neon»: `SELECT rolbypassrls FROM pg_roles WHERE rolname = 'app_migraciones'` debe dar `true` |
| M-9 | ADR-0015 | Dice que la importación CSV «entra en 30 s», pero el timeout de la Lambda es de 25 s (ADR-0017). Y el patrón de `Monto` admite negativos, que no valen para precios ni costos | Corregir a 25 s; esquemas `MontoPositivo` y `Monto` separados |
| M-10 | ADR-0013 | `orden` es una identity: si alguien le sube el `CACHE`, cada conexión reserva su propio rango y el orden deja de reflejar el bloqueo | Dejar escrito «`CACHE 1`, no cambiar» en la migración |
| M-11 | Guía de backups | La trampa 7 habla de «datos personales (clientes)», que ya no existen, y la numeración salta del 6 al 9 | Hablar de los datos de los usuarios y los proveedores, y renumerar |
| M-12 | ADR README, ADR-0001, ADR-0014 | El índice no marca 0002 como modificada por 0016. 0001 todavía nombra `clientes` y «caja», y 0014 nombra `clientes` | Agregar un ADR corto de «limpieza» que diga que esas menciones no rigen, o una nota al pie del índice |

---

## ❓ Decisiones de negocio pendientes

Se suman a los cuatro supuestos que ya estaban marcados en los requisitos.

**Respondidas el 21/12/2026** (incorporadas a los [requisitos](../requisitos/mvp.md) y al [diseño](../arquitectura/diseno-del-sistema.md)):

| # | Decisión |
|---|----------|
| D-1 | **No**: el encargado cambia precios y promociones solo de su sucursal. El precio de lista pasa a ser **por sucursal** (tabla `precios`); las promociones llevan `sucursal_id` (RN-12, RN-13) |
| D-2 | **Los dos**: el dueño elige monotributista o Responsable Inscripto al crear el negocio y puede cambiarlo. Para RI, la ganancia va sin IVA (RN-32) |
| D-3 | Se anula **hasta fin del mes de la venta**; después, devolución (RN-17) |
| D-4 | **Sí**: quien crea el 2x1 elige si combina variantes (RN-13) |
| D-5 | **Un solo descuento por línea**: el de medio de pago va solo a las líneas sin otra promoción ni precio manual (RN-14, RN-15). En el repo no había una regla que dijera que no se acumulan; RN-14 permitía uno por línea y otro por medio de pago |
| D-6 | **Pendiente**: el límite del CSV de Básico frente al de Pro está en el vault y falta copiarlo. En el repo solo figura un límite único (2 MB, 5.000 filas) |
| D-7 | El empleado ve **todas las ventas de su sucursal**, no las de otras |

Lo que sigue es el planteo original de cada pregunta.

| # | Pregunta | Por qué importa | Propuesta por defecto |
|---|----------|-----------------|------------------------|
| D-1 | ¿El encargado puede cambiar precios y promociones que afectan a **todas** las sucursales? (I-5) | Los precios son del negocio, no de la sucursal | Sí, y se escribe en la matriz |
| D-2 | ¿Grizz es solo para monotributistas en el MVP? (I-12) | La ganancia de un Responsable Inscripto sale inflada | Sí, y se dice en el alta y en la landing |
| D-3 | **Anular una venta de un mes ya cerrado**: hoy la venta desaparece de ese mes y el dashboard pasado cambia, mientras que una devolución cuenta en el mes en que se hace. Es inconsistente, y contradice «el dashboard histórico no cambia» (ADR-0008) | El dueño ve cambiar un mes que ya había cerrado | Solo se anula en el mismo día; después, se registra una devolución |
| D-4 | **2x1 (RN-13)**: con «una promoción por línea», una línea es una sola variante y todas sus unidades valen lo mismo, así que «las gratis son las más baratas» no tiene efecto. ¿El 2x1 combina variantes distintas (un talle S y un talle M)? | Si combina variantes, la promoción abarca varias líneas y choca con RN-14 | Que combine variantes del mismo producto o categoría, como excepción escrita a «una por línea» |
| D-5 | ¿Se **acumulan** la promoción de la línea y el descuento por medio de pago? ¿Y el descuento por medio de pago sobre una línea con precio manual? | Cambia el total de cualquier venta con promoción | Se acumulan, salvo en las líneas con precio manual |
| D-6 | ¿Qué cuenta como la «importación del alta» gratis y qué como la importación de Pro? | Un Básico podría reimportar todos los meses | La primera importación es gratis; las siguientes son de Pro |
| D-7 | ¿El empleado ve todas las ventas de su sucursal o solo las suyas? La matriz no lo dice, y el comprobante (CU-16) lo necesita | Define qué devuelve `GET /v1/ventas` | Las de su sucursal del día |

---

## Legal (fuera del backend, para tener en cuenta)

- **Transferencia internacional de datos (Ley 25.326, art. 12)** **(verificar con un abogado)**: Neon está en Brasil, los backups en Estados Unidos y Auth0 también. Hay que ver si esos países están en la lista de la AAIP de países con protección adecuada. Si no están, la política de privacidad necesita el consentimiento del usuario o cláusulas contractuales.
- **Registro de bases de datos** ante la AAIP: la ley lo exige para las bases con datos personales, y la de usuarios (email, nombre) lo es.
- **Proveedores**: si un proveedor es una persona física, su nombre es un dato personal. Es poco, pero entra en la política.
- **Derecho de supresión**: hoy solo se borra el negocio entero. Un empleado que pide borrar sus datos no tiene cómo hacerlo, porque sus ventas quedan «a su nombre» (CU-04). Se puede resolver reemplazando su nombre y email por «usuario dado de baja» y conservando el ID.

---

## Capacidad y costo

- **Almacenamiento de Neon**: con la carga estimada del diseño (100.000 operaciones por día y unas 5 filas por operación), se generan del orden de 100 MB por día. El plan gratuito de Neon tiene un tope de almacenamiento por proyecto de menos de 1 GB **(verificar el número actual)**, así que la carga estimada lo llena en semanas. Eso no cambia el diseño, pero «≈ US$0» solo vale hasta los primeros clientes. Conviene escribir en el diseño a partir de cuántos negocios se pasa a un plan pago y cuánto cuesta.
- **Dashboard**: filtrar por rango (`creado_en >= $inicio AND creado_en < $fin`, con los límites calculados en Go en la zona del negocio), no con `date_trunc(... AT TIME ZONE ...)` sobre la columna, que no usa el índice.
- **`EnUsuario`**: actualizar el email solo si cambió (`WHERE email IS DISTINCT FROM $2`), para no escribir en cada request. Si dos requests llegan a la vez con un `sub` nuevo, el segundo choca con el índice único: usar `ON CONFLICT (auth0_sub) DO NOTHING` y volver a leer.

---

## Cambios sugeridos al orden de construcción

- **Paso 1**: agregar el aumento de la cuota de Lambda (C-6), SES para Auth0 (C-7), los permisos por columna (C-3) y las versiones mínimas de las librerías de validación (C-9).
- **Paso 2**: crear un negocio ya arranca la prueba y CU-05 ya aplica límites, así que el catálogo de planes, `PlanEfectivo` y el estado calculado (C-2) tienen que existir en el paso 2, no en el 8. En el paso 8 quedan la activación, bajar de plan y el modo solo lectura con sus excepciones (C-1).
- **Paso 11**: la exportación necesita el diseño con S3 (C-5) antes de empezar.

## Próximos pasos

1. Que decidas D-1 a D-7 y los cuatro supuestos que ya estaban.
2. Escribir los ADR que salen de esta revisión: estado de la suscripción calculado y excepciones del modo solo lectura (C-1, C-2); permisos por columna (C-3); exportación por S3 (C-5); emails de autenticación (C-7).
3. Corregir el diseño, la guía de permisos y la de backups (I-1, I-2, C-4, M-1, M-11).
4. Verificar lo marcado **(verificar)** antes del paso del orden de construcción que lo necesita.
