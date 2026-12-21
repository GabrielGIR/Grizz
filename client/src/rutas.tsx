import { createBrowserRouter, createHashRouter, Navigate } from 'react-router'
import type { RouteObject } from 'react-router'
import { Marco } from './componentes/Marco'
import { puede, useNegocio } from './negocio'
import { Comprobante } from './pantallas/Comprobante'
import { Entrar } from './pantallas/Entrar'
import { Inicio } from './pantallas/Inicio'
import { Proxima } from './pantallas/Proxima'
import { Vender } from './pantallas/Vender'
import { useSesion } from './sesion'

/** The owner starts at the month's numbers; the team, at the counter. */
function Portada() {
  const { rol } = useNegocio()
  return puede.verDashboard(rol) ? <Inicio /> : <Navigate to="/vender" replace />
}

function Raiz() {
  const { actual } = useSesion()
  return actual ? <Marco /> : <Entrar />
}

const arbol: RouteObject[] = [
  {
    path: '/',
    element: <Raiz />,
    children: [
      { index: true, element: <Portada /> },
      { path: 'vender', element: <Vender /> },
      { path: 'ventas/:id', element: <Comprobante /> },
      { path: ':seccion', element: <Proxima /> },
    ],
  },
]

// Amplify rewrites every path to index.html (ADR-0011); the preview build has no such rewrite, so it routes on the hash.
export const rutas = import.meta.env.MODE === 'vista' ? createHashRouter(arbol) : createBrowserRouter(arbol)
