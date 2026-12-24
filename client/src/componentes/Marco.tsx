import { useLayoutEffect, useState } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router'
import { fechaISO, fechaLarga, ROLES } from '../formato'
import { NegocioProvider, puede, SECCIONES, useNegocio } from '../negocio'
import type { Negocio } from '../negocio'
import { useSesion } from '../sesion'
import { useTema } from '../tema'

// The frame of every screen once signed in: the business, what this role can open, the plan's state.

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
  // The tab says where one is: with several open, "Grizz" on all of them says nothing.
  const seccion = SECCIONES.find((s) => s.a !== '/' && (pathname + '/').startsWith(s.a + '/'))?.texto ?? (pathname === '/' ? 'Inicio' : null)
  useLayoutEffect(() => {
    document.title = seccion ? `${seccion} · Grizz` : 'Grizz'
    return () => void (document.title = 'Grizz')
  }, [seccion])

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
            {n.todos.length > 1 ? (
              <label className="negocio-sucursal">
                <span className="sr-only">Negocio</span>
                <select value={n.id} onChange={(e) => n.elegirNegocio(e.target.value)}>
                  {n.todos.map((m) => (
                    <option key={m.negocio.id} value={m.negocio.id}>
                      {m.negocio.nombre}
                    </option>
                  ))}
                </select>
              </label>
            ) : (
              <p className="negocio-nombre">{n.nombre}</p>
            )}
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
                  <NavLink to={s.a} end={s.a === '/'} onClick={() => setAbiertoEn(null)}>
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
        {n.sinConexion && (
          <p className="aviso" role="status">
            No hay conexión con Grizz: lo que ves puede estar desactualizado.
            <button type="button" className="link" onClick={n.sinConexion}>
              Probar de nuevo
            </button>
          </p>
        )}
        <main id="contenido" tabIndex={-1}>
          {/* Another business is another app: nothing half typed carries over. */}
          <Outlet key={n.id} />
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
        <span>{ROLES[n.rol]}</span>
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
    </div>
  )
}

/** The plan's state, only when it asks something of the person (RN-27, RN-28). */
function AvisoPlan({ n }: { n: Negocio }) {
  const p = n.permisos
  const [ahora] = useState(Date.now)
  const plan = n.rol === 'dueno' && <Link to="/negocio">Elegir un plan</Link>
  const dia = (instante: string) => fechaLarga(fechaISO(instante, n.zona))
  if (p.estado === 'en_prueba') {
    // The trial ends at midnight: its last day is the one before. Days are counted on the calendar, not in hours.
    const hasta = fechaISO(new Date(p.prueba_hasta).getTime() - 1000, n.zona)
    const dias = Math.round((Date.parse(hasta) - Date.parse(fechaISO(ahora, n.zona))) / 86_400_000)
    return (
      <p className="aviso">
        Estás probando Grizz con todo lo de Pro. {dias <= 0 ? 'Hoy es el último día' : dias === 1 ? 'Mañana es el último día' : `Te quedan ${dias} días, hasta el ${fechaLarga(hasta)}`}.
        {p.plan_elegido ? ' Ya elegiste un plan: lo activamos cuando recibamos el pago.' : plan}
      </p>
    )
  }
  if (n.soloLectura)
    return (
      <p className="aviso aviso-fuerte" role="status">
        {p.estado === 'baja_pedida' ? 'Pediste la baja: la cuenta está en solo lectura' : 'Tu plan venció: podés ver tus números y exportar tus datos, pero no cargar nada nuevo'}
        {p.se_borra_en && `. Se borra el ${dia(p.se_borra_en)}`}.{p.estado === 'baja_pedida' ? n.rol === 'dueno' && <Link to="/negocio">Cancelar la baja</Link> : plan}
      </p>
    )
  return null
}
