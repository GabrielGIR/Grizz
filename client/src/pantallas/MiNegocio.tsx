import { useMutation, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { api, datos, descargar, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { useCambio } from '../api/consultas'
import { Acciones, Aviso, Campo, Confirmar, Dialogo } from '../componentes/Formulario'
import { fechaISO, fechaLarga, mayuscula, nombreMes, PLANES, sumarMes } from '../formato'
import { useHoy, useNegocio } from '../negocio'

// The business itself: its data, its branches (CU-05), its plan (CU-22), taking the data out (CU-23) and leaving (CU-24).

export function MiNegocio() {
  const n = useNegocio()
  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <h1>Negocio y plan</h1>
      </header>
      <Plan />
      <Sucursales />
      <div className="dos">
        <Datos />
        <Exportar />
      </div>
      {n.permisos.estado !== 'baja_pedida' && <Baja />}
    </div>
  )
}

/** What each plan brings, as in docs/negocio/estrategia-precios.md. US$ a month, paid in pesos at the official rate. */
const OFERTA: { plan: S['Plan']; precio: number; incluidas: number; usuarios: number; trae: string }[] = [
  { plan: 'basico', precio: 6, incluidas: 1, usuarios: 2, trae: 'Ventas, stock, compras, gastos y la ganancia del mes. Hasta 2 personas más.' },
  { plan: 'pro', precio: 15, incluidas: 1, usuarios: 5, trae: 'Lo de Básico, más la ganancia sin inflación y en dólares, alertas de stock, aumentos masivos, importar CSV y Excel. Hasta 5 personas más.' },
  { plan: 'avanzado', precio: 29, incluidas: 2, usuarios: 0, trae: 'Lo de Pro, con 2 sucursales y sin límite de personas.' },
]
const EXTRA = 4

/** The changes that alter what this person may do or see. */
const DE_PLAN = ['permisos', 'sucursales', 'miembros', 'invitaciones']

function Plan() {
  const n = useNegocio()
  const p = n.permisos
  const [elegir, setElegir] = useState(false)
  const dia = (i: string) => fechaLarga(fechaISO(i, n.zona))
  const cancelar = useCambio(n.id, () => datos(api.POST('/v1/plan/baja/cancelar', { params: h(n.id) })), DE_PLAN)
  return (
    <section className="bloque" aria-labelledby="t-plan">
      <h2 id="t-plan">
        {p.estado === 'baja_pedida' ? 'Pediste la baja' : p.estado === 'vencida' ? 'Tu plan venció' : p.estado === 'en_prueba' ? 'Estás en la prueba gratis' : `Plan ${PLANES[p.plan!]}`}
      </h2>
      <div className="formulario">
        <p>
          {p.estado === 'activa' && p.plan_vence_en && `Vence el ${dia(p.plan_vence_en)}. `}
          {p.estado === 'en_prueba' && 'Tenés todo lo de Pro hasta que termine. '}
          {p.se_borra_en && `Tus datos se borran el ${dia(p.se_borra_en)}. Podés descargarlos hasta ese día. `}
          Usás {p.uso.sucursales} de {p.limites.sucursales} {p.limites.sucursales === 1 ? 'sucursal' : 'sucursales'}
          {p.limites.usuarios > 0 ? ` y ${p.uso.usuarios} de ${p.limites.usuarios} lugares en el equipo` : ''}.
        </p>
        {p.plan_elegido && (
          <p className="recuadro">
            Elegiste {PLANES[p.plan_elegido.plan]} con {p.plan_elegido.sucursales} {p.plan_elegido.sucursales === 1 ? 'sucursal' : 'sucursales'}. Lo activamos cuando recibamos el pago.
            {import.meta.env.VITE_CONTACTO && ` Para pagar, escribinos a ${import.meta.env.VITE_CONTACTO}.`}
          </p>
        )}
        <Aviso error={cancelar.error} />
        <div className="acciones">
          {p.estado === 'baja_pedida' ? (
            <button type="button" className="btn" disabled={cancelar.isPending} onClick={() => cancelar.mutate(undefined)}>
              Cancelar la baja
            </button>
          ) : (
            <button type="button" className="btn" onClick={() => setElegir(true)}>
              {p.plan || p.plan_elegido ? 'Cambiar de plan' : 'Elegir un plan'}
            </button>
          )}
        </div>
      </div>
      {elegir && <ElegirPlan cerrar={() => setElegir(false)} />}
    </section>
  )
}

function ElegirPlan({ cerrar }: { cerrar: () => void }) {
  const n = useNegocio()
  const actual = n.permisos.plan_elegido
  const [plan, setPlan] = useState<S['Plan']>(actual?.plan ?? n.permisos.plan ?? 'pro')
  const [extras, setExtras] = useState(0)
  const [archivar, setArchivar] = useState<string[]>([])
  const [bajas, setBajas] = useState<string[]>([])
  const equipo = useQuery({ queryKey: ['miembros', n.id], queryFn: () => datos(api.GET('/v1/miembros', { params: h(n.id) })) })
  const envio = useCambio(n.id, (body: S['PlanEleccion']) => datos(api.POST('/v1/plan/eleccion', { params: h(n.id), body })), DE_PLAN)

  const o = OFERTA.find((x) => x.plan === plan)!
  const sucursales = o.incluidas + (plan === 'basico' ? 0 : extras)
  const quedan = n.sucursales.filter((s) => !archivar.includes(s.id))
  const gente = equipo.data?.filter((m) => m.rol !== 'dueno') ?? []
  const siguen = gente.filter((m) => !bajas.includes(m.id))
  const sobranSucursales = quedan.length - sucursales
  const sobraGente = o.usuarios > 0 ? siguen.length - o.usuarios : 0
  // Whoever works in a branch that closes goes with it.
  const sinLugar = siguen.filter((m) => archivar.includes(m.sucursal_id ?? ''))
  const alternar = (lista: string[], id: string) => (lista.includes(id) ? lista.filter((x) => x !== id) : [...lista, id])

  return (
    <Dialogo titulo="Elegir un plan" cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          envio.mutate({ plan, sucursales, archivar_sucursales: archivar, dar_de_baja: bajas }, { onSuccess: cerrar })
        }}
      >
        <fieldset className="opciones">
          <legend className="sr-only">Plan</legend>
          {OFERTA.map((x) => (
            <label key={x.plan}>
              <input type="radio" name="plan" checked={plan === x.plan} onChange={() => setPlan(x.plan)} />
              <span>
                {PLANES[x.plan]}, US${x.precio} por mes
                <span className="nota">{x.trae}</span>
              </span>
            </label>
          ))}
        </fieldset>
        {plan !== 'basico' && (
          <Campo etiqueta="Sucursales extra" ayuda={`Trae ${o.incluidas === 1 ? 'una' : o.incluidas}. Cada una más, US$${EXTRA} por mes.`}>
            <input className="campo" type="number" min={0} max={50 - o.incluidas} value={extras} onChange={(e) => setExtras(Math.max(0, Math.trunc(Number(e.target.value)) || 0))} />
          </Campo>
        )}

        {(sobranSucursales > 0 || archivar.length > 0) && (
          <fieldset className="opciones">
            <legend className="campo-etiqueta">Qué sucursales cerrás</legend>
            {n.sucursales.map((s) => (
              <label key={s.id}>
                <input type="checkbox" checked={archivar.includes(s.id)} onChange={() => setArchivar(alternar(archivar, s.id))} />
                {s.nombre}
              </label>
            ))}
            <p className="nota">{sobranSucursales > 0 ? `Marcá ${sobranSucursales} más. ` : ''}Quedan archivadas con su stock, por si las volvés a abrir.</p>
          </fieldset>
        )}
        {(sobraGente > 0 || sinLugar.length > 0 || bajas.length > 0) && (
          <fieldset className="opciones">
            <legend className="campo-etiqueta">A quién das de baja</legend>
            {gente.map((m) => (
              <label key={m.id}>
                <input type="checkbox" checked={bajas.includes(m.id)} onChange={() => setBajas(alternar(bajas, m.id))} />
                {m.usuario.nombre}
              </label>
            ))}
            {sobraGente > 0 && <p className="nota">Marcá {sobraGente} más para entrar en el plan.</p>}
            {sinLugar.length > 0 && <p className="nota">Se queda sin sucursal: {sinLugar.map((m) => m.usuario.nombre).join(', ')}.</p>}
          </fieldset>
        )}

        <p className="recuadro">
          US${o.precio + (sucursales - o.incluidas) * EXTRA} por mes, en pesos al dólar oficial. Se paga por transferencia o Mercado Pago, y lo activamos cuando recibimos el pago.
          {archivar.length + bajas.length > 0 && ' Lo que marcaste se cierra ahora.'}
        </p>
        <Acciones envio={envio} texto={`Elegir ${PLANES[plan]}`} cancelar={cerrar} listo={!!equipo.data && sobranSucursales <= 0 && sobraGente <= 0 && sinLugar.length === 0 && quedan.length > 0} />
      </form>
    </Dialogo>
  )
}

