import { createContext, useCallback, useContext, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { ErrorApi, esNegativa } from './api/cliente'
import type { S } from './api/cliente'
import { usePermisos, useSucursales, useYo } from './api/consultas'
import { Estado } from './componentes/Estado'
import { fechaISO } from './formato'
import { CrearNegocio } from './pantallas/CrearNegocio'

// The business the person works in, their role and its plan: what every screen asks before drawing.

export type Negocio = {
  id: string
  nombre: string
  zona: string
  usuario: S['Yo']['usuario']
  rol: S['Rol']
  permisos: S['Permisos']
  /** The other businesses of this person, to go from one to another. */
  todos: S['Membresia'][]
  elegirNegocio: (id: string) => void
  sucursales: S['Sucursal'][]
  /** Where this person sells: their own branch, or the one the owner picked. */
  sucursal: S['Sucursal']
  elegirSucursal: (id: string) => void
  /** The plan lapsed or the owner asked to leave: read and export only (RN-28, RN-30). */
  soloLectura: boolean
  tiene: (f: S['Funcion']) => boolean
  /** The last refresh failed: what is on screen may be old. Asks again. */
  sinConexion: (() => void) | null
}

const Contexto = createContext<Negocio | null>(null)

/** A choice kept on this device. Without storage (private mode) it lasts until reload. */
function useRecordado(clave: string) {
  const [valor, setValor] = useState(() => {
    try {
      return localStorage.getItem(clave)
    } catch {
      return null
    }
  })
  const cambiar = useCallback(
    (v: string) => {
      try {
        localStorage.setItem(clave, v)
      } catch {
        // Lasts until reload.
      }
      setValor(v)
    },
    [clave],
  )
  return [valor, cambiar] as const
}

export function NegocioProvider({ children }: { children: ReactNode }) {
  const yo = useYo()
  const [negocio, elegirNegocio] = useRecordado('grizz-negocio')
  const [elegida, elegirSucursal] = useRecordado('grizz-sucursal')
  const membresia = yo.data?.membresias.find((m) => m.negocio.id === negocio) ?? yo.data?.membresias[0]
  const id = membresia?.negocio.id
  const permisos = usePermisos(id)
  const sucursales = useSucursales(id)

  const error = yo.error ?? permisos.error ?? sucursales.error
  const reintentar = () => void [yo, permisos, sucursales].forEach((q) => q.refetch())

  const valor = useMemo((): Omit<Negocio, 'sinConexion'> | null => {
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
      todos: yo.data.membresias,
      elegirNegocio,
      sucursales: sucursales.data,
      sucursal,
      elegirSucursal,
      soloLectura: p.solo_lectura,
      tiene: (f) => p.funciones.includes(f),
    }
  }, [yo.data, membresia, permisos.data, sucursales.data, elegida, elegirSucursal, elegirNegocio])

  // These are asked again on their own every time the app comes back to the front. If that fails, the screen stays as it
  // was: taking it away would lose what was half typed. Only a refusal, such as no longer working here, closes it.
  if (error && (!valor || esNegativa(error))) return <Estado tipo="error" error={error} reintentar={reintentar} />
  // An expired session has its own warning, over any screen.
  const vencida = error instanceof ErrorApi && error.status === 401
  if (yo.data && !membresia) return <CrearNegocio />
  if (!valor) return <Estado tipo="cargando" />
  return <Contexto.Provider value={{ ...valor, sinConexion: error && !vencida ? reintentar : null }}>{children}</Contexto.Provider>
}

export function useNegocio() {
  const n = useContext(Contexto)
  if (!n) throw new Error('useNegocio fuera de NegocioProvider')
  return n
}

const TODOS: S['Rol'][] = ['dueno', 'encargado', 'empleado']
const GESTION: S['Rol'][] = ['dueno', 'encargado']
const DUENO: S['Rol'][] = ['dueno']

/** The sections of the frame and who opens each: the role matrix (docs/requisitos/mvp.md, section 2). The API checks it again. */
export const SECCIONES: { a: string; texto: string; roles: S['Rol'][] }[] = [
  { a: '/', texto: 'Inicio', roles: DUENO },
  { a: '/vender', texto: 'Vender', roles: TODOS },
  { a: '/ventas', texto: 'Ventas', roles: TODOS },
  { a: '/productos', texto: 'Productos', roles: TODOS },
  { a: '/stock', texto: 'Stock', roles: TODOS },
  { a: '/compras', texto: 'Compras', roles: GESTION },
  { a: '/promociones', texto: 'Promociones', roles: GESTION },
  { a: '/gastos', texto: 'Gastos', roles: DUENO },
  { a: '/equipo', texto: 'Equipo', roles: DUENO },
  { a: '/negocio', texto: 'Negocio y plan', roles: DUENO },
]

/** The same matrix, for what a screen shows inside. */
export const puede = {
  verCostos: (r: S['Rol']) => r === 'dueno',
  /** Prices, stock, purchases, promotions, voids and returns. */
  gestionar: (r: S['Rol']) => r !== 'empleado',
  elegirSucursal: (r: S['Rol']) => r === 'dueno',
}

/** Today in the business's time zone, as 2026-12-21, from when the screen opened. */
export function useHoy() {
  const { zona } = useNegocio()
  const [hoy] = useState(() => fechaISO(Date.now(), zona))
  return hoy
}
