import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { useCambio } from '../api/consultas'
import { Estado } from '../componentes/Estado'
import { Acciones, Aviso, Campo, Confirmar, Dialogo } from '../componentes/Formulario'
import { fechaISO, fechaLarga, ROLES } from '../formato'
import { useNegocio } from '../negocio'
import { enlaceDeInvitacion } from './Invitacion'

// Who works in the business and the links to join it (CU-02 to CU-04).

const PUEDE: Record<S['RolInvitado'], string> = {
  encargado: 'Vende, cambia precios, carga compras y ajusta el stock de su sucursal. No ve costos ni ganancia.',
  empleado: 'Vende y consulta precios y stock de su sucursal.',
}

export function Equipo() {
  const n = useNegocio()
  const [abierto, setAbierto] = useState<'invitar' | S['Miembro'] | null>(null)
  const cerrar = () => setAbierto(null)
  const miembros = useQuery({ queryKey: ['miembros', n.id], queryFn: () => datos(api.GET('/v1/miembros', { params: h(n.id) })) })
  const invitaciones = useQuery({ queryKey: ['invitaciones', n.id], queryFn: () => datos(api.GET('/v1/invitaciones', { params: h(n.id) })) })
  const baja = useCambio(n.id, (id: string) => datos(api.POST('/v1/miembros/{id}/baja', { params: { ...h(n.id), path: { id } } })), ['miembros', 'permisos'])
  const revocar = useCambio(n.id, (id: string) => datos(api.POST('/v1/invitaciones/{id}/revocar', { params: { ...h(n.id), path: { id } } })), ['invitaciones'])
  const sucursal = (id: string | null) => (id ? (n.sucursales.find((s) => s.id === id)?.nombre ?? 'Archivada') : 'Todas')
  const { uso, limites } = n.permisos
  const completo = limites.usuarios > 0 && uso.usuarios >= limites.usuarios

  if (miembros.isPending) return <Estado tipo="cargando" />
  if (miembros.isError) return <Estado tipo="error" error={miembros.error} reintentar={() => miembros.refetch()} />

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <h1>Equipo</h1>
          <p className="nota">
            {limites.usuarios > 0 && `Usás ${uso.usuarios} de los ${limites.usuarios} lugares de tu plan, sin contarte a vos. `}
            {limites.usuarios === 0 && n.permisos.plan_efectivo && 'Tu plan no tiene límite de personas.'}
            {completo && <Link to="/negocio">Ver los planes</Link>}
          </p>
        </div>
        {!n.soloLectura && (
          <button type="button" className="btn" onClick={() => setAbierto('invitar')}>
            Invitar a alguien
          </button>
        )}
      </header>

      <section className="bloque">
        <div className="desplazable">
          <table className="tabla">
            <thead>
              <tr>
                <th scope="col">Persona</th>
                <th scope="col" className="ancha">Rol</th>
                <th scope="col" className="ancha">Sucursal</th>
                <th scope="col" className="ancha">Desde</th>
                <th scope="col">
                  <span className="sr-only">Acciones</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {miembros.data.map((m) => (
                <tr key={m.id}>
                  <th scope="row">
                    {m.usuario.nombre}
                    <span className="nota sub">{m.usuario.email}</span>
                    <span className="nota sub angosta">
                      {ROLES[m.rol]}
                      {m.sucursal_id && ` en ${sucursal(m.sucursal_id)}`}
                    </span>
                  </th>
                  <td className="ancha">{ROLES[m.rol]}</td>
                  <td className="ancha">{sucursal(m.sucursal_id)}</td>
                  <td className="ancha">{fechaLarga(fechaISO(m.desde, n.zona))}</td>
                  <td className="num">
                    {m.rol !== 'dueno' && !n.soloLectura && (
                      <button type="button" className="link" onClick={() => setAbierto(m)}>
                        Dar de baja
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {!!invitaciones.data?.length && (
        <section className="bloque" aria-labelledby="t-invitaciones">
          <h2 id="t-invitaciones">Invitaciones sin usar</h2>
          <Aviso error={revocar.error} />
          <ul className="etiquetas">
            {invitaciones.data.map((i) => (
              <li key={i.id}>
                <span>
                  {ROLES[i.rol]} en {sucursal(i.sucursal_id)}
                  <span className="nota sub">Vence el {fechaLarga(fechaISO(i.vence_en, n.zona))}</span>
                </span>
                <button type="button" className="link" disabled={revocar.isPending} onClick={() => revocar.mutate(i.id)}>
                  Anular el link
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}

      {abierto === 'invitar' && <Invitar cerrar={cerrar} />}
      {abierto && abierto !== 'invitar' && (
        <Confirmar
          titulo={`Dar de baja a ${abierto.usuario.nombre}`}
          texto={<p>Deja de entrar al negocio en el momento. Las ventas que hizo quedan a su nombre. Para que vuelva, mandale otra invitación.</p>}
          boton="Dar de baja"
          envio={baja}
          enviar={() => baja.mutate(abierto.id, { onSuccess: cerrar })}
          cerrar={cerrar}
        />
      )}
    </div>
  )
}

function Invitar({ cerrar }: { cerrar: () => void }) {
  const n = useNegocio()
  const [rol, setRol] = useState<S['RolInvitado']>('empleado')
  const [sucursal, setSucursal] = useState(n.sucursal.id)
  const [copiado, setCopiado] = useState(false)
  const envio = useCambio(n.id, (body: S['InvitacionNueva']) => datos(api.POST('/v1/invitaciones', { params: h(n.id), body })), ['invitaciones'])

  if (envio.data) {
    const enlace = enlaceDeInvitacion(envio.data.codigo)
    return (
      <Dialogo titulo="Mandale este link" cerrar={cerrar}>
        <div className="formulario">
          <Campo etiqueta="Link de invitación" ayuda="Sirve una sola vez y vence en 7 días. Copialo ahora: después no lo podemos mostrar otra vez.">
            <input className="campo" readOnly value={enlace} autoFocus onFocus={(e) => e.target.select()} />
          </Campo>
          <div className="acciones">
            <button type="button" className="btn" onClick={() => void navigator.clipboard.writeText(enlace).then(() => setCopiado(true), () => undefined)}>
              {copiado ? 'Copiado' : 'Copiar el link'}
            </button>
            <a className="btn btn-sec" target="_blank" rel="noreferrer" href={`https://wa.me/?text=${encodeURIComponent(`Sumate a ${n.nombre} en Grizz: ${enlace}`)}`}>
              Mandar por WhatsApp
            </a>
          </div>
        </div>
      </Dialogo>
    )
  }
  return (
    <Dialogo titulo="Invitar a alguien" cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          envio.mutate({ rol, sucursal_id: sucursal })
        }}
      >
        <fieldset className="opciones">
          <legend className="campo-etiqueta">Rol</legend>
          {(Object.keys(PUEDE) as S['RolInvitado'][]).map((r) => (
            <label key={r}>
              <input type="radio" name="rol" checked={rol === r} onChange={() => setRol(r)} />
              <span>
                {ROLES[r]}
                <span className="nota">{PUEDE[r]}</span>
              </span>
            </label>
          ))}
        </fieldset>
        <Campo etiqueta="Sucursal" ayuda="Trabaja solo en esa.">
          <select value={sucursal} onChange={(e) => setSucursal(e.target.value)}>
            {n.sucursales.map((s) => (
              <option key={s.id} value={s.id}>
                {s.nombre}
              </option>
            ))}
          </select>
        </Campo>
        <Acciones envio={envio} texto="Crear el link" enviando="Creando…" cancelar={cerrar} />
      </form>
    </Dialogo>
  )
}