function Sucursales() {
  const n = useNegocio()
  const [nueva, setNueva] = useState(false)
  const [renombrar, setRenombrar] = useState<S['Sucursal'] | null>(null)
  const q = useQuery({
    queryKey: ['sucursales', n.id, 'todas'],
    queryFn: () => datos(api.GET('/v1/sucursales', { params: { ...h(n.id), query: { archivadas: true } } })),
  })
  const mover = useCambio(
    n.id,
    ({ id, archivar }: { id: string; archivar: boolean }) =>
      datos(archivar ? api.POST('/v1/sucursales/{id}/archivar', { params: { ...h(n.id), path: { id } } }) : api.POST('/v1/sucursales/{id}/desarchivar', { params: { ...h(n.id), path: { id } } })),
    DE_PLAN,
  )
  return (
    <section className="bloque" aria-labelledby="t-sucursales">
      <h2 id="t-sucursales">Sucursales</h2>
      <Aviso error={mover.error} />
      <ul className="etiquetas">
        {(q.data ?? n.sucursales).map((s) => (
          <li key={s.id}>
            <span className={s.archivada ? 'tenue' : undefined}>
              {s.nombre}
              <span className="nota sub">Comprobantes {String(s.numero).padStart(4, '0')}-…</span>
            </span>
            {!n.soloLectura && (
              <span className="etiquetas-acciones">
                {!s.archivada && (
                  <button type="button" className="link" onClick={() => setRenombrar(s)}>
                    Renombrar
                  </button>
                )}
                <button type="button" className="link" disabled={mover.isPending} onClick={() => mover.mutate({ id: s.id, archivar: !s.archivada })}>
                  {s.archivada ? 'Volver a abrir' : 'Archivar'}
                </button>
              </span>
            )}
          </li>
        ))}
      </ul>
      {!n.soloLectura && (
        <button type="button" className="btn btn-sec btn-abajo" onClick={() => setNueva(true)}>
          Abrir otra sucursal
        </button>
      )}
      {nueva && <SucursalNueva cerrar={() => setNueva(false)} />}
      {renombrar && <Renombrar sucursal={renombrar} cerrar={() => setRenombrar(null)} />}
    </section>
  )
}

