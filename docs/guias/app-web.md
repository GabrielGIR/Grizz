# Guía de la app web (`client/`)

> La app que se usa después de iniciar sesión: el marco, el dashboard del dueño, la venta y el comprobante.
> Se construyó antes que la API, contra el contrato [`openapi.yaml`](../../openapi.yaml) y una API simulada dentro de la página ([ADR-0024](../adr/0024-app-con-api-simulada.md)).
> Estado al 21/12/2026: primera entrega, en la rama `front-testing`, **todavía no está en `main`**.

---

## 1. Cómo correrla

Hace falta Node 22 o más nuevo. Desde `client/`:

```bash
npm install
npm run dev          # desarrollo en http://localhost:5174
npm run build        # regenera los tipos del contrato, typecheck y build de la SPA en dist/
npm run build:vista  # build con rutas relativas y rutas con #, para alojarla en cualquier carpeta
npm run preview      # sirve dist/ (vite preview)
npm run lint         # oxlint
npm run api          # regenera src/api/esquema.d.ts desde ../openapi.yaml
npm run verificar    # build y 56 verificaciones en Chromium (sección 8)
```

- `npm run api` corre `openapi-typescript` 7.13.0 con TypeScript 5.9.3 vía `npx`, porque esa herramienta todavía pide TypeScript 5 y el proyecto usa el 7. `npm run build` lo llama solo.
- La primera vez que se corre `npm run verificar` en una máquina hace falta el navegador de Playwright: `npx playwright install chromium`.
- No hay variables que configurar: sin ninguna, la app usa la API simulada. Ver la sección 6 para la API real.
- `npm run lint` termina sin errores. Quedan avisos de la regla `react(only-export-components)`, que solo afecta al recargado en caliente de Vite.

---

## 2. Entrar y cambiar de persona

Mientras no esté Auth0 ([ADR-0010](../adr/0010-auth0.md)), la pantalla **Entrar** permite elegir con quién entrar y el estado del plan:

| Persona | Rol | Sucursal |
|---------|-----|----------|
| Laura Méndez | Dueña | Todas: elige en cuál vende desde el marco |
| Diego Ríos | Encargado | Centro (fija) |
| Sofía Paz | Empleada | Norte (fija) |

| Estado del plan | Qué simula |
|-----------------|-----------|
| En prueba | Prueba de 30 días con todo lo de Pro (RN-27). Es el que viene elegido. |
| Básico | Plan Básico activo: sin las funciones de Pro. |
| Pro | Plan Pro activo. |
| Vencida | La suscripción venció: solo lectura (RN-28). |

- Lo elegido se guarda en `localStorage` (`grizz-sim`) y viaja a la API simulada como token `sim.<rol>.<plan>` (por ejemplo `sim.dueno.pro`).
- El marco tiene un panel **Simulación** para cambiar rol y plan sin salir. Cambiar de persona, o salir, vacía toda la caché de datos, para que nada de otra persona quede a la vista.
- **Salir** no cambia la dirección: muestra la pantalla de entrada en la misma URL.

---

## 3. Qué ve cada rol

