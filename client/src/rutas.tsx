import type { ReactNode } from 'react'
import { createBrowserRouter, Navigate, useLocation, useRouteError } from 'react-router'
import { Estado } from './componentes/Estado'
import { Marco } from './componentes/Marco'
import { SECCIONES, useNegocio } from './negocio'
import { Ajustes } from './pantallas/Ajustes'
import { CompraDetalle } from './pantallas/CompraDetalle'
import { CompraNueva } from './pantallas/CompraNueva'
import { Compras } from './pantallas/Compras'
import { Comprobante } from './pantallas/Comprobante'
import { Entrar } from './pantallas/Entrar'
import { Equipo } from './pantallas/Equipo'
import { Gastos } from './pantallas/Gastos'
import { Importar } from './pantallas/Importar'
import { Inicio } from './pantallas/Inicio'
import { Invitacion } from './pantallas/Invitacion'
import { MiNegocio } from './pantallas/MiNegocio'
import { Movimientos } from './pantallas/Movimientos'
import { Precios } from './pantallas/Precios'
import { ProductoDetalle } from './pantallas/ProductoDetalle'
import { ProductoNuevo } from './pantallas/ProductoNuevo'
import { Productos } from './pantallas/Productos'
import { Promociones } from './pantallas/Promociones'
import { Stock } from './pantallas/Stock'
import { Transferencias } from './pantallas/Transferencias'
import { Vender } from './pantallas/Vender'
import { VentaDetalle } from './pantallas/VentaDetalle'
import { Ventas } from './pantallas/Ventas'
import { useSesion } from './sesion'

/** The owner starts at the month's numbers; the team, at the counter. */
function Portada() {
  return useNegocio().rol === 'dueno' ? <Inicio /> : <Navigate to="/vender" replace />
}

function Adentro({ children }: { children: ReactNode }) {
  return useSesion().adentro ? children : <Entrar />
}

/** A screen that not every role opens. The menu hides it; an address typed by hand gets an answer. The API checks it again. */
function Solo({ seccion, gestion, carga, children }: { seccion: string; gestion?: boolean; carga?: boolean; children: ReactNode }) {
  const { rol, soloLectura } = useNegocio()
  const { pathname } = useLocation()
  const suyo = SECCIONES.find((s) => s.a === seccion)?.roles.includes(rol) && (!gestion || rol !== 'empleado')
  if (suyo && carga && soloLectura)
    return <Estado key={pathname} tipo="vacio" titulo="La cuenta está en solo lectura: no se puede cargar nada nuevo." texto={rol === 'dueno' ? 'Elegí un plan para volver a cargar.' : 'Cuando el dueño elija un plan, vas a poder cargar de nuevo.'} />
  if (suyo) return children
  return <Estado key={pathname} tipo="vacio" titulo="Esta sección no es para tu rol." texto="Si la necesitás, pedile al dueño del negocio que te cambie el rol." />
}

/** A screen that broke while drawing: said in words, with a way out, instead of the router's page for developers. */
function Fallo() {
  const error = useRouteError()
  console.error(error)
  return (
    <main className="pagina">
      <Estado tipo="error" error={new Error('Algo falló al mostrar esta pantalla.')} reintentar={() => window.location.reload()} />
    </main>
  )
}

/** `gestion`: not for employees. `carga`: it only loads new things, so it is closed while the account is read-only. */
const de = (seccion: string, path: string, pantalla: ReactNode, { gestion = false, carga = false } = {}) => ({
  path,
  element: (
    <Solo seccion={seccion} gestion={gestion} carga={carga}>
      {pantalla}
    </Solo>
  ),
})

// Amplify rewrites every path to index.html (ADR-0011).
export const rutas = createBrowserRouter([
  {
    path: '/invitacion',
    errorElement: <Fallo />,
    element: (
      <Adentro>
        <Invitacion />
      </Adentro>
    ),
  },
  {
    path: '/',
    errorElement: <Fallo />,
    element: (
      <Adentro>
        <Marco />
      </Adentro>
    ),
    children: [
      { index: true, element: <Portada /> },
      de('/vender', 'vender', <Vender />),
      de('/ventas', 'ventas', <Ventas />),
      de('/ventas', 'ventas/:id', <VentaDetalle />),
      de('/ventas', 'ventas/:id/comprobante', <Comprobante />),
      de('/productos', 'productos', <Productos />),
      de('/productos', 'productos/nuevo', <ProductoNuevo />, { gestion: true, carga: true }),
      de('/productos', 'productos/importar', <Importar />, { gestion: true, carga: true }),
      de('/productos', 'productos/precios', <Precios />, { gestion: true, carga: true }),
      de('/productos', 'productos/:id', <ProductoDetalle />),
      de('/stock', 'stock', <Stock />),
      de('/stock', 'stock/movimientos/:variante', <Movimientos />, { gestion: true }),
      de('/stock', 'stock/ajustes', <Ajustes />, { gestion: true }),
      de('/stock', 'stock/transferencias', <Transferencias />, { gestion: true }),
      de('/compras', 'compras', <Compras />),
      de('/compras', 'compras/nueva', <CompraNueva />, { carga: true }),
      de('/compras', 'compras/:id', <CompraDetalle />),
      de('/promociones', 'promociones', <Promociones />),
      de('/gastos', 'gastos', <Gastos />),
      de('/equipo', 'equipo', <Equipo />),
      de('/negocio', 'negocio', <MiNegocio />),
      { path: '*', element: <Estado tipo="vacio" titulo="Esta página no existe." /> },
    ],
  },
])
