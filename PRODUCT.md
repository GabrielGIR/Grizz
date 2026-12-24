# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Dueños de negocios chicos y medianos de Argentina que compran y venden mercadería (ropa, repuestos, almacén): emprendimientos de 1 o 2 personas y negocios con empleados o varias sucursales, en general monotributistas. Cargan el día a día (stock, compras, ventas, gastos) y quieren saber, al cerrar el mes, cuánto ganaron de verdad. También usan la app encargados y empleados invitados por el dueño, que venden pero no ven costos ni márgenes.

## Product Purpose

Grizz es una herramienta de análisis para comercios: con lo que el negocio ya registra (stock, compras, ventas, gastos), calcula la ganancia del mes, el margen por producto y por categoría, y cuánto de lo vendido se comió la inflación. Éxito: el dueño ve su primer cierre de mes completo y decide precios con ese dato.

## Positioning

"Grizz no reemplaza tu facturador, te dice cuánto ganás." Los competidores (Alegra, Xubio, Dux, Tilo) lideran con facturación electrónica y control de stock; ninguno lidera con la ganancia real ajustada por inflación. Grizz no factura: su comprobante dice "Documento no válido como factura".

## Operating Context

- Inflación mensual con el IPC nacional del INDEC; un mes sin publicar figura como "pendiente".
- Dólar oficial y blue, a la cotización del día de cada venta.
- Medios de pago: efectivo, débito, crédito, transferencia, Mercado Pago, otro; una venta puede pagarse con varios.
- Promociones con vigencia (porcentaje, lleve N pague M, descuento por medio de pago).
- Comprobante en PDF, A4 o ticket de 80 mm.
- Condición frente al IVA elegida al crear el negocio (monotributista o Responsable Inscripto); para un RI la ganancia se calcula sin IVA.
- Precios de lista y promociones por sucursal; un solo descuento por línea.
- Roles: dueño (uno por negocio), encargado y empleado, con sucursal fija; invitación por link de 7 días.

## Capabilities and Constraints

- Lanzado (tratar la landing como producto disponible). Plantilla de compra-venta con todo lo de Básico y Pro.
- Planes: Básico US$6, Pro US$15, Avanzado US$29 por mes; anual con 2 meses gratis (US$60, 150, 290). Sucursal extra US$4 (Pro y Avanzado). Usuarios sin contar al dueño: 2, 5, sin límite. Sucursales incluidas: 1, 1, 2.
- Precios publicados en US$ finales, sin "+ IVA", pagados en pesos al dólar oficial. El pago es manual (transferencia o link de Mercado Pago).
- Avanzado (flujo de caja proyectado, integraciones Mercado Pago y Tiendanube, comparación entre períodos) se muestra como "Próximamente".
- Prueba de 30 días con todo lo de Pro, sin tarjeta. Al terminar, la cuenta queda en solo lectura y se pueden exportar los datos.
- Los precios nunca cambian solos: el aumento masivo y el precio sugerido muestran una vista previa y se aplican al confirmar.
- Los datos se exportan siempre en CSV, en cualquier plan y estado.
- No hay: facturación electrónica, clientes ni cuenta corriente, caja, emails propios (salvo el aviso de borrado de datos), cuenta de demostración pública.
- Sin decidir: el dominio, y con él la dirección de la app (los botones de la landing quedan sin destino); términos y condiciones (pendientes). La política de privacidad está en `/privacidad/` como borrador: faltan los datos del responsable y la revisión de un abogado ([pendientes](docs/negocio/politica-privacidad.md)).

## Brand Commitments

- Nombre: Grizz, por grizzly. El oso está presente pero nunca es lo más notorio.
- Tema claro = oso polar; tema oscuro = oso negro. Paleta gris.
- Referencias elegidas por el usuario: tresmarescapital.com/en y fragment.im.
- Voz: español rioplatense, directo, sin jerga contable.

## Evidence on Hand

No hay clientes, testimonios, logos, prensa ni métricas de uso. No inventarlos. Los números de la landing que no sean precios o reglas del producto son datos de ejemplo y se marcan como tales.

## Product Principles

- Lo que importa es la ganancia real, no la facturación.
- Honestidad sobre lo que no hace: no factura, Avanzado todavía no está.
- Los números siempre cierran: ejemplos con cuentas verificables.
- El dueño decide: nada cambia sin confirmación.
