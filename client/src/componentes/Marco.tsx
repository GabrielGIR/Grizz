import { useState } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router'
import { SIMULADA } from '../api/cliente'
import { fechaLarga } from '../formato'
import { NegocioProvider, puede, useNegocio } from '../negocio'
import type { Negocio } from '../negocio'
import { useSesion } from '../sesion'
import { useTema } from '../tema'
import type { S } from '../api/cliente'

// The frame of every screen once signed in: the business, what this role can open, the plan's state.

type Item = { a: string; texto: string; roles: S['Rol'][] }

// The role matrix (docs/requisitos/mvp.md, section 2) decides what each person sees.
const SECCIONES: Item[] = [
  { a: '/', texto: 'Inicio', roles: ['dueno'] },
  { a: '/vender', texto: 'Vender', roles: ['dueno', 'encargado', 'empleado'] },
  { a: '/ventas-del-dia', texto: 'Ventas del día', roles: ['dueno', 'encargado'] },
  { a: '/productos', texto: 'Productos y stock', roles: ['dueno', 'encargado', 'empleado'] },
  { a: '/compras', texto: 'Compras', roles: ['dueno', 'encargado'] },
  { a: '/gastos', texto: 'Gastos', roles: ['dueno'] },
  { a: '/equipo', texto: 'Equipo', roles: ['dueno'] },
  { a: '/plan', texto: 'Plan y datos', roles: ['dueno'] },
]

const ROL: Record<S['Rol'], string> = { dueno: 'Dueño', encargado: 'Encargado', empleado: 'Empleado' }

export function Marco() {
  return (
    <NegocioProvider>
      <MarcoNegocio />
    </NegocioProvider>
  )
}

function MarcoNegocio() {
  const n = useNegocio()
  const { pathname } = useLocation()
  // The phone menu stays open only on the screen it was opened on: going elsewhere closes it.
  const [abiertoEn, setAbiertoEn] = useState<string | null>(null)
  const abierto = abiertoEn === pathname

  return (
    <div className="marco">
      <a className="saltar" href="#contenido">
        Saltar al contenido
      </a>
      <header className="lateral">
        <div className="lateral-cabeza">
          <NavLink to="/" className="marca">
            Grizz
          </NavLink>
          <button type="button" className="menu-boton" aria-expanded={abierto} aria-controls="navegacion" onClick={() => setAbiertoEn(abierto ? null : pathname)}>
            {abierto ? 'Cerrar' : 'Menú'}
          </button>
        </div>
        <div id="navegacion" className="lateral-cuerpo" data-abierto={abierto}>
          <div className="negocio">
            <p className="negocio-nombre">{n.nombre}</p>
            {puede.elegirSucursal(n.rol) && n.sucursales.length > 1 ? (
              <label className="negocio-sucursal">
                <span className="sr-only">Sucursal</span>
                <select value={n.sucursal.id} onChange={(e) => n.elegirSucursal(e.target.value)}>
                  {n.sucursales.map((s) => (
                    <option key={s.id} value={s.id}>
                      Sucursal {s.nombre}
                    </option>
                  ))}
                </select>
              </label>
            ) : (
              <p className="negocio-sucursal">Sucursal {n.sucursal.nombre}</p>
            )}
          </div>
          <nav aria-label="Secciones">
            <ul className="secciones">
              {SECCIONES.filter((s) => s.roles.includes(n.rol)).map((s) => (
                <li key={s.a}>
                  <NavLink to={s.a} end={s.a === '/'}>
                    {s.texto}
                  </NavLink>
                </li>
              ))}
            </ul>
          </nav>
          <Usuario n={n} />
        </div>
      </header>
      <div className="area">
        <AvisoPlan n={n} />
        <main id="contenido" tabIndex={-1}>
          <Outlet />
        </main>
      </div>
    </div>
  )
}

function Usuario({ n }: { n: Negocio }) {
  const { salir } = useSesion()
  const [tema, elegir] = useTema()
  return (
    <div className="usuario">
      <p>
        {n.usuario.nombre}
        <span>{ROL[n.rol]}</span>
      </p>
      <div className="usuario-acciones">
        <div role="group" aria-label="Tema" className="seg seg-chico">
          <button type="button" aria-pressed={tema === 'claro'} onClick={() => elegir('claro')}>
            Claro
          </button>
          <button type="button" aria-pressed={tema === 'oscuro'} onClick={() => elegir('oscuro')}>
            Oscuro
          </button>
        </div>
        <button type="button" className="link" onClick={salir}>
          Salir
        </button>
      </div>
      {SIMULADA && <Simulacion />}
    </div>
  )
}

/** While there is no API: switch role and plan without signing out, to see the app as each person does. */
function Simulacion() {
  const { actual, entrar } = useSesion()
  if (!actual) return null
  return (
    <fieldset className="simulacion">
      <legend>Simulación</legend>
      <label>
        Rol
        <select value={actual.rol} onChange={(e) => entrar({ ...actual, rol: e.target.value as typeof actual.rol })}>
          <option value="dueno">Dueño</option>
          <option value="encargado">Encargado</option>
          <option value="empleado">Empleado</option>
        </select>
      </label>
      <label>
        Plan
        <select value={actual.plan} onChange={(e) => entrar({ ...actual, plan: e.target.value as typeof actual.plan })}>
          <option value="prueba">En prueba</option>
          <option value="basico">Básico</option>
          <option value="pro">Pro</option>
          <option value="vencida">Vencida</option>
        </select>
      </label>
    </fieldset>
  )
}

/** The plan's state, only when it asks something of the person (RN-27, RN-28). */
function AvisoPlan({ n }: { n: Negocio }) {
  const p = n.permisos
  const [ahora] = useState(Date.now)
  if (p.estado === 'en_prueba') {
    const dias = Math.max(0, Math.ceil((new Date(p.prueba_hasta).getTime() - ahora) / 86_400_000))
    return (
      <p className="aviso">
        Estás probando Grizz con todo lo de Pro. Te quedan {dias} días, hasta el {fechaLarga(p.prueba_hasta.slice(0, 10))}.
        {n.rol === 'dueno' && ' Elegí un plan cuando quieras.'}
      </p>
    )
  }
  if (n.soloLectura)
    return (
      <p className="aviso aviso-fuerte" role="status">
        {p.estado === 'vencida'
          ? 'Tu plan venció: podés ver tus números y exportar tus datos, pero no cargar ventas nuevas.'
          : 'Pediste la baja: la cuenta está en solo lectura y se borra a los 30 días.'}
        {n.rol === 'dueno' && ' Elegí un plan para seguir.'}
      </p>
    )
  return null
}
