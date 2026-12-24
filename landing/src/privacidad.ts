// The privacy policy's words (Ley 25.326), drawn from docs/ and checked against it and against the law.
// Placeholders in {{...}} are the owner's data, still missing from the repo: the page shows them as blanks and the build lists them.
// Before launch: fill them in, settle the open questions in docs/negocio/politica-privacidad.md, and have a lawyer read it.

export const PENDIENTES: Record<string, string> = {
  RAZON_SOCIAL: 'razón social',
  CUIT: 'CUIT',
  DOMICILIO: 'domicilio',
  EMAIL: 'email de contacto',
  FECHA: 'fecha',
  REGION_AUTH0: 'región de Auth0',
}

export const INTRO = 'Qué datos guarda Grizz, para qué los usa, quién más los trata, cuánto tiempo los guarda y qué podés pedirnos.'
export const VIGENCIA = 'Vigente desde el {{FECHA}}.'

export const SECCIONES: { id: string; titulo: string; parrafos: string[] }[] = [
  {
    id: "en-pocas-palabras",
    titulo: "En pocas palabras",
    parrafos: [
      "Esta política explica qué datos guarda Grizz, para qué los usa, quién más los trata, cuánto tiempo los guarda y qué podés pedirnos. Vale para la app de Grizz y para este sitio. Cuando decimos «Grizz» o «nosotros», hablamos de {{RAZON_SOCIAL}}.",
      "Para darte acceso guardamos tu email y tu nombre. Para calcular tus números guardamos lo que cargás de tu negocio: productos, stock, compras, ventas y gastos.",
      "Grizz no tiene una sección de clientes, así que no te pide datos de tus compradores. Tampoco guarda tu contraseña: la guarda Auth0, el servicio con el que iniciás sesión.",
      "Tus datos se guardan fuera de Argentina, en servicios de Amazon Web Services, Neon y Auth0.",
      "Este sitio no usa cookies, ni analítica, ni formularios.",
      "Si sos dueño, exportás todos los datos de tu negocio cuando quieras. Si pedís la baja, los datos del negocio se borran pasados 30 días y pueden seguir hasta 35 días más en las copias de seguridad.",
      "Podés pedirnos ver, corregir o borrar tus datos escribiendo a {{EMAIL}}.",
    ],
  },
  {
    id: "quien-es-responsable",
    titulo: "Quién es responsable",
    parrafos: [
      "El responsable de tus datos es {{RAZON_SOCIAL}}, CUIT {{CUIT}}, con domicilio en {{DOMICILIO}}.",
      "Tus datos están en la base de datos de usuarios y negocios de Grizz, que administra {{RAZON_SOCIAL}}.",
      "Para cualquier consulta sobre tus datos, escribinos a {{EMAIL}}.",
    ],
  },
  {
    id: "que-datos-guardamos",
    titulo: "Qué datos guardamos",
    parrafos: [
      "Tu cuenta. Tu email, tu nombre, el identificador que te asigna Auth0, un identificador propio de Grizz y la fecha en que empezaste a usarlo.",
      "Tu lugar en cada negocio. A qué negocios pertenecés, con qué rol (dueño, encargado o empleado), en qué sucursal trabajás si no sos el dueño y, si te dieron de baja, desde cuándo. Si entraste con un link de invitación, queda registrado que lo usaste vos.",
      "Lo que hacés. Cada operación (una venta, una compra, un gasto, un ajuste de stock, una anulación) queda registrada con su fecha y a nombre de quien la hizo. Si te dan de baja de un negocio, lo que registraste sigue a tu nombre.",
      "Tu negocio. Por ejemplo, su nombre y su zona horaria, sus sucursales, categorías, productos, stock, compras, ventas, devoluciones, promociones y gastos, y el estado de tu plan. Si querés, también el nombre de tus proveedores. Lo que se archiva o se anula sigue guardado.",
      "Registros técnicos. La API anota cada pedido que recibe: qué se pidió, cómo terminó, cuánto tardó y los identificadores internos tuyo y de tu negocio. No anota el contenido de lo que mandás ni tus credenciales. Cuando algo falla, anota también el detalle del error para poder corregirlo.",
      "Lo que no guardamos. Datos de tarjetas: el plan se paga por fuera de la app, por transferencia o con un link de Mercado Pago. Tu contraseña, que guarda Auth0. Grizz tampoco tiene clientes ni cuenta corriente, así que no te pide datos de tus compradores. Si escribís datos de otras personas en un campo libre, como la descripción de un gasto o el nombre de un proveedor, los guardamos como cualquier otro dato de tu negocio.",
    ],
  },
  {
    id: "para-que-los-usamos",
    titulo: "Para qué los usamos",
    parrafos: [
      "Para darte acceso: reconocerte cuando iniciás sesión y comprobar que tu email está verificado.",
      "Para que tu equipo funcione: saber en qué negocios estás y qué podés ver y hacer en cada uno. Por ejemplo, encargados y empleados no ven los costos promedio, los márgenes ni la ganancia.",
      "Para calcular tus números: la ganancia del mes, el margen por producto y por categoría y, en Pro, la ganancia ajustada por inflación y en dólares.",
      "Para administrar tu plan: la prueba de 30 días, el pago, el vencimiento, el modo de solo lectura y el borrado de las cuentas vencidas o dadas de baja.",
      "Para escribirte sobre tu cuenta o tu plan cuando haga falta, por ejemplo para avisarte que tus datos están por borrarse o que cambia un precio.",
      "Para responder lo que nos escribas, incluidos los pedidos sobre tus datos.",
      "Para que Grizz funcione bien y sea seguro: encontrar errores con los registros técnicos y hacer copias de seguridad.",
      "No usamos tus datos para fines distintos de estos.",
    ],
  },
  {
    id: "que-es-obligatorio",
    titulo: "Qué es obligatorio y qué pasa si no lo das",
    parrafos: [
      "Para tener una cuenta necesitás un email, y tenés que verificarlo: sin email no podés registrarte, y sin verificarlo no podés entrar.",
      "Si el email está mal escrito, no vas a poder verificarlo ni entrar. Si ese email ya tiene cuenta con otro método (Google, o email y contraseña), tenés que entrar con el que usaste la primera vez.",
      "Para crear un negocio, tenés que darle un nombre y una zona horaria. La zona horaria define dónde corta cada día y cada mes en tus números.",
      "El nombre del proveedor es opcional: podés registrar una compra sin él.",
      "Si cargás mal un dato del negocio, tus números van a salir mal. Las ventas, las compras y los gastos no se editan: lo que se cargó mal se anula, queda registrado como anulado y se vuelve a cargar. El stock se corrige con un ajuste. Los productos, los precios y los proveedores sí se pueden corregir.",
    ],
  },
  {
    id: "quien-mas-los-trata",
    titulo: "Quién más los trata y dónde están",
    parrafos: [
      "En tu negocio. Si sos parte del equipo de otra persona, el dueño ve que estás en su equipo, con tu nombre, tu email, tu rol y tu sucursal. Lo que registrás queda a tu nombre, y lo ve quien puede ver esa operación. Otros negocios no tienen acceso a los datos del tuyo.",
      "Para funcionar, Grizz usa estos servicios, que tratan tus datos por cuenta nuestra:",
      "Auth0 (de Okta). Maneja el registro y el inicio de sesión, verifica tu email y guarda tu contraseña. Sus servidores están en {{REGION_AUTH0}}. Si elegís entrar con Google, Google también participa del inicio de sesión y le pasa a Auth0 los datos de tu perfil.",
      "Neon. Aloja la base de datos, en la región de São Paulo, Brasil.",
      "Amazon Web Services (AWS). Corre la API en São Paulo, Brasil, entrega la app web, manda los avisos por email y guarda los registros técnicos. También guarda las copias de seguridad, en otra región, en Estados Unidos.",
      "GitHub. Corre las tareas automáticas: la copia de seguridad diaria, la prueba mensual de que esas copias se pueden recuperar el aviso a quien está por perder su cuenta y el borrado de las cuentas vencidas o dadas de baja.",
      "Por eso, tus datos se guardan fuera de Argentina.",
      "Para el dólar y la inflación, Grizz consulta todos los días tres fuentes públicas: dolarapi.com, argentinadatos.com y la API de series de tiempo de datos.gob.ar. Esas consultas no llevan ningún dato tuyo ni de tu negocio.",
      "El pago del plan se hace por fuera de la app, por transferencia o con un link de Mercado Pago. Tu banco o Mercado Pago tratan los datos del pago según sus propias políticas. Nosotros usamos los datos del pago que nos llegan para identificar tu negocio y activar tu plan.",
    ],
  },
  {
    id: "cuanto-tiempo-los-guardamos",
    titulo: "Cuánto tiempo los guardamos",
    parrafos: [
      "Mientras uses Grizz, guardamos tus datos y los de tu negocio.",
      "Si la prueba o el plan vencen y no elegís uno, la cuenta queda en solo lectura: el dueño ve sus números y exporta sus datos. La app te muestra qué día se borran los datos y, a los 150 días de vencida, le escribimos al dueño por email. A los 180 días, se borran todos los datos del negocio. Si ya elegiste un plan y esperás que lo activemos, no se borra nada.",
      "Si el dueño pide la baja, la cuenta queda en solo lectura y se borra a los 30 días. Si se arrepiente antes, la recupera como estaba.",
      "El borrado corre dos veces por semana, así que puede hacerse unos días después de esos plazos. Tu email y tu nombre se borran de la base de Grizz cuando ya no queda ningún negocio del que hayas sido parte.",
      "Las copias de seguridad se hacen todos los días. Durante 30 días nadie puede borrarlas ni cambiarlas, ni siquiera nosotros: así, una falla o un ataque no se llevan los datos. Después se borran solas, en unos días. Por eso, lo que se borra de Grizz puede seguir hasta 35 días más en las copias de seguridad y en el historial de la base de datos.",
      "Los registros técnicos se borran a los 30 días.",
    ],
  },
  {
    id: "como-los-cuidamos",
    titulo: "Cómo los cuidamos",
    parrafos: [
      "Cada negocio está separado del resto dentro de la base de datos. La separación la aplica la propia base: está diseñada para que, aunque una consulta del código olvide filtrar por negocio, la base no devuelva datos de otro. Una prueba automática lo controla en cada cambio del código.",
      "Grizz no guarda contraseñas: lo hace Auth0, un servicio especializado. Y nadie entra sin verificar su email.",
      "Las conexiones entre tu navegador y Grizz, y entre Grizz y la base de datos, van cifradas.",
      "Los links de invitación vencen a los 7 días, sirven una sola vez y el dueño puede revocarlos. Grizz no guarda el link: guarda solo una huella que permite reconocerlo.",
      "Las copias de seguridad están cifradas, no tienen acceso público y están en otra región que la base de datos.",
      "Los registros técnicos no guardan el contenido de lo que mandás ni tus credenciales.",
      "Las tareas de administración, como activar un plan o borrar cuentas, se hacen con herramientas aparte, nunca desde la app. Quienes acceden a los datos para operar Grizz están obligados a guardar secreto.",
    ],
  },
  {
    id: "tus-derechos",
    titulo: "Tus derechos",
    parrafos: [
      "Tenés derecho a saber qué datos tuyos guardamos (acceso), a que corrijamos los que estén mal (rectificación) y a que los borremos (supresión).",
      "Para ejercerlos, escribinos a {{EMAIL}}. Te respondemos dentro de los plazos de la ley: 10 días corridos si pedís acceso, y 5 días hábiles si pedís corregir o borrar. Corregir o borrar no tiene costo.",
      "Pedir acceso es gratis una vez cada seis meses, o antes si acreditás un interés legítimo.",
      "Si no podemos borrar un dato, por ejemplo porque la ley nos obliga a conservarlo o porque borrarlo perjudicaría a otra persona, te lo decimos y te explicamos por qué.",
      "Si sos dueño, además podés exportar todos los datos de tu negocio en CSV cuando quieras, en cualquier plan y aunque la cuenta esté vencida. Y podés pedir la baja desde la app: en ese caso, la cuenta se borra a los 30 días, para que puedas arrepentirte.",
      "Lo que borremos puede seguir hasta 35 días en las copias de seguridad, que nadie puede modificar durante los primeros 30. Después se borra.",
      "Si creés que no respetamos tus derechos, podés hacer un reclamo ante la Agencia de Acceso a la Información Pública. Estos son los avisos que exige la ley:",
      "«El titular de los datos personales tiene la facultad de ejercer el derecho de acceso a los mismos en forma gratuita a intervalos no inferiores a seis meses, salvo que se acredite un interés legítimo al efecto conforme lo establecido en el artículo 14, inciso 3 de la Ley N° 25.326.»",
      "«La Agencia de Acceso a la Información Pública, en su carácter de Órgano de Control de la Ley N° 25.326, tiene la atribución de atender las denuncias y reclamos que interpongan quienes resulten afectados en sus derechos por incumplimiento de las normas vigentes en materia de protección de datos personales.»",
    ],
  },
  {
    id: "este-sitio",
    titulo: "Este sitio",
    parrafos: [
      "Este sitio no tiene formularios ni herramientas de analítica, y no usa cookies.",
      "Si elegís el tema claro u oscuro, tu navegador guarda esa elección con el nombre grizz-tema, para mostrarte el mismo tema la próxima vez. Queda en tu navegador y no nos llega. La podés borrar desde la configuración del navegador. Si no elegís, se usa el tema de tu sistema.",
      "Las tipografías se sirven desde este mismo sitio: la página no se conecta con servicios de otras empresas.",
      "Como cualquier sitio, el servidor que te entrega la página recibe tu dirección IP para poder mandártela.",
      "La app, en cambio, usa las cookies de Auth0 para mantener abierta tu sesión. En tu navegador guarda además el último negocio que abriste, el tema, el tamaño de papel del comprobante y, mientras la pestaña está abierta, la venta o la compra que estás cargando. Tampoco tiene analítica.",
    ],
  },
  {
    id: "cambios-en-esta-politica",
    titulo: "Cambios en esta política",
    parrafos: [
      "Si cambiamos esta política, publicamos la versión nueva en esta página, con su fecha de vigencia.",
      "Las funciones que Grizz todavía no tiene, como las integraciones con Mercado Pago y Tiendanube del plan Avanzado, no están cubiertas por esta versión.",
      "Esta versión rige desde el {{FECHA}}.",
    ],
  },
]
