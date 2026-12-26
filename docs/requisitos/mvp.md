# Requisitos del MVP — Grizz (backend)

> Qué hace el producto en su primera versión. Surge de la entrevista de requisitos del 15/12/2026.
> El **cómo** está en el [diseño del sistema](../arquitectura/diseno-del-sistema.md) y en los [ADR](../adr/README.md); los planes y precios, en la [estrategia de precios](../negocio/estrategia-precios.md).
> Los puntos que estaban marcados (confirmado el 23/12/2026) eran detalles que no se discutieron y se resolvieron por defecto.
> Actualizado el 21/12/2026 con las decisiones de la [revisión del backend](../revisiones/2026-12-21-revision-backend.md) (D-1 a D-7), y el 24/12/2026 con lo que se definió al construirlo ([ADR-0033](../adr/0033-decisiones-al-construir-el-mvp.md)). Lo marcado con ❓ se resolvió por defecto y falta que Gabriel lo confirme: están juntos en el [plan de trabajo](../plan-de-trabajo.md#para-confirmar).

---

## 1. Alcance

**Entra**: plantilla de **compra-venta** (módulo `inventario`), con todas las funciones de los planes **Básico** y **Pro**. Grizz es una herramienta de **análisis** (cuánto ganás de verdad), no un facturador ni un punto de venta completo.

**Queda fuera del MVP**

| Qué | Por qué / cuándo |
|-----|------------------|
| Facturación electrónica (ARCA) | Se posiciona como análisis; se mide la demanda |
| Clientes (datos de compradores) | El vendedor no los registra. Sin clientes, Grizz no guarda datos personales de compradores |
| Fiado, cuenta corriente, cobros parciales | Las cuotas las resuelve la tarjeta o Mercado Pago |
| Comisiones automáticas por medio de pago | Se cargan a mano como gasto |
| Caja (apertura, cierre, arqueo) | Se reemplaza por el reporte de ventas del día (CU-19) |
| Envío de emails, salvo el aviso de borrado | Invitaciones por link y alertas dentro de la app. El único email propio es el aviso de borrado (RN-28, [ADR-0029](../adr/0029-emails-ses-aviso-de-borrado.md)) |
| Funciones del plan Avanzado | Flujo de caja, integraciones Mercado Pago y Tiendanube, comparación entre períodos |
| Cobro automático (suscripciones) | En el MVP el pago es manual (CU-21) |
| Cambiar a un usuario de sucursal | Quien trabaja en dos sucursales usa dos usuarios |
| Cuenta de demostración pública | Después del MVP |
| Plantillas de restaurante y peluquería | Módulos `recetas` y `servicios` ([ADR-0001](../adr/0001-monolito-modular.md)) |

---

## 2. Roles

| Rol | Quién | Cuenta para el límite del plan | Sucursales |
|-----|-------|--------------------------------|------------|
| **Dueño** | Quien creó el negocio. **Uno solo**: si hay socios, comparten esta cuenta | No | Todas |
| **Encargado** | Invitado por el dueño | Sí | Una, fija |
| **Empleado** | Invitado por el dueño | Sí | Una, fija |

Una persona puede pertenecer a varios negocios (por ejemplo, dueña de uno y empleada en otro), pero a cada negocio una sola vez. Quien trabaja en dos sucursales del mismo negocio usa **dos usuarios, con dos emails distintos** ([ADR-0016](../adr/0016-identidad-usuarios-auth0.md)).

**Matriz de permisos** (el encargado y el empleado operan solo sobre su sucursal):

| Acción | Empleado | Encargado | Dueño |
|--------|:--------:|:---------:|:-----:|
| Vender y aplicar promociones | ✅ | ✅ | ✅ |
| Ver stock y precios de venta | ✅ | ✅ | ✅ |
| Ver ventas y reimprimir comprobantes | ✅ | ✅ | ✅ |
| Precio manual en una línea de venta | ❌ | ✅ | ✅ |
| Anular ventas y registrar devoluciones | ❌ | ✅ | ✅ |
| Compras, ajustes y transferencias de stock | ❌ | ✅ | ✅ |
| Productos y categorías (catálogo común del negocio) | ❌ | ✅ | ✅ |
| Precios de lista y promociones | ❌ | ✅ de su sucursal | ✅ de todas |
| Aumento masivo de precios | ❌ | ✅ de su sucursal | ✅ de todas |
| Reporte de ventas del día | ❌ | ✅ | ✅ |
| Ver costos promedio, márgenes, precio sugerido por margen | ❌ | ❌ | ✅ |
| Dashboard, ganancia, gastos, inflación y dólar | ❌ | ❌ | ✅ |
| Equipo, sucursales, plan, exportar datos, baja de cuenta | ❌ | ❌ | ✅ |

- **Su sucursal es todo lo que ven y tocan**: el empleado y el encargado ven las ventas, el stock y el reporte **solo de su sucursal**, y el encargado cambia precios y promociones **solo de su sucursal** (decidido el 21/12/2026). El catálogo (productos, variantes, categorías) es común a todo el negocio: el encargado puede crear productos, pero no archivar ni renombrar los que ya se venden en otras sucursales (confirmado el 23/12/2026).
- Ningún dato de costo sale del servidor hacia un empleado o un encargado: el servidor lo omite de las respuestas, no el front.
- El encargado ve el costo que **él mismo** escribe al cargar una compra, pero no el costo promedio ni los márgenes. Por eso el precio sugerido por margen (que muestra costos) es solo del dueño, y el aumento masivo por porcentaje es de los dos.
- El reporte del día muestra montos por medio de pago, sin costos (confirmado el 23/12/2026).

---

## 3. Reglas de negocio

**Generales**

- **RN-01** Nada se edita ni se borra: se anula o se devuelve. Los datos maestros (productos, categorías, sucursales, promociones) se archivan.
- **RN-02** Todos los precios de venta son **finales, con IVA incluido**. Cómo se calcula la ganancia depende de la condición frente al IVA (RN-32).
- **RN-03** Los cortes de día y de mes usan la **zona horaria del negocio** ([ADR-0015](../adr/0015-convenciones-api.md)). Se elige al crear el negocio y **no se cambia**, para que los meses pasados no se muevan ([ADR-0025](../adr/0025-permisos-por-columna.md)).

**Productos y stock**

- **RN-04** Un producto tiene **hasta 3 atributos** de nombre libre (por ejemplo "Talle" y "Color" en un casco, "Medida" en una cubierta). Cada combinación de valores es una **variante** con su propio stock. Un producto sin atributos tiene una sola variante.
- **RN-05** Cada producto tiene una **categoría** (lista del negocio), una **unidad** (`unidad`, `kg`, `litro`, `metro`), una **descripción libre** (para datos que no son variantes, como "compatible con Honda CB190") y una **alícuota de IVA** (21% por defecto; 10,5%, 27% o exento), que solo se usa si el negocio es Responsable Inscripto (RN-32). La **unidad no se cambia** después de crear el producto: cambiaría el significado de lo ya vendido.
- **RN-06** El SKU y el código de barras son opcionales y únicos dentro del negocio.
- **RN-07** Una venta se **rechaza** si el stock registrado no alcanza. Se corrige con un ajuste ([ADR-0007](../adr/0007-stock-movimientos-saldo.md)).
- **RN-08** Una sucursal **con stock** o **con miembros activos** no se puede archivar: primero se transfiere o se ajusta a cero, y se da de baja a sus miembros. Al archivarla se revocan sus invitaciones pendientes. Excepción: al pasar a un plan más chico (RN-29), la sucursal se archiva con su stock, que vuelve si se desarchiva ([ADR-0023](../adr/0023-estado-suscripcion-y-solo-lectura.md)). Un producto **con stock en una sucursal abierta** tampoco se archiva. Lo que vuelve al stock por una devolución o una anulación se desarchiva solo.
- **RN-09** Una compra con movimientos posteriores de esa mercadería (ventas, transferencias o ajustes) no se puede anular ([ADR-0013](../adr/0013-anulacion-compras-y-concurrencia-stock.md)).
- **RN-10** El costo de lo vendido es el **costo promedio ponderado** vigente al vender ([ADR-0008](../adr/0008-costo-promedio-ponderado.md)).

**Ventas, promociones y devoluciones**

- **RN-11** Medios de pago, lista fija: efectivo, débito, crédito, transferencia, Mercado Pago, otro. Una venta puede pagarse con **varios** medios; la suma de los pagos es igual al total.
- **RN-12** El **precio de lista es por sucursal**: cada variante tiene un precio en cada sucursal. Al crear una variante se fija para todas las sucursales (el encargado, solo para la suya); al crear una sucursal, se copian los precios de otra que elige el dueño. Cada línea de venta guarda el **precio de lista** de la sucursal y el **precio cobrado**. Solo el dueño y el encargado pueden escribir un precio manual.
- **RN-13** Promociones con **vigencia** (desde, hasta) y activables. Las crea el dueño (para una sucursal o para todas) o el encargado (solo para la suya):
  - **Porcentaje** sobre productos o categorías elegidos.
  - **Cantidad** (lleve N, pague M) sobre productos o categorías elegidos. Quien la crea elige si **combina variantes** (un talle S y un talle M cuentan juntos para el 2x1) o si cuenta solo unidades de la misma variante (decidido el 21/12/2026). Al combinar, **quien crea la promoción elige** qué unidades salen gratis: las de menor precio o las de mayor precio. Grizz no impone cómo maneja cada negocio sus promociones (decidido el 23/12/2026). Si se elige una promoción y no hay unidades para completarla ni una vez, **la venta se rechaza con un aviso**: no se cobra el precio de lista en silencio (decidido el 23/12/2026).
  - **Porcentaje por medio de pago**; aplica solo si la venta se paga **entera** con ese medio (confirmado el 23/12/2026).
- Una promoción creada **no cambia sus condiciones**: solo se activa, se desactiva, se acorta su vigencia o se archiva. Para cambiar el porcentaje o el alcance, se archiva y se crea otra ([ADR-0025](../adr/0025-permisos-por-columna.md)).
- **RN-14** **Un solo descuento por línea**, sin acumular (decidido el 21/12/2026). El vendedor **elige** qué promoción aplicar entre las vigentes que corresponden. Una línea puede llevar una promoción de producto o categoría, o el descuento por medio de pago, pero no los dos. Una línea con precio manual no lleva ningún descuento. Las líneas que entran en una promoción de cantidad combinada cuentan como líneas con promoción.
- **RN-15** El descuento por medio de pago se aplica solo a las líneas **sin otro descuento** y se **reparte entre ellas** en proporción a su monto, para que el margen por producto sea real. Los centavos del redondeo se reparten de modo que la suma dé exacta y ninguna línea se aleje más de un centavo ([ADR-0031](../adr/0031-decisiones-del-esqueleto.md)).
- **RN-16** Una **devolución** se registra sobre una venta **no anulada**, por algunas líneas o parte de su cantidad (nunca más de lo vendido menos lo ya devuelto). Reintegra **lo efectivamente cobrado** por esa cantidad (la devolución que completa la línea reintegra lo que falta del total, para no perder centavos), reingresa el stock al costo fijado en la venta y descuenta de las ventas del **mes en que se devuelve**. Se registra el medio por el que se reintegra el dinero.
- **RN-17** Anular una venta la deja sin efecto completa. Solo se puede anular **hasta el último día del mes de la venta**, en la zona horaria del negocio (decidido el 21/12/2026): así un mes que ya terminó no cambia. Después, se registra una devolución. Una venta con devoluciones no se anula: se devuelve el resto (confirmado el 23/12/2026).
- **RN-18** El comprobante es un PDF que arma el front (A4 o ticket de 80 mm), con número correlativo por sucursal y la leyenda **"Documento no válido como factura"**.

**Gastos y dashboard**

- **RN-19** Ganancia del mes = ventas − devoluciones − costo de lo vendido (neto de devoluciones) − gastos. Las compras **no** son gasto: entran como costo al vender. Para un Responsable Inscripto, todos los términos van sin IVA (RN-32).
- **RN-20** Los gastos cuentan en el mes de la **fecha que carga el usuario** y tienen una **categoría**. Lista inicial: Alquiler, Sueldos, Servicios, Impuestos, Comisiones, Envíos, Publicidad, Mantenimiento, Otros. El dueño puede agregar más.
- **RN-21** (Pro) Inflación: IPC nacional del INDEC. Los meses anteriores se expresan **en pesos del último mes con IPC publicado**; un mes sin publicar figura como "pendiente".
- **RN-22** (Pro) Dólar: oficial y blue. Cada venta se convierte a la cotización (venta) **de su día**; si ese día no hay cotización, la del último día anterior. Sin datos antes del lanzamiento ([ADR-0018](../adr/0018-datos-externos-cotizaciones-ipc.md)).
- **RN-23** (Pro) Los precios **nunca cambian solos**. El aumento masivo y el precio sugerido por margen muestran una vista previa y se aplican solo si el usuario confirma.
- **RN-24** (Pro) Alerta de stock: cada variante puede tener un **mínimo por sucursal**; las que quedan por debajo se listan en la app. Sin emails.

**Equipo, planes y cuenta**

- **RN-25** Invitación por **link**: lo genera el dueño con un rol y una sucursal fijos; vale **7 días** y **un solo uso**; el dueño puede revocarlo.
- **RN-26** El límite de usuarios del plan **no cuenta al dueño** y se verifica **al aceptar** la invitación. Un miembro dado de baja puede volver con una invitación nueva.
- **RN-33** **Sucursales contratadas**: cada negocio tiene un número de sucursales contratadas, que fija el administrador al activar el plan (las incluidas más las extras pagas). Para sumar una, el dueño la pide desde la app, la paga por fuera y el administrador sube el número. Durante la prueba, una sola.
- **RN-27** Prueba de 30 días con funciones de Pro, **sin tarjeta** y **una por persona** (decidido el 22/12/2026): solo el primer negocio que crea un usuario como dueño la tiene. El día de creación **no se cuenta**: un negocio creado el 1 de junio la tiene hasta el 1 de julio a las 23:59, en su zona horaria (decidido el 23/12/2026). Un segundo negocio del mismo usuario arranca sin prueba, en solo lectura hasta que elige un plan. Contratar un plan termina la prueba ([guía de permisos](../guias/permisos-por-plan.md)). Quien pide la baja y espera los 30 días hasta que se borra todo puede volver a tener una ❓: no queda registro de esa persona.
- **RN-28** Sin plan vigente, la cuenta queda **vencida**: solo lectura y exportación. Tampoco se puede dar de baja a un empleado, salvo al elegir un plan donde no entran todos (RN-29; confirmado el 26/12/2026). El estado se calcula con las fechas de la prueba y del plan, no se guarda ([ADR-0023](../adr/0023-estado-suscripcion-y-solo-lectura.md)). A los **150 días** se avisa al dueño **por email** y en la app ([ADR-0029](../adr/0029-emails-ses-aviso-de-borrado.md)); a los **180 días** se borran todos los datos del negocio. **No se borra a quien ya eligió un plan** y espera que se lo activen ❓.
- **RN-29** **Bajar de plan**, también con la cuenta vencida o al terminar la prueba: el dueño elige el plan y, en el mismo paso, **qué sucursales archiva y a qué miembros da de baja** (decidido el 21/12/2026). Si lo que queda no entra en el plan nuevo, se rechaza con la lista de lo que sobra y no cambia nada.
- **RN-30** **Baja pedida por el dueño**: la cuenta pasa a solo lectura y se borra a los **30 días**; el dueño puede arrepentirse en ese plazo.
- **RN-31** El dueño puede **exportar todos sus datos** (CSV) siempre, en cualquier plan y estado. La exportación a Excel con formato es de Pro.

**IVA**

- **RN-32** Al crear el negocio, el dueño elige su **condición frente al IVA**: **monotributista** o **Responsable Inscripto**, y puede cambiarla después (decidido el 21/12/2026).
  - **Monotributista**: todo con IVA incluido, como en RN-02; el IVA es parte del costo.
  - **Responsable Inscripto**: los precios de venta siguen siendo finales, pero la venta cuenta para la ganancia **sin IVA** (precio ÷ (1 + alícuota del producto)). Los costos de compra se cargan **sin IVA** (el neto de la factura A). Los gastos se cargan por su total, sin separar IVA (confirmado el 23/12/2026).
  - Cada línea de venta guarda la alícuota con la que se vendió (0 para un monotributista): cambiar la condición rige **desde ese momento** y no modifica los meses anteriores. El costo promedio del stock que ya había no se recalcula (confirmado el 23/12/2026).
  - Grizz sigue sin facturar ni liquidar IVA: solo lo separa para que la ganancia sea real.

---

## 4. Casos de uso

Formato: quién, qué hace y cuándo se considera cumplido. Los códigos de error siguen el [diseño del sistema](../arquitectura/diseno-del-sistema.md), sección 4.

### Cuenta y equipo

**CU-01 Registrarse y crear un negocio** — cualquier persona
- Se registra con Google o email y contraseña; sin email verificado no entra ([ADR-0016](../adr/0016-identidad-usuarios-auth0.md)).
- Crea un negocio con nombre, zona horaria y condición frente al IVA (RN-32); queda como dueño, con una sucursal inicial y la prueba de 30 días.
- ✔️ Si el email ya tiene cuenta con otro método, recibe `409` con el método a usar.

**CU-02 Invitar a un encargado o empleado** — dueño
- Elige rol y sucursal; obtiene un link para compartir. Ve las invitaciones pendientes y puede revocarlas.
- ✔️ Un link revocado, vencido o ya usado no sirve.

**CU-03 Aceptar una invitación** — persona invitada
- Abre el link, inicia sesión o se registra, y queda en el negocio con el rol y la sucursal de la invitación.
- ✔️ Si el plan ya está completo: `402`. Si ya pertenece a ese negocio: `409`.

**CU-04 Dar de baja a un miembro** — dueño
- ✔️ Desde ese momento, sus requests a ese negocio reciben `403`; lo que registró sigue a su nombre.

**CU-05 Gestionar sucursales** — dueño
- Crear y archivar (RN-08, RN-33). En Básico, una sola; en Pro y Avanzado, las incluidas más las extras contratadas.
- ✔️ Crear una sucursal por encima de las contratadas: `402` "pedí una sucursal extra".
- ✔️ Archivar una sucursal con miembros activos: `409` con sus nombres. Sus invitaciones pendientes se revocan al archivarla.

### Catálogo

**CU-06 Gestionar categorías y productos** — encargado, dueño
- Producto con categoría, unidad, descripción, hasta 3 atributos y sus valores; las variantes se generan por combinación y cada una tiene precio, SKU y código de barras.
- Los precios de lista son por sucursal (RN-12): el encargado los fija y cambia solo en la suya.
- ✔️ Un SKU o código de barras repetido en el negocio da `409`.

**CU-07 Carga inicial por CSV** — dueño
- Descarga la plantilla, sube el archivo (hasta 2 MB y 5.000 filas), elige la sucursal y ve un **informe de errores por fila** antes de confirmar.
- La **primera importación confirmada es gratis**; las demás son de Pro ❓. El tope de filas es el mismo para todos. **Falta copiar del vault** el límite que se había pensado para Básico (D-6 de la [revisión](../revisiones/2026-12-21-revision-backend.md)).
- El precio rige en todas las sucursales; el stock entra solo en la elegida. Los productos se crean: no sirve para actualizar los que ya están.
- ✔️ Un precio o un costo que se puede leer de dos formas (`1.234`) es un error, no una suposición.
- Columnas: `producto, categoria, unidad, descripcion, atributo1, valor1, atributo2, valor2, atributo3, valor3, sku, codigo_barras, precio, costo, cantidad`.
- ✔️ Con algún error, no se importa nada. El costo es obligatorio ([ADR-0008](../adr/0008-costo-promedio-ponderado.md)).

### Stock

**CU-08 Registrar una compra** — encargado, dueño
- Proveedor (opcional), líneas con variante, cantidad y costo unitario. Sube el stock y recalcula el costo promedio.

**CU-09 Registrar un ajuste** — encargado, dueño
- Positivo o negativo, con motivo (merma, rotura, conteo, otro). El ajuste positivo entra **al costo promedio vigente**, sin pedir costo: así nadie cambia el promedio con un número inventado (decidido el 22/12/2026). Si no hay promedio (stock en cero y nunca hubo costo), solo el dueño puede ajustar, y con costo. Para mercadería con un costo nuevo está la compra (CU-08).
- ✔️ Un conteo dice contra qué stock se hizo. Si mientras contaban se vendió algo, se rechaza con `409` y no se ajusta nada.
- Un ajuste no se anula ❓: se corrige con otro en sentido contrario. Lo mismo una transferencia.

**CU-10 Transferir entre sucursales** — encargado (desde su sucursal), dueño
- ✔️ Sale de A y entra en B en la misma operación; sin stock suficiente en A, `409`.

**CU-11 Anular una compra** — encargado, dueño
- ✔️ Rechazada con `409` si hubo salidas posteriores (RN-09).

### Ventas

**CU-12 Registrar una venta** — todos los roles
- Busca por nombre, SKU o código de barras; agrega líneas; aplica promociones (RN-13, RN-14); el encargado o el dueño puede poner un precio manual; elige uno o varios medios de pago.
- ✔️ Reintentar con el mismo ID no duplica ([ADR-0015](../adr/0015-convenciones-api.md)).
- ✔️ Sin stock suficiente: `409` indicando la variante.
- ✔️ Un 2x1 con una sola unidad: `422` "agregá las que faltan o sacala" (RN-13).
- El empleado **no manda precios**: solo variante, cantidad y promoción elegida. El servidor usa el precio de lista vigente en ese momento.
- ✔️ Un empleado que manda un precio manual: `403`.
- ✔️ Un ID con la hora del dispositivo corrida más de 10 minutos: `422` ([ADR-0026](../adr/0026-ids-del-cliente-y-venta-idempotente.md)).

**CU-13 Gestionar promociones** — encargado, dueño
- Crear, activar, desactivar y archivar promociones (RN-13).

**CU-14 Anular una venta** — encargado, dueño
- Con motivo, hasta fin del mes de la venta (RN-17). ✔️ Después de ese mes: `409` "registrá una devolución". ✔️ Reingresa el stock al costo fijado; anularla dos veces responde con la venta ya anulada.

**CU-15 Registrar una devolución** — encargado, dueño
- Busca la venta por número o fecha, elige líneas y cantidades, y el medio de reintegro (RN-16).
- ✔️ Devolver más de lo vendido (menos lo ya devuelto) da `409`.

**CU-16 Emitir el comprobante** — todos los roles
- La API devuelve los datos de la venta, sin costos; el front genera el PDF (RN-18). El empleado y el encargado ven y reimprimen solo las ventas de su sucursal.

### Gastos y análisis

**CU-17 Registrar gastos** — dueño
- Fecha, monto, categoría, descripción. Anulables.

**CU-18 Ver el dashboard mensual** — dueño
- Ventas, devoluciones, costo de lo vendido, gastos, **ganancia**, **margen por producto y por categoría**, ventas por medio de pago (RN-19).
- (Pro) Ganancia ajustada por inflación y en dólares oficial y blue (RN-21, RN-22).
- ✔️ Los totales coinciden con la suma de los documentos no anulados del mes, en la zona horaria del negocio.

**CU-19 Ver el reporte de ventas del día** — encargado (su sucursal), dueño
- Total vendido y devuelto por medio de pago, para controlar la caja a mano.

**CU-20 Actualizar precios** — (Pro) encargado (aumento masivo), dueño
- Aumento masivo por porcentaje sobre una categoría o productos elegidos, en una sucursal o en todas (el encargado, solo en la suya). Precio sugerido por margen objetivo (solo dueño).
- ✔️ Nada cambia hasta confirmar la vista previa (RN-23).

**CU-21 Ver alertas de stock** — (Pro) encargado (su sucursal), dueño
- Lista de variantes por debajo del mínimo (RN-24).

### Plan y datos

**CU-22 Plan y suscripción** — dueño; activación por el administrador
- Ve su plan, estado, límites y uso (`GET /v1/me/permisos`).
- Elige un plan y paga por fuera (transferencia o link de Mercado Pago). La elección queda **pendiente** y a la vista hasta que el **administrador** la activa con un comando, que fija el plan y su vencimiento. Puede cambiarla mientras tanto: vale la última.
- ✔️ Vencida la prueba o el plan: escrituras con `402`, salvo exportar, elegir plan (con sus ajustes), revocar invitaciones y pedir o cancelar la baja (RN-28).
- ✔️ Bajar de plan: el dueño marca qué sucursales archiva y a quién da de baja; si lo que queda no entra, `409` con la lista de lo que sobra (RN-29).

**CU-23 Exportar datos** — dueño
- CSV de todos los datos del negocio, en cualquier estado (RN-31): un `.zip` con un archivo por tabla, con `;` y coma decimal, como los abre un Excel en español. (Pro) Reportes en Excel, en pesos y sin lo anulado.
- ✔️ Una celda que empieza con `=`, `+`, `-`, `@`, tabulación o retorno de carro se exporta con un `'` adelante, para que Excel no la ejecute como fórmula (OWASP, *CSV Injection*). Vale para el CSV y para el Excel.
- Si el `.zip` pasa de 4,5 MB, la app dice que lo pida: el administrador lo saca con `grizz-admin exportar`, sin límite (C-5 de la [revisión](../revisiones/2026-12-21-revision-backend.md)).

**CU-24 Dar de baja la cuenta** — dueño
- Pide la baja, la cuenta queda en solo lectura y se borra a los 30 días; puede cancelarla antes (RN-30).

---

## 5. Orden de construcción

Cada paso deja algo que se puede probar de punta a punta.

| Paso | Contenido | Casos de uso |
|------|-----------|--------------|
| 1 | Base en local: esqueleto de la API, roles de base, primeras migraciones, tests de RLS, middlewares y CI; después, Neon y Auth0 de desarrollo ([ADR-0030](../adr/0030-orden-de-arranque-y-ubicacion-contrato.md)) | — |
| 2 | Negocios, sucursales, invitaciones, miembros | CU-01 a CU-05 |
| 3 | Catálogo y carga CSV | CU-06, CU-07 |
| 4 | Compras, ajustes, stock, anulación de compras | CU-08, CU-09, CU-11 |
| 5 | Ventas, medios de pago, comprobante, anulación | CU-12, CU-14, CU-16 |
| 6 | Promociones y devoluciones | CU-13, CU-15 |
| 7 | Gastos, dashboard, reporte del día | CU-17 a CU-19 |
| 8 | Planes: prueba, solo lectura, límites, activación, bajar de plan | CU-22 |
| 9 | Funciones Pro: inflación y dólar, actualización de precios, alertas, Excel | CU-18 (Pro), CU-20, CU-21, CU-23 (Excel) |
| 10 | Transferencias | CU-10 |
| 11 | Exportación de datos, baja de cuenta, borrado y aviso de borrado por email | CU-23, CU-24 |
| 12 | AWS: `infra/bootstrap`, Terraform, Lambda, alarmas, SES y lanzamiento. El deploy de prueba se hace bastante antes ([ADR-0030](../adr/0030-orden-de-arranque-y-ubicacion-contrato.md)) | — |

---

## 6. Estado

| Pasos | Estado |
|-------|--------|
| 1 a 11 | Hechos en la rama `mvp`: API y app, los 24 casos de uso |
| 12 | Escrito y probado con un AWS simulado. Falta aplicarlo con las cuentas de verdad: [guía para publicar](../guias/publicar.md) |

---

## 7. Pendientes fuera del código

- **Legales**: términos y condiciones, y completar la política de privacidad (Ley 25.326): hay un borrador en la landing, con sus [pendientes](../negocio/politica-privacidad.md). Grizz guarda datos personales de **sus usuarios** (email, nombre), no de los compradores. Los dumps se conservan alrededor de un mes después de un borrado ([guía de backups](../guias/backups.md)): la política ya lo dice.