El menú sale de la matriz de roles de los [requisitos](../requisitos/mvp.md#2-roles), en `SECCIONES` de `src/negocio.tsx`:

| Sección | Dueño | Encargado | Empleado | Estado |
|---------|:-----:|:---------:|:--------:|--------|
| Inicio (dashboard) | ✓ | | | Hecha |
| Vender | ✓ | ✓ | ✓ | Hecha |
| Ventas del día | ✓ | ✓ | | Próxima entrega |
| Productos y stock | ✓ | ✓ | ✓ | Próxima entrega |
| Compras | ✓ | ✓ | | Próxima entrega |
| Gastos | ✓ | | | Próxima entrega |
| Equipo | ✓ | | | Próxima entrega |
| Plan y datos | ✓ | | | Próxima entrega |

- El dueño arranca en Inicio. Encargado y empleado arrancan en Vender: si abren `/`, la app los manda a `/vender` (y descarta lo que haya en la dirección, como `?mes=`).
- Una sección de otro rol abierta escribiendo la dirección dice "Esta sección no es para tu rol." La API vuelve a chequear el rol en cada pedido: el menú no es la seguridad.
- Una dirección que no existe, de uno o más segmentos (`/cualquiera`, `/a/b`), dice "Esta página no existe." dentro del marco.
- Si una pantalla falla al dibujarse, se ve "Algo falló al mostrar esta pantalla." con un botón para recargar, en lugar de la página de error de React Router.

**Aviso del plan**, arriba de cada pantalla:

- En prueba: "Estás probando Grizz con todo lo de Pro. Te quedan N días, hasta el 8 de enero." Solo el dueño ve además "Elegí un plan cuando quieras." Los días se cuentan con el reloj del dispositivo.
- Vencida: "Tu plan venció: podés ver tus números y exportar tus datos, pero no cargar ventas nuevas." Solo el dueño ve además "Elegí un plan para seguir."
- Básico y Pro activos: sin aviso.

---

## 4. Pantallas

### 4.1 Inicio: el mes del dueño (CU-18)

Solo el dueño. Muestra el mes en curso; la dirección guarda lo elegido:

| Parámetro | Valores | Si falta o no vale |
|-----------|---------|--------------------|
| `mes` | `AAAA-MM` | El mes en curso, que decide el servidor en la zona horaria del negocio. El reloj del dispositivo no decide qué mes es. |
| `en` | `pesos`, `reales`, `oficial`, `blue` | `pesos`. Sin la función `ajuste_inflacion` (Pro) se ignora y se muestran pesos. |

- **Cabecera**: el mes y el año; "Mes en curso, hasta el 21 de diciembre." o "Del 1 al 30." si está cerrado. Flechas ← y → para cambiar de mes: ← se apaga en el primer mes con datos (junio de 2026) y → en el mes en curso. Mientras carga otro mes, el anterior queda atenuado.
- **Mostrar los montos en**: Pesos, Sin inflación, Dólar oficial, Dólar blue. En Básico solo Pesos está habilitado, con la nota "La ganancia sin inflación y en dólares es de Pro."
- **Cifra principal**: "Ganancia de noviembre", el monto y "Es el 12,7 % de lo que vendiste.", más la variación frente al mes anterior si el mes está cerrado.
- **Indicadores**: Ventas, Devoluciones, Costo de lo vendido y Gastos, con la variación frente al mes anterior en un mes cerrado.
- **Qué pasó con lo que vendiste** (RN-19): una barra con costo, gastos y ganancia. Si hubo pérdida, lo dice en una frase en lugar de la barra.
- **Ganancia de los últimos meses**: el mes elegido y hasta 5 anteriores, con tooltip al pasar el mouse o enfocar con el teclado.
- **Margen por categoría** y **Ventas por medio de pago**: barras horizontales.
- **Margen por producto**: tabla ordenable por Vendido, Ganancia o Margen, de mayor a menor. Muestra 8 filas y "Ver los N productos". Un producto con margen negativo lleva la etiqueta "Se vende a pérdida".
- **Sin inflación** (RN-21): los meses anteriores se pasan a pesos del último mes con IPC publicado (noviembre). El mes sin IPC todavía (diciembre) queda en sus propios pesos: el título dice "en pesos de diciembre", y una nota lo explica.
- **En dólares** (RN-22): "en dólares al oficial" o "al blue", con `US$`.
- Todos los montos del dashboard van en unidades enteras. Los ajustados son estimaciones.
- Un mes sin datos (por ejemplo `?mes=2025-01`) da "No hay datos de ese mes." y "Probar de nuevo" vuelve al mes en curso.

### 4.2 Vender (CU-12)

Para los tres roles, en la sucursal de la persona (el dueño elige cuál en el marco). Cambiar de sucursal vacía la venta en curso: cada sucursal es otro mostrador.

**Buscar y agregar**
- El buscador acepta nombre, SKU o código de barras. Sin texto muestra los más vendidos. Espera 150 ms después de la última tecla para buscar.
- Las flechas recorren los resultados. Un producto sin stock en la sucursal aparece deshabilitado, con "Sin stock".
- **Enter** agrega:
  - el resultado cuyo código de barras o SKU coincide exacto con lo escrito;
  - si no hay coincidencia exacta, el único resultado.
- Un lector de códigos escribe el código y Enter más rápido de lo que espera la búsqueda. En ese caso la pantalla consulta a la API en el momento y agrega igual. Después de agregar, el buscador queda vacío.
- Agregar otra vez un producto que se vende por unidad suma 1 a su línea.

**Cada línea**
- Botón × para quitarla. Botones − y + en productos por unidad.
- Una cantidad decimal en un producto por unidad dice "La cantidad va en unidades enteras." y no se manda al servidor hasta que se corrige.
- **Precio manual**: solo dueño y encargado ven "Cambiar" (RN-12). Cambiar el precio saca la promoción de la línea (RN-14). "Precio de lista" lo deshace.
- **Promoción**: el desplegable aparece si la línea tiene promociones vigentes. Las elige la persona, no se aplican solas (RN-14).
- Si no alcanza el stock: "No alcanza: queda 1 en esta sucursal." o "quedan N".

**Pagos** (RN-11)
- Seis medios: Efectivo, Débito, Crédito, Transferencia, Mercado Pago y Otro, cada uno una vez.
- Un pago nuevo se completa solo con lo que falta (todo el total si es el primero), cuando la vista previa está al día. Si la persona escribe antes, se respeta lo que escribió.
- "Faltan $X. Sumarlo a <medio>" suma lo que falta al último pago.
- Un pago en cero o mal escrito se marca y no cuenta.
- **Promoción por medio de pago** (RN-13): por ejemplo "5 % pagando en efectivo". Aplica solo si se paga todo con ese medio; si no, lo avisa. Con descuento, los totales muestran Subtotal, "Promoción por medio de pago −$X" y Total.

**Totales y cobro**
- Todos los totales vienen de `POST /ventas/vista-previa`, que se pide 180 ms después del último cambio. La pantalla no suma montos.
- Mientras la vista previa no alcanzó lo último que se escribió, los totales se atenúan, el importe de la línea muestra "…" y Cobrar dice "Calculando…".
- **Cobrar** dice por qué todavía no se puede, en este orden:
  1. "Agregá al menos un producto."
  2. "Revisá las cantidades y los precios marcados."
  3. El mensaje del servidor, si rechazó la vista previa.
  4. "Calculando…"
  5. "Hay productos sin stock suficiente en esta sucursal."
  6. "Elegí cómo paga."
  7. "Revisá los montos de los pagos."
  8. "La promoción por medio de pago no corresponde a estos pagos."
  9. "Los pagos suman $X de más."
  10. "Faltan $X."
- Al cobrar se manda el total que se vio. Si el servidor calcula otro, responde 409 y la venta no se registra.
- La venta lleva su UUID v7 desde que se empieza a armar: reintentar el cobro no la duplica.
- Al terminar: "Venta 0001-00000319", "Cobraste $X", los pagos, "Nueva venta" y "Ver el comprobante".

**Cuenta en solo lectura** (vencida o baja pedida, RN-28): Vender no muestra el mostrador, porque la API rechaza hasta la vista previa (402). Dice "La cuenta está en solo lectura: no se pueden cargar ventas." y, al dueño, "Elegí un plan para volver a vender." El dashboard se sigue viendo.

### 4.3 Comprobante (CU-16, RN-18)

En `/ventas/<id>`.
- Formato **A4** o **Ticket 80 mm**; la elección se guarda en `localStorage` (`grizz-comprobante`).
- Lleva negocio, sucursal, número, fecha, quién atendió, las líneas con su importe, los totales, los pagos y la leyenda "Documento no válido como factura".
- **Imprimir o guardar en PDF** abre el diálogo del navegador (`window.print`). El título de la página es "Comprobante <número>", que el navegador propone como nombre del PDF.
- En el ticket se mide el alto del papel para que el rollo se corte después de la leyenda. Al imprimir se ve solo el comprobante.
- Encargado y empleado no pueden abrir comprobantes de otra sucursal: "Esa venta es de otra sucursal."
- En el build de vista previa (`build:vista`) el botón se reemplaza por una nota: el frame donde se ve la vista previa ignora `window.print`.

---

## 5. Datos de ejemplo y cifras esperadas

El negocio es **Repuestos La Curva**, el local de repuestos de moto de la landing, con dos sucursales: Centro (punto de venta 0001) y Norte (0002). La simulación cree que hoy es el **21/12/2026** y tiene datos de junio a diciembre de 2026. Todos los nombres son inventados.

- 17 productos, 24 variantes, 6 categorías: Cascos, Cubiertas y cámaras, Lubricantes, Transmisión, Frenos y encendido, Accesorios.
- Promociones vigentes: "10 % en cascos", "Aceite 4T: llevá 3, pagá 2" y "5 % pagando en efectivo".
- El espejo retrovisor se vende a pérdida (−26,9 % en noviembre), para que se vea la etiqueta.
- El IPC de diciembre todavía no está publicado. Dólar por mes, promedio: de 1495 / 1540 (oficial / blue) en junio a 1690 / 1745 en diciembre.
- Venta precargada: 0001-00000318, del 14/11, la de la landing (un casco y dos aceites por $111.600).
- Los SKU se arman con hasta tres palabras del nombre y los valores de la variante (por ejemplo `CAS-INT-M-NEG`, `ACE-4T-1`). Los datos fallan al cargar si dos se repiten (RN-06).

| Qué | Valor |
|-----|-------|
| Noviembre: ganancia | $612.400, el 12,7 % de lo vendido; +17,8 % frente a octubre |
| Noviembre: ventas, costo, gastos | $4.820.000 (+8,0 %), $3.415.200 (+7,9 %), $792.400 (+1,9 %) |
| Noviembre: qué pasó con lo vendido (barra) | costo 70,9 %, gastos 16,4 %, ganancia 12,7 % |
| Noviembre al dólar blue / oficial | US$360 / US$371 |
| Octubre | ventas $4.463.000, ganancia $520.000 (11,7 %); sin inflación, $535.392 |
| Diciembre, al 21 | ganancia $410.300, 11,5 % |
| Primera venta nueva | Centro 0001-00000319, Norte 0002-00000142 |
| Venta de prueba de `npm run verificar` | Casco integral M Negro con 10 % ($82.800) + 3 Aceite 4T 1 L con 3x2 ($19.600) = $102.400; Efectivo $60.000 + Mercado Pago $42.400 |
| 5 % en efectivo sobre una Cubierta 90/90-18 | $45.100 → $42.845 |

Los totales de noviembre son los de la landing al peso. Los otros meses reparten sus totales por producto con la proporción de noviembre y una variación fija, en pesos enteros.

---

## 6. Cómo está armada

```
client/
├── src/
│   ├── api/            cliente tipado (openapi-fetch), tipos generados (esquema.d.ts), consultas (TanStack Query)
│   ├── simulacion/     datos de ejemplo y la API simulada: se borra cuando exista la API
│   ├── pantallas/      Entrar, Inicio, Vender, Comprobante, Proxima
│   ├── componentes/    Marco, Estado (cargando, error, vacío), Graficos
│   ├── formato.ts      montos, cantidades y fechas en formato argentino, como texto
│   ├── negocio.tsx     el negocio, el rol, el plan y la matriz de roles
│   ├── sesion.tsx      quién entró (simulado; Auth0 va acá)
│   ├── rutas.tsx       rutas de React Router
│   └── estilos.css     los tokens de la landing y los componentes de la app
├── pruebas/verificar.mjs
└── public/fuentes/     Switzer y Cabinet Grotesk (ITF Free Font License), las mismas de la landing
```

- **Plata como texto.** Los montos llegan como texto decimal (`"4820000.00"`, [ADR-0015](../adr/0015-convenciones-api.md)) y se muestran sin pasar por números de coma flotante. La pantalla no suma montos: los totales vienen del servidor. Las únicas cuentas del front son para completar un campo (`sumar`, exacta en centavos con `BigInt`) o para mostrar un porcentaje de variación.
- **Formato argentino.** `$4.820.000`, `12,7 %`, `−$490`. Un campo de monto acepta `60.000`, `60000`, `1.250,50` o `$ 60.000`; el punto separa miles solo delante de exactamente tres dígitos, así que `40.0` se lee como $40.
- **Consultas.** Una por operación del contrato, en `src/api/consultas.ts`. Solo se reintentan los fallos de red, no las respuestas 4xx. El negocio viaja en el header `X-Negocio-Id`.
- **Sucursal elegida** por el dueño: en `localStorage` (`grizz-sucursal`).
- **Tema** claro u oscuro: el mismo que se eligió en la landing (`grizz-tema` en `localStorage`) o, si no hay, el del sistema. Se cambia desde el marco.
- **Responsive**: el lateral pasa a barra superior con menú a 900 px o menos; probado a 390 px de ancho.

### Conectar la API real

1. Construir con `VITE_SIMULAR=no` y, si la API no está en `/v1` del mismo dominio, `VITE_API_URL` (por ejemplo `https://api.dominio/v1`).
2. Reemplazar `SesionProvider` en `src/sesion.tsx` por el de `@auth0/auth0-react` ([ADR-0010](../adr/0010-auth0.md)): tiene que darle a `usarToken` una función que devuelva el access token. Hasta entonces, con `VITE_SIMULAR=no` la app muestra "Falta conectar Auth0."
3. Borrar `src/simulacion/` y la pantalla Entrar, y sacar el panel Simulación del marco.

Las pantallas no cambian: usan los mismos tipos y las mismas consultas.

### Vista previa sin servidor

`npm run build:vista` arma una versión que se puede abrir desde cualquier carpeta: rutas relativas, rutas con `#` (`#/vender`) y la API simulada. Así se armó la vista previa privada de la app en Claude (sección 9 del [registro del 21/12](../registro/2026-12-21.md)).

---

## 7. La API simulada

`src/simulacion/servidor.ts` es el `fetch` que recibe `openapi-fetch` mientras no hay API: la app llama a las mismas rutas y recibe las mismas respuestas que define el contrato. No usa un service worker (MSW), porque en la vista previa de Claude los service workers están bloqueados ([ADR-0024](../adr/0024-app-con-api-simulada.md)).

- Calcula en centavos con `BigInt` y aplica RN-11 a RN-15 (medios, precio manual, promociones, reparto del descuento por medio de pago), RN-18 (numeración por sucursal), RN-19, RN-21 y RN-22 (dashboard), RN-27 y RN-28 (prueba y solo lectura).
- Valida el cuerpo de la venta contra los patrones del contrato y responde 400, como lo hará el validador de OpenAPI de la API real.
- Tarda entre 90 y 250 ms por respuesta, al azar, para que se vean los estados de carga.
- Vive en la memoria de la página: lo vendido, el stock descontado y la numeración se pierden al recargar. Las ventas de la sesión se suman al mes en curso del dashboard.
- Los errores que responde y sus textos están en las [notas de la API](api-contrato.md#6-errores).

---

## 8. Verificación: `npm run verificar`

`pruebas/verificar.mjs` construye la app, la sirve con `vite preview` en el puerto 4317 (se cambia con `PUERTO`) y la recorre en Chromium con Playwright 1.63.0. Guarda capturas en `pruebas/capturas/`, que git ignora, y termina con código 1 si algo falla. La última corrida, el 21/12/2026, dio **56 de 56**.

| Recorrido | Qué comprueba |
|-----------|---------------|
| Entrar | La dueña entra al mes en curso, sin errores de consola. |
| Dashboard (Pro) | Las cifras de noviembre; tooltips con mouse y teclado; noviembre sin inflación es la base; octubre sin inflación cambia; la unidad queda en la dirección; el blue va en US$ enteros; el mes anterior; octubre sin centavos; diciembre sin IPC dice "en pesos de diciembre"; "Se vende a pérdida"; un mes sin datos y "Probar de nuevo". |
| Básico | Ignora `en=blue` y deshabilita las unidades de Pro. |
| Venta (en prueba) | Código de barras + Enter; un lector rápido agrega un producto que no está entre los más vendidos; promociones por línea; total $102.400; el primer y el segundo pago se completan solos; cobra y numera 0001-00000319; comprobante con leyenda, título, vista de impresión y PDF del ticket. |
| Encargado | Arranca en Vender; su menú; 5 % en efectivo; pagos de más; precio manual; precio mal escrito; cantidad decimal en un producto por unidad; sección de otro rol; dirección que no existe. |
| Empleada | Vende en Norte; sin stock deshabilitado; sin precio manual; "queda 1"; no ve una venta de Centro (403). |
| Vencida | Aviso; Vender en solo lectura sin mostrador; el dashboard se sigue viendo. |
| Celular (390 px, oscuro) | Sin desborde horizontal en dashboard ni en Vender; el menú se cierra al navegar. |

---

## 9. Limitaciones conocidas

- **No hay API ni Auth0.** Con `VITE_SIMULAR=no` la app solo muestra que falta conectar Auth0.
- **La simulación no persiste**: recargar la página vuelve a los datos de ejemplo.
- **Probado solo en Chromium** (escritorio y 390 px). Falta Safari, Firefox, un celular real, un lector de pantalla y lectores de código reales: la prueba del lector escribe con 5 ms entre teclas.
- **Impresión**: se verificó la vista de impresión y el PDF de Chromium, no el diálogo de cada navegador ni una impresora de tickets real.
- **Cifras tabulares**: el CSS pide `tabular-nums`, pero ninguna de las tres fuentes tiene esa función, así que las columnas de números no quedan alineadas por dígito.
- **Datos de ejemplo no del todo coherentes con la guía de permisos**: el negocio tiene 2 sucursales en todos los planes, también en Básico, que según la [guía](permisos-por-plan.md) admite una sola. La simulación tampoco tiene el estado `baja_solicitada`.
- **Los días de prueba** del aviso se cuentan con el reloj del dispositivo, no con el "hoy" de la simulación.
- **Las secciones de la próxima entrega** están vacías.

---

## 10. Qué sigue

1. Decidir las [preguntas abiertas del contrato](api-contrato.md#8-preguntas-abiertas) antes de escribir el backend.
2. Las secciones que faltan: Ventas del día (CU-19), Productos y stock (CU-06, CU-20, CU-21), Compras (CU-08 a CU-11), Gastos (CU-17), Equipo (CU-02 a CU-05), Plan y datos (CU-22 a CU-24), devoluciones y anulaciones.
3. Auth0 y la API en Go, contra el mismo contrato.
4. Probar en Safari y en un celular real.
