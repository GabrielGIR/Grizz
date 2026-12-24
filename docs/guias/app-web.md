# Guía de la app web (`client/`)

> Qué ve cada persona, cómo está armada y por qué. Para levantarla: [desarrollo local](desarrollo-local.md).
> Nació en la rama `front-testing` contra una API simulada. Acá usa la de verdad, y tiene todas las pantallas del MVP.

---

## 1. Qué ve cada rol

El menú sale de la [matriz de permisos](../requisitos/mvp.md#2-roles). Está en `SECCIONES`, en `src/negocio.tsx`.

| Sección | Dueño | Encargado | Empleado | Qué se hace |
|---------|:-----:|:---------:|:--------:|-------------|
| Inicio | ✓ | | | Cuánto ganaste en el mes, en pesos, sin inflación y en dólares |
| Vender | ✓ | ✓ | ✓ | El mostrador |
| Ventas | ✓ | ✓ | ✓ | Las del día y las anteriores, el comprobante, anular y devolver |
| Productos | ✓ | ✓ | ✓ | El catálogo, importar desde una planilla y cambiar precios en lote |
| Stock | ✓ | ✓ | ✓ | Cuánto hay, ajustes, transferencias y el historial de cada producto |
| Compras | ✓ | ✓ | | Lo que entra, y a qué costo |
| Promociones | ✓ | ✓ | | Crearlas y prenderlas o apagarlas |
| Gastos | ✓ | | | Lo que no es mercadería |
| Equipo | ✓ | | | Invitar y dar de baja |
| Negocio y plan | ✓ | | | Sucursales, plan, exportar los datos y pedir la baja |

- El empleado **mira** productos, stock y ventas: los botones para cambiar algo no aparecen.
- **El menú no es la seguridad.** La API vuelve a controlar cada pedido, y los costos no salen del servidor para quien no puede verlos. Si alguien toca la app para mostrar un botón escondido, recibe un `403`.
- Con la cuenta vencida, las pantallas que solo cargan cosas se cierran. Las demás se siguen viendo.

---

## 2. Cómo está armada

```
client/
  src/
    api/            el cliente, los tipos que salen del contrato y las consultas compartidas
    pantallas/      una por ruta
    componentes/    lo que usa más de una pantalla
    sesion.tsx      quién entró: Auth0, o el ingreso local
    negocio.tsx     en qué negocio está, con qué rol y qué plan
    memoria.ts      lo que quedó a medio cargar
    formato.ts      montos, cantidades y fechas, en argentino
    rutas.tsx       qué dirección abre qué pantalla
  pruebas/          las pruebas en un navegador de verdad
  csp.json          qué puede hacer la página en el navegador
```

**Para entender una pantalla**, seguí `Gastos.tsx`: es corta y tiene todo. Una consulta que trae la lista, un formulario, el envío, y qué se vuelve a pedir después.

### El viaje de un dato

1. La pantalla pide algo con `useQuery`, de TanStack Query. Se guarda en memoria con una clave `[qué, negocio, …]`.
2. `api/cliente.ts` le agrega el token y el negocio (`X-Negocio-Id`).
3. Los tipos salen de `openapi.yaml`: si la API cambia un campo, **la app no compila**.
4. Al guardar algo, `useCambio` marca como viejas las claves que ese cambio afecta, y se vuelven a pedir solas.

---

## 3. Decisiones y por qué

### La plata es texto

Los montos llegan como `"4820000.00"` y se muestran sin convertirlos a número. JavaScript guarda los decimales de forma aproximada: `0.1 + 0.2` da `0.30000000000000004`.

**El total de una venta no lo suma la app**: viene del servidor, que es el que cobra. Las pocas cuentas que hace la app (cuánto falta pagar, el total de una compra mientras la cargás) usan `sumar` y `multiplicar`, de `formato.ts`, que trabajan con enteros y son exactas.

### El total lo dice el servidor

Mientras armás una venta, la app pide una **vista previa** en cada cambio. Al cobrar, manda el total que viste. Si el servidor calcula otro, porque alguien cambió un precio en el medio, no cobra: avisa y muestra el nuevo.

### Un reintento no duplica

Si se corta internet justo al cobrar, no se sabe si la venta entró. Por eso cada documento lleva un ID que genera la app **al mandarlo**, y lo conserva hasta saber qué pasó. Tocar «Cobrar» de nuevo manda el mismo ID, y el servidor contesta «ya está» en lugar de vender dos veces.

Cuando no se sabe, la app lo dice: *«Grizz no respondió, y puede haberse registrado igual»*. Y si en el medio cambiaste algo, te muestra la que sí había entrado y te pregunta si esta es otra. Todo eso está en `useAlta`, en `api/consultas.ts`.

### Lo que estabas cargando no se pierde

La venta y la compra a medio cargar se guardan en la pestaña (`sessionStorage`), por persona y por sucursal. Podés ir a crear un producto y volver. Si otra persona entra en la misma compu, no ve lo tuyo.

No es para vender sin conexión: sin internet, no se cobra ([ADR-0033](../adr/0033-decisiones-al-construir-el-mvp.md), decisión 35).

### El lector de códigos es un teclado

Escribe el código y aprieta Enter, muy rápido, donde esté el cursor. En Vender, si el cursor no está en ningún campo, lo que se escribe **va al buscador**. Y si lee antes de que la búsqueda termine, la app pregunta en el momento.

### El token vive en memoria

Nada de `localStorage`: un script malicioso no lo encuentra. Al recargar, se pide otro a Auth0 sin que la persona lo note. En tu compu, el ingreso local sí usa `localStorage`, porque no protege nada.

### Reglas del navegador (CSP)

`csp.json` dice de dónde puede cargar cosas la página y a quién le puede hablar. Aunque alguien lograra meter un script, no se ejecuta. Amplify las manda en producción, y `npm run verificar` también: **si agregás un servicio externo y te olvidás de sumarlo ahí, la prueba falla antes que tus clientes**.

---

## 4. Agregar una pantalla

1. Creala en `src/pantallas/`, copiando la que más se parezca.
2. Sumala a `src/rutas.tsx`. Con `gestion: true` no la abre un empleado; con `carga: true` se cierra si la cuenta está vencida.
3. Si va en el menú, a `SECCIONES` en `src/negocio.tsx`.
4. Los tres estados siempre: cargando, error y vacío. `componentes/Estado.tsx` ya los tiene.
5. Una prueba en `pruebas/verificar.mjs`.

| Usá | Para |
|-----|------|
| `<Campo>` y los demás de `Formulario.tsx` | Todo formulario. Atan la etiqueta y el error al campo, que es lo que lee un lector de pantalla |
| `pesos()`, `fechaLarga()` y las demás de `formato.ts` | Mostrar cualquier número o fecha |
| `useCambio` | Guardar un cambio y refrescar lo que afecta |
| `useAlta` | Lo mismo para una venta, una compra o un gasto nuevos: agrega el ID y evita duplicar |
| `usePaginas` con `<Lista>` | Una lista larga |

El código está en inglés en los comentarios y en español en los nombres y en lo que se ve, como empezó en `front-testing`.

---

## 5. Variables

Van en `client/.env.local`, que git ignora. En producción las pone el workflow **Publicar**.

| Variable | Qué es | Sin ella |
|----------|--------|----------|
| `VITE_API_URL` | Dónde está la API | La misma dirección que la app. En tu compu, Vite le pasa los pedidos |
| `VITE_AUTH0_DOMAIN`, `VITE_AUTH0_CLIENT_ID`, `VITE_AUTH0_AUDIENCE` | Los datos de Auth0. Van juntas | Se entra con un email, sin contraseña. Solo funciona si la API está en tu compu |
| `VITE_CONTACTO` | A dónde escribir para pagar | Esa frase no aparece |

**Todo lo que empieza con `VITE_` queda a la vista** en el navegador de cualquiera. Nunca pongas ahí una clave.

---

## 6. Las pruebas

`npm run verificar` abre un Chromium y usa la app como una persona, contra la API de verdad y con los tres roles: vende, devuelve, importa, invita. También la revisa en un celular y en tema oscuro, y falla ante cualquier error en la consola del navegador.

`npm run verificar:auth0` prueba el ingreso con un Auth0 simulado: entrar, renovar el token, y qué pasa si la sesión venció o la regla rechaza a alguien.

**No está probado**: Safari y Firefox, lectores de pantalla reales y la impresión en una ticketera.
