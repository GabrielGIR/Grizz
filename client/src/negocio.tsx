import { createContext, useCallback, useContext, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { usePermisos, useSucursales, useYo } from './api/consultas'
import type { S } from './api/cliente'
import { Estado } from './componentes/Estado'

// The business the person works in, their role and its plan: what every screen asks before drawing.

type Funcion = S['Permisos']['funciones'][number]

export type Negocio = {
  id: string
  nombre: string
  zona: string
  usuario: S['Yo']['usuario']
  rol: S['Rol']
  permisos: S['Permisos']
  sucursales: S['Sucursal'][]
  /** Where this person sells: their own branch, or the one the owner picked. */
  sucursal: S['Sucursal']
  elegirSucursal: (id: string) => void
  /** Vencida or baja solicitada: read and export only (RN-28, RN-30). */
  soloLectura: boolean
  tiene: (f: Funcion) => boolean
}

const Contexto = createContext<Negocio | null>(null)
const CLAVE = 'grizz-sucursal'

function sucursalGuardada() {
  try {
    return localStorage.getItem(CLAVE)
  } catch {
    return null
  }
}

export function NegocioProvider({ children }: { children: ReactNode }) {
  const yo = useYo()
  // shortcut: the first membership; a person in several businesses gets a picker when that case reaches the app.
  const membresia = yo.data?.membresias[0]
  const id = membresia?.negocio.id
  const permisos = usePermisos(id)
  const sucursales = useSucursales(id)
  const [elegida, setElegida] = useState(sucursalGuardada)

  const elegirSucursal = useCallback((s: string) => {
    try {
      localStorage.setItem(CLAVE, s)
    } catch {
      // Lasts until reload.
    }
    setElegida(s)
  }, [])

  const valor = useMemo((): Negocio | null => {
    if (!yo.data || !membresia || !permisos.data || !sucursales.data?.length) return null
    const propia = permisos.data.sucursal_id
    const sucursal =
      sucursales.data.find((s) => s.id === (propia ?? elegida)) ?? sucursales.data.find((s) => s.id === propia) ?? sucursales.data[0]
    const p = permisos.data
    return {
      id: membresia.negocio.id,
      nombre: membresia.negocio.nombre,
      zona: membresia.negocio.zona_horaria,
      usuario: yo.data.usuario,
      rol: p.rol,
      permisos: p,
      sucursales: sucursales.data,
      sucursal,
      elegirSucursal,
      soloLectura: p.estado === 'vencida' || p.estado === 'baja_solicitada',
      tiene: (f) => p.funciones.includes(f),
    }
  }, [yo.data, membresia, permisos.data, sucursales.data, elegida, elegirSucursal])

  const error = yo.error ?? permisos.error ?? sucursales.error
  if (error) return <Estado tipo="error" error={error} reintentar={() => [yo, permisos, sucursales].forEach((q) => q.refetch())} />
  if (yo.data && !membresia) return <Estado tipo="vacio" titulo="Todavía no sos parte de ningún negocio." texto="Creá el tuyo o pedile a un dueño que te invite." />
  if (!valor) return <Estado tipo="cargando" />
  return <Contexto.Provider value={valor}>{children}</Contexto.Provider>
}

export function useNegocio() {
  const n = useContext(Contexto)
  if (!n) throw new Error('useNegocio fuera de NegocioProvider')
  return n
}

/** The sections of the frame and who opens each: the role matrix (docs/requisitos/mvp.md, section 2). */
export const SECCIONES: { a: string; texto: string; roles: S['Rol'][] }[] = [
  { a: '/', texto: 'Inicio', roles: ['dueno'] },
  { a: '/vender', texto: 'Vender', roles: ['dueno', 'encargado', 'empleado'] },
  { a: '/ventas-del-dia', texto: 'Ventas del día', roles: ['dueno', 'encargado'] },
  { a: '/productos', texto: 'Productos y stock', roles: ['dueno', 'encargado', 'empleado'] },
  { a: '/compras', texto: 'Compras', roles: ['dueno', 'encargado'] },
  { a: '/gastos', texto: 'Gastos', roles: ['dueno'] },
  { a: '/equipo', texto: 'Equipo', roles: ['dueno'] },
  { a: '/plan', texto: 'Plan y datos', roles: ['dueno'] },
]

/** The role matrix of the requirements (docs/requisitos/mvp.md, section 2), for what the screens show. */
export const puede = {
  verDashboard: (r: S['Rol']) => r === 'dueno',
  precioManual: (r: S['Rol']) => r !== 'empleado',
  elegirSucursal: (r: S['Rol']) => r === 'dueno',
}
