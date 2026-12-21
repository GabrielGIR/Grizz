import { useQueryClient } from '@tanstack/react-query'
import { createContext, useCallback, useContext, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { SIMULADA, usarToken } from './api/cliente'
import { Estado } from './componentes/Estado'
import { tokenSimulado } from './simulacion/servidor'
import type { PlanSimulado } from './simulacion/servidor'
import type { Rol } from './simulacion/datos'

// Who is signed in. With the simulated API it is a choice made on the sign-in screen;
// with the real one, Auth0's (ADR-0010): @auth0/auth0-react goes here, and nothing past this file changes.

type Simulada = { rol: Rol; plan: PlanSimulado }

type Sesion = {
  /** null: nobody signed in. */
  actual: Simulada | null
  entrar: (s: Simulada) => void
  salir: () => void
}

const CLAVE = 'grizz-sim'
const Contexto = createContext<Sesion | null>(null)

function guardada(): Simulada | null {
  try {
    const s = JSON.parse(localStorage.getItem(CLAVE) ?? 'null')
    if (s && ['dueno', 'encargado', 'empleado'].includes(s.rol) && ['prueba', 'basico', 'pro', 'vencida'].includes(s.plan)) return s
  } catch {
    // Storage unavailable or damaged: sign in again.
  }
  return null
}

export function SesionProvider({ children }: { children: ReactNode }) {
  // shortcut: without the simulation there is no sign-in yet; Auth0's provider replaces this branch (ADR-0010).
  if (!SIMULADA)
    return (
      <main className="pagina">
        <Estado tipo="vacio" titulo="Falta conectar Auth0." texto="Esta versión de la app solo anda con la API simulada: corréla sin VITE_SIMULAR=no." />
      </main>
    )
  return <SesionSimulada>{children}</SesionSimulada>
}

function SesionSimulada({ children }: { children: ReactNode }) {
  const cliente = useQueryClient()
  const [actual, setActual] = useState<Simulada | null>(guardada)
  usarToken(async () => (actual ? tokenSimulado(actual.rol, actual.plan) : null))

  const cambiar = useCallback(
    (s: Simulada | null) => {
      try {
        if (s) localStorage.setItem(CLAVE, JSON.stringify(s))
        else localStorage.removeItem(CLAVE)
      } catch {
        // The choice lasts until reload.
      }
      // Another user sees other data: nothing cached may carry over.
      cliente.clear()
      setActual(s)
    },
    [cliente],
  )
  const valor = useMemo(() => ({ actual, entrar: cambiar, salir: () => cambiar(null) }), [actual, cambiar])
  return <Contexto.Provider value={valor}>{children}</Contexto.Provider>
}

export function useSesion() {
  const s = useContext(Contexto)
  if (!s) throw new Error('useSesion fuera de SesionProvider')
  return s
}
