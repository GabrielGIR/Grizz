# Política de privacidad: pendientes antes de lanzar

La política está en la landing, en `/privacidad/` (texto en `landing/src/privacidad.ts`, decisión en [ADR-0034](../adr/0034-paginas-y-fuentes-propias-landing.md)). Se redactó el 21/12/2026 a partir de `docs/` y de la Ley 25.326, y la revisó un segundo agente contra las mismas fuentes. **No la revisó un abogado: hay que hacerlo antes de lanzar.**

El 24/12/2026 se comparó con la app ya construida y se corrigió lo que no coincidía: el borrado corre dos veces por semana, hay un aviso por email, las copias tardan hasta 35 días en desaparecer, las cotizaciones salen de tres fuentes, y qué guarda la app en el navegador.

## Datos que faltan

Van en el texto como `{{...}}`. La página los muestra como espacios a completar y `npm run build` los lista en cada corrida.

- `{{RAZON_SOCIAL}}`: Razón social (o nombre y apellido, si es persona humana) del responsable de la base de datos de Grizz
- `{{CUIT}}`: CUIT del responsable
- `{{DOMICILIO}}`: Domicilio legal del responsable (lo exige el art. 6 inc. b de la Ley 25.326)
- `{{EMAIL}}`: Email de contacto para consultas y para ejercer los derechos de acceso, rectificación y supresión
- `{{FECHA}}`: Fecha desde la que rige esta versión de la política
- `{{REGION_AUTH0}}`: País o región donde está el tenant de Auth0 (por ejemplo, Estados Unidos o la Unión Europea).

## Preguntas abiertas

Lo que `docs/` no define y la política necesita. Mientras no se decidan, el texto no lo afirma.

**Ya contestadas al construir** (se dejan abajo como se escribieron):

| Pregunta | Respuesta |
|----------|-----------|
| Región de las copias | `us-east-1`, Estados Unidos |
| Borrado de las copias | La regla borra también las versiones viejas. Con los tiempos de S3, hasta 35 días: el texto ya lo dice |
| Errores en los logs | Se guarda el mensaje de Postgres sin su `DETAIL`, que es donde vienen los valores cargados. API Gateway no guarda registros de acceso |
| Rectificación de email y nombre | Se cambian en Auth0 o en Google, y Grizz los toma al entrar. Cambiar el nombre desde la app es una [tarea pendiente](../plan-de-trabajo.md) |
| Cuenta en Auth0 | No se borra sola: `grizz-admin purgar` te manda la lista por email y se borra a mano ([guía](../guias/publicar.md)) |
| Visibilidad en el equipo | El dueño ve el email. Cada operación muestra el nombre de quien la hizo |
| Almacenamiento de la app | El token vive en memoria. El texto detalla el resto |
| Emails | Solo el aviso de borrado de los 150 días. Nada de publicidad |
| Estado del diseño | Comparado el 24/12/2026 |

**Falta decidir antes de contestar**: qué hacer ante un pedido formal de supresión. Hoy, si lo pide el dueño, la baja tarda 30 días, y la ley da 5 días hábiles.

