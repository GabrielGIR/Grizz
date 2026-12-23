# Grizz · app

La app que se usa después de iniciar sesión, en React + Vite + TypeScript. Mientras la API no existe, responde con una API simulada que sigue el contrato ([ADR-0024](../docs/adr/0024-app-con-api-simulada.md)).

```bash
npm install
npm run dev         # desarrollo en http://localhost:5174
npm run api         # regenera src/api/esquema.d.ts desde ../openapi.yaml
npm run build       # tipos del contrato, typecheck y build de la SPA en dist/
npm run build:vista # build con rutas relativas y rutas con #, para alojarla en cualquier carpeta
npm run lint        # oxlint
npm run verificar   # build y verificaciones en Chromium con cada rol y plan; capturas en pruebas/capturas/
```

`npm run api` usa `openapi-typescript` con TypeScript 5 vía `npx`, porque esa herramienta todavía pide TypeScript 5 y el proyecto usa el 7.

`npm run verificar` usa Playwright: la primera vez en una máquina, `npx playwright install chromium`.

La guía completa (pantallas, roles y planes, cifras esperadas, la API simulada, cómo conectar la real y las limitaciones) está en [`docs/guias/app-web.md`](../docs/guias/app-web.md).

## Qué hay

- **Entrar** (simulado): elegir con quién entrar (dueña, encargado de Centro, empleada de Norte) y el estado del plan (en prueba, básico, Pro, vencida). Auth0 reemplaza esta pantalla (ADR-0010).
- **Marco**: el negocio, la sucursal (el dueño la elige), las secciones que ve cada rol, el aviso del plan y un panel de simulación para cambiar rol y plan sin salir.
- **Inicio** (solo el dueño, CU-18): ganancia del mes, ventas, costo, gastos, la ganancia de los últimos meses, el margen por categoría y por producto y las ventas por medio de pago. En Pro, sin inflación y en dólar oficial o blue.
- **Vender** (CU-12): buscar por nombre, SKU o código de barras (Enter agrega, como un lector), promociones por línea y por medio de pago, precio manual para dueño y encargado, uno o varios pagos. Los totales vienen de `POST /ventas/vista-previa`.
- **Comprobante** (CU-16): A4 o ticket de 80 mm, para imprimir o guardar en PDF desde el diálogo del navegador.
- El resto de las secciones avisa que viene en la próxima entrega. Una sección de otro rol, abierta por dirección, dice que no es para ese rol.
- Con la cuenta vencida, Vender muestra que la cuenta está en solo lectura: la API rechaza hasta la vista previa (402).

## Carpetas

- `src/api/`: el cliente tipado (`openapi-fetch`), los tipos generados y las consultas de TanStack Query.
- `src/simulacion/`: los datos de ejemplo y la API simulada. Se borra cuando exista la API. Sin variables, la app usa la simulada; con `VITE_SIMULAR=no` llama a la real, en `VITE_API_URL` (por defecto `/v1`).
- `src/pantallas/`, `src/componentes/`: pantallas y piezas compartidas (marco, estados, gráficos).
- `pruebas/verificar.mjs`: las verificaciones de `npm run verificar`.
- `src/formato.ts`: montos, cantidades y fechas en formato argentino, como texto, sin pasar por números de coma flotante.

## Fuentes

Las mismas que la landing (Switzer y Cabinet Grotesk, de ITF, licencia ITF Free Font License), en `public/fuentes`. Ver `../landing/README.md`.
