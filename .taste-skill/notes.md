# Grizz · landing · notas de taste-skill

## Inventario (solo de Grizz)
- Nombre: Grizz, de grizzly. Claro = oso polar, oscuro = oso negro. El oso, sutil.
- IPC del INDEC mes a mes; un mes sin publicar figura "pendiente".
- Dos dólares: oficial y blue, a la cotización del día de cada venta.
- "Documento no válido como factura": el comprobante dice lo que Grizz no es.
- Ticket de 80 mm, medios de pago (efectivo, débito, crédito, transferencia, Mercado Pago).
- Costo promedio ponderado: el costo real de lo vendido.
- Los precios nunca cambian solos: vista previa y confirmación.
- Precios finales en US$, sin "+ IVA" (la competencia publica + IVA).
- Ejemplo de comercio de la documentación: repuestos de moto (casco talle/color, cubierta por medida, "compatible con Honda CB190").
- El cierre de mes: el día 30 se ve el primer mes completo.

## Idea
En esta página, el cierre de mes de un comercio (lo comprado, lo vendido, los gastos y el IPC del INDEC) se vuelve la demostración exacta: cada sección muestra un pedazo de la app con cuentas que cierran.
Test del competidor: Alegra o Xubio no pueden poner "ganancia real descontado el IPC" como su demostración; su núcleo es facturar.
Cosa viva: el selector Nominal / Real de la tarjeta del hero; el índice de preguntas.

## Argumento
1. Cuánto ganás, de verdad (hero) → tarjeta Nominal/Real.
2. Cargás lo de siempre y Grizz hace las cuentas → tres intercambios: compra → costo promedio; venta → comprobante; gasto → cierre del mes.
3. Sin letra chica → cifras del producto (30 días, US$6, 2 dólares, 0 precios solos, 100 % exportable).
4. Cuánto cuesta → precios como un menú; Avanzado "Próximamente".
5. Lo que preguntan antes de empezar → índice de preguntas.
6. Cierre → una oración y un botón.

## Dirección
quiet-instrument (seed 1169853980). Hero: se mantiene el ya aprobado (titular + tarjeta + rastro); el hero "navegación en la línea media" con foto a pantalla completa contradice "el oso no es lo más notorio".
Fragmentos: app sheet "Framed sheet" (seed 2107196168), esquinas cuadradas como el resto de la página.

## Textos
Ver el build en Framer; los ejemplos se validan con check-ejemplos.mjs.

## Crítica final (ronda 1, solo capturas de Framer; sin inspect.mjs)

Secciones: hero · Cómo funciona · Sin letra chica · Precios · Preguntas frecuentes · Cierre · Pie.
Revisado: desktop 1200, tablet 810, phone 390; claro y oscuro (capturas de Framer y preview a 801px).

Arreglado en esta ronda:
1. Pie en tablet: las tres partes se pisaban → ahora va apilado como en phone.
2. Cifras en phone: frase desalineada de la cifra → padding superior 4px.
3. Fila destacada del cierre de mes invisible en oscuro (surface = hoja) → usa ground.

Queda flojo:
- El cierre (CTA) va en columna centrada de 560px; entre 640 y 809px queda sangrado respecto del resto.
- No hay video ni clip (la regla pide una imagen en movimiento; la cumple BearTrail, no es foto).
- Fotos reales: 2 (nieve / bosque con niebla) + 6 fragmentos de interfaz. Piso de 4 cumplido contando fragmentos.
- Hover del índice de preguntas y entradas no se probaron con puntero real en desktop.

## Migración a React + Vite (15/12/2026)

El usuario no veía las referencias en la versión de Framer: tenía el aire y el gris, pero no la escala. Se rehízo en `landing/` (ADR-0019):

- Hero: foto de hábitat a pantalla completa y en grises (nieve en claro, bosque en oscuro), titular a 8,8vw, tarjeta Nominal/Real en la esquina. Tres Mares + Fragment.
- Cómo funciona: tres capítulos que pasan junto a un riel fijo, con los pasos arriba y la cifra clave abajo, que cuenta. Tres Mares (capítulos con cifra en la esquina) + Fragment (contadores).
- Sin letra chica: cinco cifras a 8,8vw que cuentan desde 0. Fragment.
- Precios: carta con precios grandes. Preguntas: índice con respuesta fija.
- Cierre: otra foto de hábitat (hielo en claro, niebla en oscuro) con "Empezá por este mes." en grande. Tres Mares.
- Pie: una línea y el nombre a todo el ancho. Fragment.
- Selector de tema Claro/Oscuro en la barra superior; si no se elige, sigue al sistema.