- Región de Auth0: docs/ no dice dónde está el tenant. Agregué el marcador {{REGION_AUTH0}}: completarlo cuando se cree el tenant.
- Transferencia internacional (art. 12 de la Ley 25.326 y art. 12 del Decreto 1558/2001): la base y la API están en Brasil y las copias en EE.UU. Verificar con un abogado si la AAIP considera adecuados a esos países (Disposición 60-E/2016 y sus actualizaciones). Si no, ver si alcanza con un consentimiento expreso en el registro o si hacen falta cláusulas contractuales con los proveedores.
- Aviso previo (art. 6, «previamente»): decidir dónde se muestra el link a la política durante el registro (pantalla de Auth0) y si se pide aceptarla de forma explícita. La Disposición 10/2008 pide además las dos leyendas en los formularios donde se recolectan los datos: ponerlas también en la pantalla de registro.
- Región de las copias: docs/guias/backups.md:118 dice «por ejemplo us-east-1», mientras que docs/arquitectura/diseno-del-sistema.md:44 y backups.md:150 la dan por fijada. El texto dice «en Estados Unidos»: confirmarlo al crear el bucket.
- Borrado de las copias: el bucket tiene versionado (backups.md:119). Confirmar que la regla de ciclo de vida también borra las versiones anteriores (NoncurrentVersionExpiration) y los marcadores de borrado. Si no, los dumps duran más de 30 días y el texto queda falso.
- Historial de Neon: el texto dice que lo borrado puede seguir «en el historial de la base de datos» sin dar un plazo. Son 6 h en el plan gratuito (backups.md:51) y más en los pagos. Confirmar que, con el plan que se contrate, la ventana no supera los 30 días.
- Errores en los logs: ADR-0017:36 guarda el error completo de los 5xx. Verificar que esos errores no incluyan valores cargados por el usuario (por ejemplo, DETAIL: Key (...)=(...) de Postgres). Si los incluyen, filtrarlos o decirlo en la política. Confirmar también si API Gateway tiene activados registros de acceso con la IP.
- Nombre: ¿es obligatorio? docs/ no dice si el registro con email y contraseña lo pide (ADR-0016 solo lo pasa como claim, y en Auth0 el nombre de un usuario sin nombre suele ser su email). El art. 6 inc. c exige aclarar qué es obligatorio.
- Rectificación de email y nombre: los claims de Auth0 son la fuente (ADR-0016:42), así que una corrección hecha solo en la base se pisa en el siguiente pedido. Definir cómo se corrigen (en Auth0, en el perfil de Google o desde la app).
- Pedido de supresión frente a las copias inmutables: el art. 16 inc. 2 da 5 días hábiles para borrar, pero los dumps tienen Object Lock de 30 días (backups.md:105) y la baja desde la app tiene 30 días de gracia (RN-30). Definir qué se hace ante un pedido formal de supresión (¿borrado en la base sin esperar los 30 días?) y validar con un abogado que se justifica la retención en las copias.
- Ex miembros: un encargado o empleado dado de baja sigue figurando en lo que registró (mvp.md:135), y su usuario no se borra hasta que se borra el negocio (ADR-0018:48). Si pide la supresión, ¿se anonimizan su nombre y su email? El texto se apoya en el art. 16 inc. 5 para negarla cuando perjudica a terceros: confirmarlo.
- Cuenta en Auth0: la purga borra el usuario de la base (ADR-0018:48), pero docs/ no dice si también borra la cuenta en Auth0 (email, contraseña, perfil de Google). El texto ahora dice «de la base de Grizz». Si se automatiza el borrado en Auth0, decirlo.
- Datos de Google en Auth0: confirmar qué datos del perfil de Google guarda Auth0 (nombre, email, foto, idioma) y si se pueden limitar los scopes.
- Visibilidad dentro del equipo: docs/ no dice si el dueño ve el email de los miembros ni si encargados o empleados ven el nombre de quien registró cada operación (por ejemplo, en el reporte del día).
- Almacenamiento de la app: @auth0/auth0-react guarda datos en el navegador según cacheLocation y los refresh tokens, y Auth0 pone cookies de sesión en su dominio. El texto lo dice en general. Detallarlo cuando la app esté configurada, y aclarar si la app tiene analítica.
- Hosting de la landing: no está decidido (ADR-0019:34). Cuando se decida, ver si el servidor guarda registros de acceso con la IP y por cuánto tiempo, y confirmar que no agrega cookies.
- Pagos: el texto dice que usamos los datos del pago para activar el plan. docs/ no dice qué se guarda (comprobantes de transferencia, nombre, CUIT para facturar el plan), dónde ni por cuánto tiempo. Completar finalidad y plazo, y ver qué obligación fiscal fija la conservación.
- Emails: estrategia-precios.md:135 prevé avisar los cambios de precio por email, pero mvp.md:22 y diseno-del-sistema.md:60 dicen que el MVP no envía emails. El texto ya no fija canal ni plazo: ese compromiso va en los términos y condiciones. Decidir también si el email se va a usar para novedades o publicidad: si no, conviene decirlo; si sí, hace falta una forma de darse de baja.
- Soporte: definir qué servicio de email recibe lo que se manda a {{EMAIL}} (es otro encargado del tratamiento y puede estar fuera del país) y cuánto tiempo se guardan esos emails.
- Cesión de datos: docs/ no dice que Grizz no venda ni ceda datos, ni qué hace si los pide una autoridad. Decidir si se agrega «No vendemos tus datos» junto con la excepción por obligación legal (art. 11 inc. 3).
- Registro Nacional de Bases de Datos (art. 21): ¿la base está, o va a estar, inscripta ante la AAIP? Si se inscribe, se puede mostrar el número.
- Pedidos de derechos: definir cómo se acredita la identidad (por ejemplo, escribiendo desde el email de la cuenta).
- Leyenda de la AAIP: la segunda leyenda es la adaptación que se usa con la AAIP como órgano de control (Decreto 746/2017). El texto literal de la Disposición 10/2008 nombra a la DNPDP y tiene otra redacción. No pude comprobar el texto oficial: la red de esta sesión no llega a las fuentes. Confirmar con un abogado la redacción vigente y si conviene agregar los datos de contacto de la AAIP. Debe seguir diciendo «Agencia de Acceso a la Información Pública» y «25.326» para que pase el chequeo de landing/scripts/prerender.mjs:19.
- Edad mínima: docs/ no dice si hay una. Decidir si se exige ser mayor de 18 años.
- Aviso de cambios a la política: docs/ no define cómo se avisa. ¿Con un banner en la app, igual que los cambios de precio?
- Datos de terceros que carga el negocio (nombres de proveedores, descripciones libres, motivos de anulación): conviene que los términos y condiciones digan que Grizz los trata por cuenta del negocio (art. 25) y le pidan no cargar datos de compradores.
- GitHub Actions: los dumps pasan por los runners de GitHub (backup diario y prueba mensual de restauración). docs/ no dice en qué región corren. El texto nombra a GitHub sin dar una ubicación.
- Estado del diseño: diseno-del-sistema.md:4 es anterior al código. Antes de publicar, verificar que lo implementado coincida con lo que afirma la política (RLS y su test en CI, retención de logs, Object Lock, purga semanal).
- Docs desactualizados: backups.md:109, ADR-0014:67 y ADR-0017:35 todavía hablan de «clientes», que mvp.md:18 dejó fuera del MVP. ADR-0019:36 sigue diciendo que las fuentes vienen de Fontshare, aunque ADR-0034 lo cambió. El texto sigue a mvp.md y a ADR-0034.
