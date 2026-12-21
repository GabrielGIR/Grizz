# Notas de debugging

> Problemas que aparecieron trabajando en Grizz: el síntoma, la causa y cómo se resolvió, para reconocerlos la próxima vez.
> Las entradas del 21/12/2026 son de la sesión que hizo la página de privacidad de la landing y la primera entrega de la app ([registro](../registro/2026-12-21.md)).

---

## 1. Entorno y herramientas

### Un host externo responde 403 desde la sesión en la nube
- **Síntoma**: `curl: (56) CONNECT tunnel failed, response 403`, y en el registro del proxy, `api.fontshare.com:443 — connect_rejected, HTTP 403 (this session's network settings don't allow this host)`.
- **Causa**: el entorno de la nube permite solo una lista de hosts. El entorno Default no tenía Fontshare.
- **Solución**: se creó un entorno personal "Grizz" con `api.fontshare.com` y `cdn.fontshare.com`. Después las fuentes pasaron a servirse desde el propio sitio ([ADR-0023](../adr/0023-paginas-y-fuentes-propias-landing.md)), así que ese permiso ya no hace falta para construir.
- **El "zip" de la licencia de Fontshare no era un zip** (`End-of-central-directory signature not found`). La licencia se leyó de los metadatos de las fuentes con fontTools: ITF Free Font License.

### `openapi-typescript` no se instala junto a TypeScript 7
- **Síntoma**: `npm error code ERESOLVE … Found: typescript@7.0.2 … peer typescript@"^5.x" from openapi-typescript@7.13.0`. Con `overrides` tampoco anduvo (`sh: 1: openapi-typescript: not found`).
- **Causa**: `openapi-typescript` 7.13.0 pide TypeScript 5 como dependencia par, y la app usa el 7.
- **Solución**: no se instala. `npm run api` lo corre con `npx --yes -p openapi-typescript@7.13.0 -p typescript@5.9.3 openapi-typescript ../openapi.yaml -o src/api/esquema.d.ts`.

### Los commits salían con otro autor
- **Síntoma**: el commit `6f1de91` tenía autor `Claude` y las líneas `Co-Authored-By` y `Claude-Session`. El dueño del proyecto no quiere aparecer con un colaborador.
- **Causa**: el git del entorno de la nube viene configurado con esa identidad y esas líneas.
- **Solución**: los commits se hacen con las variables `GIT_AUTHOR_NAME`, `GIT_AUTHOR_EMAIL`, `GIT_COMMITTER_NAME` y `GIT_COMMITTER_EMAIL` del autor del proyecto, y sin líneas agregadas. El commit ya hecho se rehízo con `git commit-tree <commit>^{tree} -p <padre>` y quedó como `b7d880a`. El acuerdo está en el `CLAUDE.md` del repo.

### Un aviso pide commitear archivos que no van al repo
- **Síntoma**: al terminar, "There are untracked files in the repository. Please commit and push these changes to the remote branch."
- **Causa**: capturas de pantalla sueltas en el repo.
- **Solución**: las capturas no se commitean. Se guardan fuera del repo, o en una carpeta que git ignora (como `client/pruebas/capturas/`).

### Un `.env` de `client/` no se commitea
- **Síntoma**: `client/.env` y `client/.env.vista` no aparecían en `git status`.
- **Causa**: el `.gitignore` de la raíz ignora `.env` y `.env.*`.
- **Solución**: la configuración que no es secreta pasó al código. El build de vista se reconoce con `import.meta.env.MODE === 'vista'`, y la URL de la API tiene un valor por defecto (`VITE_API_URL ?? '/v1'`). Los `.env` no se usan.

### Playwright en la sesión de la nube
- Está instalado Playwright 1.63.0, con Chromium en `/opt/pw-browsers`. No hay que correr `playwright install`: otra versión no encuentra ese navegador. La app fija la misma versión en `devDependencies`.
- No hay Safari: lo que se probó, se probó en Chromium.
- La herramienta de navegador crea una carpeta `.playwright-mcp/` en la raíz, con su propio `.gitignore`. Se puede borrar.

### La vista previa en Claude ignora cosas del navegador
- **Síntoma**: en la vista previa de la app, imprimir no hacía nada.
- **Causa**: el frame donde se muestra la vista previa ignora `window.print`, bloquea los service workers y las descargas, y pasa a la página solo un `#nombre` del hash.
- **Solución**: la app no usa un service worker para simular la API (ver [ADR-0024](../adr/0024-app-con-api-simulada.md)). El build de vista usa rutas con `#/…` y rutas relativas, y en el comprobante muestra una nota en lugar del botón de imprimir.

---

## 2. Landing

### Las capturas de página completa salían vacías debajo del primer pliegue
- **Causa**: los bloques que aparecen al hacer scroll (`Reveal`) arrancan ocultos y una captura no hace scroll. Además, con movimiento reducido quedaban ocultos (falla F3, abajo).
- **Solución**: capturar sección por sección con scroll real. `Reveal` ya no oculta nada con movimiento reducido.