function SucursalNueva({ cerrar }: { cerrar: () => void }) {
  const n = useNegocio()
  const envio = useCambio(n.id, (body: S['SucursalNueva']) => datos(api.POST('/v1/sucursales', { params: h(n.id), body })), DE_PLAN)
  return (
    <Dialogo titulo="Abrir otra sucursal" cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          const f = new FormData(e.currentTarget)
          envio.mutate({ nombre: String(f.get('nombre')).trim(), copiar_precios_de: String(f.get('precios')) || null }, { onSuccess: cerrar })
        }}
      >
        <Campo etiqueta="Nombre">
          <input className="campo" name="nombre" required maxLength={80} autoFocus />
        </Campo>
        <Campo etiqueta="Precios" ayuda="Después cada sucursal cambia los suyos.">
          <select name="precios">
            {n.sucursales.map((s) => (
              <option key={s.id} value={s.id}>
                Los mismos que {s.nombre}
              </option>
            ))}
            <option value="">Empezar sin precios</option>
          </select>
        </Campo>
        <Acciones envio={envio} texto="Abrir la sucursal" cancelar={cerrar} />
      </form>
    </Dialogo>
  )
}

function Renombrar({ sucursal: s, cerrar }: { sucursal: S['Sucursal']; cerrar: () => void }) {
  const n = useNegocio()
  const [nombre, setNombre] = useState(s.nombre)
  const envio = useCambio(n.id, () => datos(api.PATCH('/v1/sucursales/{id}', { params: { ...h(n.id), path: { id: s.id } }, body: { nombre: nombre.trim() } })), ['sucursales'])
  return (
    <Dialogo titulo={`Renombrar ${s.nombre}`} cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          envio.mutate(undefined, { onSuccess: cerrar })
        }}
      >
        <Campo etiqueta="Nombre">
          <input className="campo" required maxLength={80} autoFocus value={nombre} onChange={(e) => setNombre(e.target.value)} />
        </Campo>
        <Acciones envio={envio} texto="Guardar" cancelar={cerrar} listo={!!nombre.trim()} />
      </form>
    </Dialogo>
  )
}

function Datos() {
  const n = useNegocio()
  const q = useQuery({ queryKey: ['negocio', n.id], queryFn: () => datos(api.GET('/v1/negocio', { params: h(n.id) })) })
  return (
    <section className="bloque" aria-labelledby="t-datos">
      <h2 id="t-datos">Datos del negocio</h2>
      {q.data ? <EditarDatos key={q.data.nombre + q.data.condicion_iva} negocio={q.data} /> : <Aviso error={q.error} />}
    </section>
  )
}