Chequeos sobre el build de producción (http://localhost:4173):
- lint: 0 FAIL, 0 WARN.
- inspect: 0 FAIL. Queda un WARN, no-footage: no hay un clip abierto de nieve o niebla que sirva (Wikimedia saturado, solo aparece NASA). Las fotos se mueven con el scroll.
- impeccable detect: 0 anti-patrones. Los avisos de palabras sueltas se resolvieron con text-wrap: pretty.

Pendiente:
- Alojar las fuentes en el sitio.
- Destinos de los botones.
- Política de privacidad.
- Nombres de los fotógrafos de Unsplash (el sitio bloqueó la consulta).

## Prerender (15/12/2026, ADR-0020)

- `npm run build` prerenderiza la página en `dist/index.html`: 27 kB de HTML con todo el texto y las ocho respuestas.
- Verificado con Edge headless:
  - Sin errores de hidratación.
  - Una sola foto por tema sin elección guardada, y la foto del cierre recién al llegar.
  - Sin JavaScript no queda nada con opacity 0.
- Chequeos sobre el build prerenderizado: lint 0/0; inspect 0 FAIL y 1 WARN (no-footage); impeccable detect 0.

## Bosque dibujado en oscuro (15/12/2026, ADR-0021)

- Al usuario las fotos de oscuro (bosque y niebla) le parecieron feas. Pidió algo que no fueran fotos, con la idea de bosque de everswap.com.
- Everswap es una escena 3D en WebGL con texturas pintadas a mano.
- Lo que hice: `Forest.tsx` dibuja laderas de pinos en SVG desde una semilla fija, con niebla que deriva y una luna. Al scrollear, cada ladera se queda atrás según su distancia.
- La ladera más cercana tiene el color del fondo de la página, así que el bosque se funde con lo que sigue.
- El tema claro sigue con las fotos de nieve y hielo. Borré `bosque-*.jpg` y `niebla-*.jpg`.
- Chequeos:
  - Lint: 0/0.
  - Inspect: 0 FAIL y 2 WARN (no-footage; no-real-pictures, porque corre en oscuro y ahí no hay fotos a propósito).
  - Detector de impeccable: 0.
  - Edge headless: sin errores de hidratación; en oscuro no baja ninguna foto.

## Oso caminando y menos espacio (15/12/2026)

- Al usuario le sobraba espacio entre el hero y "Cómo funciona". La banda de huellas (200 px) ya separa: la sección que sigue usa un padding-top de 24 a 48 px en vez de `--gap`.
- En `BearTrail.tsx`, un oso de perfil cruza la banda de izquierda a derecha, a una zancada por paso, y cada huella aparece justo detrás de sus patas traseras.
  - Las patas se balancean en pares diagonales (CSS).
  - Va del color de las huellas (`--paw`), así que en oscuro es un oso negro y en claro un oso polar, siempre sutil.
  - Con movimiento reducido no camina: queda quieto al final del rastro.
- Chequeos:
  - Lint: 0/0.
  - Inspect: 0 FAIL y 2 WARN (no-footage, no-real-pictures).
  - Detector de impeccable: 0.
  - Edge headless: sin errores en los 4 casos de tema.

## Precios rediseñados (15/12/2026)

- Pedido: "rediseñá precios, está muy fea; sorprendeme". Composición de taste-skill: `pricing-itemised-receipt` (redraw desde `pricing-menu-list`), combinada con `pricing-plan-index-live-figure`. Motivo: la oferta es un plan más sucursales extra, o sea, se arma por partes.
- Idea: el comprobante que Grizz imprime en cada venta ("Documento no válido como factura") pasa a ser la lista de precios. Ningún competidor la puede copiar, porque ellos imprimen facturas.
- Lo que se puede tocar: plan (Básico / Pro / Avanzado, este último próximamente), forma de pago (por mes / por año) y sucursales extra (0 a 9, solo Pro y Avanzado). El ticket se reimprime y el total cuenta hasta el valor nuevo.
- Forma:
  - Banda de color `--surface` a todo el ancho.
  - El ticket (`--papel`) sale del borde de arriba como de una impresora y queda fijo mientras bajás.
  - El borde dentado es un `<pattern>` SVG: el detector de impeccable marcaba el `clip-path` como contorno orgánico.
- Supuesto a confirmar: en el plan anual, la sucursal extra cobra 12 × US$4. El doc de precios no dice si lleva los 2 meses gratis.
- Chequeos:
  - Lint: 0/0.
  - Detector de impeccable: 0.
  - Edge headless: sin errores.
  - Inspect: 0 FAIL y 3 WARN. El aviso de márgenes (off-centre, 35 contra 63 px) viene del texto del ticket, que queda adentro de su padding; el papel sí llega al margen.
- Saqué "Fotos de Unsplash" del pie, porque la página ya no usa fotos (ADR-0022).

## Precios, versión sobria (15/12/2026)

- El usuario quiere conservar el ticket como "la opción bonita" y pidió una versión "mucho más elegante y profesional".
- Composición de taste-skill: `pricing-large-typographic-table` (`PricingTable.tsx`).
  - Una tabla real con los tres planes en tipografía grande. Las respuestas van en palabras ("Incluido", "No incluido" en gris, "Sin límite"), sin tildes.
  - Pro se marca solo por el tono de su columna (`--sheet`). Saqué la etiqueta "Recomendado" porque el inspector la leía como etiqueta encima del precio (eyebrow).
  - Hay un selector por mes o por año. En el anual se muestra la equivalencia mensual con centavos (US$12,50).
  - La sucursal extra figura siempre como "US$4 por mes", así que no depende del supuesto del ticket.
- En pantallas de hasta 1099 px, un bloque por plan con solo lo que incluye.
- Para alternar: `/?precios=tabla` muestra la tabla y cualquier otra URL muestra el ticket. Es un shortcut en `App.tsx`; cuando el usuario elija, hay que borrar la versión perdedora y el switch.
- Chequeos:
  - Lint: 0/0.
  - Detector de impeccable: 0.
  - Edge headless: sin errores en las dos versiones.
  - Inspect: 0 FAIL y 3 WARN. El aviso de márgenes viene de la columna Margen de la demo de "Cómo funciona", que termina antes del margen.

## Precios: queda la tabla (15/12/2026)

- El usuario eligió la tabla. Borré el ticket (`Pricing.tsx`, sus estilos y el token `--papel`) y el selector `?precios=`. Ahora la tabla va en el HTML prerenderizado.
- Ya no hace falta confirmar cuánto cuesta la sucursal extra en el plan anual: la tabla dice "US$4 por mes".
- Chequeos:
  - Lint: 0/0.
  - Detector de impeccable: 0.
  - Edge headless: sin errores.
  - Inspect: 0 FAIL y 3 WARN (no-footage; no-real-pictures; off-centre por la demo de "Cómo funciona").

## Precios más chicos y "Sin letra chica" rehecha (15/12/2026)

- Precios: al usuario la tabla le quedaba grande; no veía todos los planes sin scrollear.
  - Filas a `--body` con 11 px de relleno; precio entre 36 y 48 px; encabezado más corto.
  - La tabla mide 810 px y entra en una pantalla de 900.
- "Sin letra chica": las cifras gigantes sueltas no se entendían.
  - Ahora son seis reglas con título y una frase en una grilla de 3 × 2 (2 columnas en tablet, 1 en celular), cada una respaldada por el producto o las preguntas frecuentes.
  - Sumé "Sin débito automático", que sale de la respuesta sobre el pago.
  - Saqué `Figure` de App y el estilo `.figure-xl`.
- Chequeos:
  - Lint: 0/0.
  - Detector de impeccable: 0.
  - Edge headless: sin errores.
  - Inspect: 0 FAIL y los 3 WARN conocidos.

## "Sin letra chica" como tráiler (16/12/2026)

- **Pedido:** que la sección sea un tráiler que avanza con el scroll, con frases y palabras clave. Referencia: manoj-kumar.dev, pero con un bosque y un osito en lugar del cielo y el avión. "Sorprendeme".
- **Idea:** la caminata del oso por su hábitat es el movimiento de cámara. Cada regla es una placa de tráiler, y el cambio de placa es una cortina natural: un tronco (un pilar de hielo, en claro) que pasa pegado a la lente.
- **Escena (`Trailer.tsx`):** sigue el contrato de escenas de taste-skill: escenario sticky, 5 pantallas, scroll nativo, clases `.is-live`/`.is-rest`.
  - Uso Motion y no GSAP: ya está en el proyecto (ADR-0019), y `useScroll` + `useSpring` + `useTransform` alcanzan.
- **Cámara:** lateral, multiplano, con siete capas de crestas y niebla a distintas velocidades.
  - El oso queda quieto en pantalla y sus patas siguen la distancia recorrida: camina solo si scrolleás, y para atrás si volvés.
  - Se inclina en la subida.
- **Guion:** título, seis reglas y el título de nuevo. Al final, el oso queda sobre una loma frente a la luna (el sol, en claro) y la cámara se acerca.
- **Reposo:** es lo que ven el movimiento reducido y el HTML prerenderizado. Póster con el título y el oso en la loma, y las seis reglas en grilla debajo.
- **Celular:** el centro del mundo se corre al 62%, para que el oso y la luna no toquen el borde.
- **Chequeos que corrieron:**
  - Lint de taste-skill: 0/0.
  - Detector de impeccable sobre `Trailer.tsx`: `[]`.
  - Consola sin errores ni avisos de hidratación.
  - En el panel: scroll a 60 fps de mediana, sin desborde horizontal, y reposo revisado en escritorio y celular.
- **Chequeos que no corrieron:** `inspect.mjs`, `scenes.mjs`, el detector sobre la URL y el script de hidratación. Edge headless se cierra al arrancar (código 0) mientras tiene una actualización pendiente (158 → 159); se arregla reiniciando Edge.
- **Peso:** el HTML pasó de 112 kB a 184 kB (68 kB con gzip). Lo más pesado son las crestas con pinos.