### Fallas del QA de navegador (F1 a F8)
| Falla | Síntoma | Solución |
|-------|---------|----------|
| F1 (alta) | Con más de 720 px, el dibujo del pie tapaba los links del pie: un clic no llegaba. | `.footer-mark` con `pointer-events: none`. |
| F2 (alta) | El bloque de movimiento reducido estaba antes que las animaciones en el CSS y no las anulaba. | Moverlo después. |
| F3 (alta) | Con movimiento reducido, `Reveal` dejaba los bloques con opacidad 0. | No ocultar con movimiento reducido. |
| F4 (media) | Sin JavaScript se leía 1 de las 8 respuestas de las preguntas frecuentes. | Las 8 llegan visibles en el HTML hasta que hidrata. |
| F5 (media) | El parallax del hero corría con movimiento reducido. | Apagarlo. |
| F6 (baja) | Después de cambiar el tamaño de la ventana, el `tabIndex` de las preguntas quedaba en −1. | Recalcularlo. |
| F7 (baja) | El foco de teclado caía en un bloque con opacidad 0. | Una variante `focused` que lo muestra al instante. Medía 0,62 de opacidad; después, 1. |
| F8 (baja) | Inicio y Fin no andaban en las preguntas, y el panel no recibía foco. | Agregar las teclas y hacer enfocable el panel. |

### Un clic en un link del pie no llegaba en las pruebas
- **Síntoma**: `page.click: Timeout 30000ms exceeded … <main id="contenido"> subtree intercepts pointer events`.
- **Causa**: el pie se revela al final de la página: hasta llegar abajo, el contenido lo tapa.
- **Solución**: hacer scroll hasta el final antes del clic.

### Un dato pendiente de la política no se detectaba
- **Síntoma**: el build no avisaba que faltaba `{{REGION_AUTH0}}`.
- **Causa**: la expresión que busca los marcadores era `[A-Z_]+`, sin dígitos.
- **Solución**: `[A-Z0-9_]+`. Ahora el build avisa `pending before launch: FECHA, RAZON_SOCIAL, EMAIL, CUIT, DOMICILIO, REGION_AUTH0`.

### Un link a un ADR no llevaba a la sección
- **Causa**: el ancla `#legales` no existía.
- **Solución**: `#6-pendientes-fuera-del-backend`.

---

## 3. App: tipos y linter

| Error | Causa | Solución |
|-------|-------|----------|
| `TS2339: Property 'focus' does not exist on type 'Element'` | `querySelector` devuelve `Element`. | `querySelector<HTMLButtonElement>(…)`. |
| `TS1294: This syntax is not allowed when 'erasableSyntaxOnly' is enabled` | Propiedades declaradas en el constructor (`constructor(readonly status: number)`). | Campos explícitos en la clase (`Problema` de la simulación). |
| `React.RefObject` / `React.Ref` sin `React` | Se usaba el espacio de nombres sin importarlo. | `import type { RefObject, Ref } from 'react'`. |
| Un `sumar` local tapaba el de `formato.ts` | Mismo nombre. | El local se llama `mover`. |
| oxlint `react(purity)` en el marco | `Date.now()` durante el render. | `const [ahora] = useState(Date.now)`. |
| oxlint `react(set-state-in-effect)` en el marco | Cerrar el menú del celular en un efecto al navegar. | Estado derivado: el menú está abierto si `abiertoEn === pathname`. |
| oxlint `react(only-export-components)` | Archivos que exportan componentes y constantes. | Son avisos, no errores: solo afectan al recargado en caliente. Quedan así. |

---

## 4. App: comportamiento

### El segundo pago se completaba con un "falta" viejo
- **Síntoma**: con Efectivo $60.000 escrito, agregar Mercado Pago lo llenaba con $102.400 en lugar de $42.400.
- **Causa**: la vista previa se pide 180 ms después del último cambio y la respuesta tarda; el pago nuevo tomaba la vista previa anterior.
- **Solución**: el pago nuevo queda marcado para completarse (`completar`) y se llena recién cuando la vista previa está al día con lo que hay en pantalla. Si la persona escribe antes, no se pisa.