function EditarDatos({ negocio }: { negocio: S['Negocio'] }) {
  const n = useNegocio()
  const [nombre, setNombre] = useState(negocio.nombre)
  const [iva, setIva] = useState(negocio.condicion_iva)
  const cambio = nombre.trim() !== negocio.nombre || iva !== negocio.condicion_iva
  const envio = useCambio(n.id, (body: S['NegocioCambios']) => datos(api.PATCH('/v1/negocio', { params: h(n.id), body })), ['negocio'])
  const yo = useQuery({ queryKey: ['yo'], queryFn: () => datos(api.GET('/v1/me')) })
  return (
    <form
      className="formulario"
      onSubmit={(e) => {
        e.preventDefault()
        envio.mutate({ nombre: nombre.trim(), condicion_iva: iva }, { onSuccess: () => yo.refetch() })
      }}
    >
      <Campo etiqueta="Nombre">
        <input className="campo" required maxLength={80} disabled={n.soloLectura} value={nombre} onChange={(e) => setNombre(e.target.value)} />
      </Campo>
      <Campo etiqueta="Condición frente al IVA" ayuda="El cambio vale desde ahora: los meses anteriores quedan como estaban.">
        <select disabled={n.soloLectura} value={iva} onChange={(e) => setIva(e.target.value as S['CondicionIva'])}>
          <option value="monotributo">Monotributo</option>
          <option value="responsable_inscripto">Responsable inscripto</option>
        </select>
      </Campo>
      {cambio && <Acciones envio={envio} texto="Guardar" listo={!!nombre.trim()} />}
    </form>
  )
}

function Exportar() {
  const n = useNegocio()
  const hoy = useHoy()
  const mesActual = hoy.slice(0, 7)
  const [mes, setMes] = useState(sumarMes(mesActual, -1))
  const conExcel = n.tiene('exportar_excel')
  const todo = useMutation({ mutationFn: () => descargar(api.GET('/v1/exportacion', { params: h(n.id), parseAs: 'blob' }) as never, `grizz-${hoy}.zip`) })
  const excel = useMutation({
    mutationFn: () => descargar(api.GET('/v1/reportes/excel', { params: { ...h(n.id), query: { mes } }, parseAs: 'blob' }) as never, `grizz-${mes}.xlsx`),
  })
  return (
    <section className="bloque" aria-labelledby="t-exportar">
      <h2 id="t-exportar">Llevate tus datos</h2>
      <div className="formulario">
        <p className="nota">Todo lo que cargaste, en planillas CSV. Funciona siempre, aunque el plan venza.</p>
        <Aviso error={todo.error} />
        <button type="button" className="btn btn-sec" disabled={todo.isPending} onClick={() => todo.mutate()}>
          {todo.isPending ? 'Preparando…' : 'Descargar todo'}
        </button>
        <Campo etiqueta="El mes en Excel" ayuda={conExcel ? undefined : 'Es de Pro.'}>
          <select value={mes} disabled={!conExcel} onChange={(e) => setMes(e.target.value)}>
            {Array.from({ length: 12 }, (_, i) => sumarMes(mesActual, -i)).map((m) => (
              <option key={m} value={m}>
                {mayuscula(nombreMes(m, { anio: true }))}
              </option>
            ))}
          </select>
        </Campo>
        <Aviso error={excel.error} />
        <button type="button" className="btn btn-sec" disabled={!conExcel || excel.isPending} onClick={() => excel.mutate()}>
          {excel.isPending ? 'Preparando…' : 'Descargar el Excel'}
        </button>
      </div>
    </section>
  )
}

function Baja() {
  const n = useNegocio()
  const [abierto, setAbierto] = useState(false)
  const envio = useCambio(n.id, () => datos(api.POST('/v1/plan/baja', { params: h(n.id) })), DE_PLAN)
  return (
    <section>
      <button type="button" className="link" onClick={() => setAbierto(true)}>
        Cerrar la cuenta
      </button>
      {abierto && (
        <Confirmar
          titulo={`Cerrar la cuenta de ${n.nombre}`}
          texto={<p>La cuenta pasa a solo lectura ahora, y en 30 días se borra todo: ventas, stock y equipo. Hasta ese día te podés arrepentir, y descargar tus datos.</p>}
          boton="Cerrar la cuenta"
          envio={envio}
          enviar={() => envio.mutate(undefined, { onSuccess: () => setAbierto(false) })}
          cerrar={() => setAbierto(false)}
        />
      )}
    </section>
  )
}