### El comprobante mostraba la línea con el descuento por medio de pago ya restado
- **Síntoma**: un producto de $100.000 pagado en efectivo con 5 % aparecía a $95.000 en su línea.
- **Causa**: el contrato tenía un solo monto por línea, el que reparte el descuento por medio de pago (RN-15).
- **Solución**: cambio de contrato. Cada línea trae `importe` (antes del descuento) y `total` (después). Ver las [notas de la API](api-contrato.md#7-cambios-al-contrato-en-esta-entrega).

### El dashboard dependía del reloj del dispositivo
- **Causa**: la app calculaba "el mes en curso" con la fecha de la computadora.
- **Solución**: `mes` es opcional en `/dashboard` y el servidor decide el mes en curso en la zona horaria del negocio.

### Pesos con centavos que nadie cobró en el dashboard
- **Síntoma**: en octubre, "Casco integral $1.210.066,44".
- **Causa**: la simulación repartía los totales de cada mes entre los productos con una proporción y una variación, y el reparto dejaba centavos.
- **Solución**: el reparto se hace en pesos enteros. Los montos sin inflación y en dólares también se redondean a unidades enteras, porque son estimaciones; así las filas suman.

### Un monto mal escrito aparecía como "No hay conexión"
- **Síntoma**: mandar a la simulación un monto `abc` mostraba "No hay conexión con Grizz.".
- **Causa**: la simulación convertía el texto con `BigInt`, que lanza una excepción, y esa excepción llegaba a la app como una falla de red.
- **Solución**: la simulación valida el cuerpo contra los patrones del contrato y responde 400. Cualquier otra excepción sale como 500 en problem+json, nunca como "sin conexión".

### Una cantidad decimal quedaba en "Calculando…"
- **Síntoma**: escribir 1,5 en un producto por unidad dejaba Cobrar en "Calculando…" sin explicar nada.
- **Causa**: la pantalla aceptaba la cantidad, el servidor la rechazaba con 422 y la pantalla no mostraba ese error.
- **Solución**: la pantalla marca la cantidad ("La cantidad va en unidades enteras.") y no la manda. Además, si el servidor rechaza la vista previa por otra razón, Cobrar muestra su mensaje.

### Un lector de códigos rápido no agregaba el producto
- **Síntoma**: tipeando un código con 5 ms entre teclas y Enter, la Bujía (que no está entre los más vendidos) no se agregaba y el código quedaba en el campo.
- **Causa**: la búsqueda espera 150 ms después de la última tecla. El Enter llegaba antes y buscaba en la lista vieja.
- **Solución**: si la lista en pantalla no corresponde a lo escrito, Enter consulta a la API en el momento y agrega la coincidencia exacta o el único resultado.

### Con la cuenta vencida, Vender mostraba el mostrador
- **Causa**: la guía de permisos dice que una cuenta en solo lectura recibe 402 en todo lo que no es `GET`, y la vista previa es un `POST`: la pantalla habría quedado mostrando errores.
- **Solución**: en solo lectura, Vender muestra el estado de la cuenta en lugar del mostrador.

### Una dirección de dos segmentos mostraba la página de error de React Router
- **Síntoma**: `/a/b` mostraba "Unexpected Application Error! 404 Not Found", un texto para desarrolladores.
- **Solución**: una ruta `*` que dice "Esta página no existe." dentro del marco, y un `errorElement` para las pantallas que fallan al dibujarse.

### Con `VITE_SIMULAR=no` la app quedaba en blanco
- **Causa**: la sesión lanzaba un error a propósito (falta Auth0) y nada lo atrapaba.
- **Solución**: muestra "Falta conectar Auth0." hasta que se conecte.

### Layout
| Síntoma | Causa | Solución |
|---------|-------|----------|
| En un celular de 390 px, el dashboard medía 460 px de ancho. | La grilla de `.pagina` dejaba crecer a los hijos según su contenido. | `grid-template-columns: minmax(0, 1fr)`. |
| El "12,7 %" de la barra segmentada se partía en dos renglones. | Segmento angosto. | `white-space: nowrap`, con el texto recortado. |
| La columna de productos de la tabla era angosta. | La tabla repartía el ancho. | `min-width: 10em` en el nombre. |
| La lista de resultados de Vender era muy larga en el celular. | Sin alto máximo. | `max-height: 340px` a 900 px o menos. |

### Textos
- "quedan 1" pasó a "queda 1", en la pantalla y en la simulación.
- La venta precargada decía "Casco integral · Talle M · Negro" y las nuevas "Casco integral · M · Negro". Ahora todas van sin el nombre del atributo.
- Los dos aceites (1 L y 4 L) tenían el mismo SKU, `ACE-4T`, contra RN-06. El SKU se arma con hasta tres palabras del nombre (`ACE-4T-1`, `ACE-4T-4`) y los datos fallan al cargar si dos se repiten.
- En "Sin inflación", el mes sin IPC decía "en pesos de noviembre" mientras la nota decía que quedaba en pesos de diciembre. Ahora el título dice "en pesos de diciembre"; el gráfico de meses sigue en pesos de noviembre.

---

## 5. Pruebas

### Un `getByLabel` encontraba dos elementos
- **Síntoma**: `getByLabel('Producto') resolved to 2 elements`.
- **Causa**: la sección del buscador tenía `aria-labelledby` apuntando a la etiqueta del campo, así que la sección también se llamaba "Producto".
- **Solución**: se le quitó `aria-labelledby` a la sección.

### "Sin inflación cambia la cifra" fallaba, pero la app estaba bien
- **Causa**: en noviembre, sin inflación es igual a pesos, porque noviembre es el último mes con IPC: es la base.
- **Solución**: la prueba se partió en dos: noviembre es la base (misma cifra) y octubre sin inflación cambia ($535.392).

### "El menú se cierra al navegar" fallaba a veces
- **Causa**: la prueba miraba antes de que terminara la navegación.
- **Solución**: una espera de 300 ms en la prueba. La app estaba bien.
