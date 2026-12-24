import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { useCambio, useVenta } from '../api/consultas'
import { Estado } from '../componentes/Estado'
import { Acciones, Campo, Dialogo, PedirMotivo } from '../componentes/Formulario'
import { cantidad, esCero, fechaHora, leerCantidad, MEDIOS, pesos, uuidv7 } from '../formato'
import type { Medio } from '../formato'
import { puede, useNegocio } from '../negocio'

// One sale: what was sold, how it was paid, and undoing it, whole (CU-14) or in part (CU-15).

export function VentaDetalle() {
  const { id = '' } = useParams()
  const n = useNegocio()
  const q = useVenta(n.id, id)
  const [abierto, setAbierto] = useState<'anular' | 'devolver' | null>(null)
  const cerrar = () => setAbierto(null)
  const anular = useCambio(
    n.id,
    (motivo: string) => datos(api.POST('/v1/ventas/{id}/anular', { params: { ...h(n.id), path: { id } }, body: { motivo } })),
    'movido',
  )

  if (q.isPending) return <Estado tipo="cargando" texto="Buscando la venta…" />
  if (q.isError) return <Estado tipo="error" error={q.error} reintentar={() => q.refetch()} />
  const v = q.data
  const conCosto = v.lineas.some((l) => l.costo_unitario !== undefined)
  const quedaAlgo = v.lineas.some((l) => pendiente(l) > 0)
  const gestiona = puede.gestionar(n.rol) && !n.soloLectura && !v.anulado_en

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <p className="nota">
            <Link to="/ventas">← Ventas</Link>
          </p>
          <h1>Venta {v.numero}</h1>
          <p className="nota">
            {fechaHora(v.creado_en, n.zona)}, sucursal {v.sucursal.nombre}. Atendió {v.vendedor}.
          </p>
        </div>
        <div className="acciones">
          <Link className="btn btn-sec" to="comprobante">
            Comprobante
          </Link>
          {gestiona && quedaAlgo && (
            <button type="button" className="btn btn-sec" onClick={() => setAbierto('devolver')}>
              Registrar una devolución
            </button>
          )}
          {gestiona && v.se_puede_anular && (
            <button type="button" className="btn btn-sec" onClick={() => setAbierto('anular')}>
              Anular
            </button>
          )}
        </div>
      </header>

      {v.anulado_en && (
        <p className="recuadro">
          Anulada el {fechaHora(v.anulado_en, n.zona)}: {v.motivo_anulacion}. La mercadería volvió al stock.
        </p>
      )}

      <section className="bloque">
        <div className="desplazable">
          <table className="tabla">
            <thead>
              <tr>
                <th scope="col">Producto</th>
                <th scope="col" className="num">
                  Cantidad
                </th>
                <th scope="col" className="num ancha">
                  Precio
                </th>
                {conCosto && (
                  <th scope="col" className="num ancha">
                    Costo
                  </th>
                )}
                <th scope="col" className="num">
                  Importe
                </th>
              </tr>
            </thead>
            <tbody>
              {v.lineas.map((l) => (
                <tr key={l.id}>
                  <th scope="row">
                    {l.descripcion}
                    {l.promocion && <span className="nota"> · {l.promocion}</span>}
                    {!esCero(l.devuelto) && <span className="etiqueta etiqueta-neutra">Devolvió {cantidad(l.devuelto)}</span>}
                    <span className="nota sub angosta">
                      A {pesos(l.precio_cobrado)}
                      {conCosto && l.costo_unitario && `, costó ${pesos(l.costo_unitario)}`}
                    </span>
                  </th>
                  <td className="num">{cantidad(l.cantidad)}</td>
                  <td className="num ancha">{pesos(l.precio_cobrado)}</td>
                  {conCosto && <td className="num ancha">{l.costo_unitario ? pesos(l.costo_unitario) : '—'}</td>}
                  <td className="num">{pesos(l.importe)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <dl className="totales">
          {!esCero(v.descuento_medio_pago) && (
            <>
              <div>
                <dt>Subtotal</dt>
                <dd>{pesos(v.subtotal)}</dd>
              </div>
              <div>
                <dt>{v.promocion_medio ?? 'Promoción por medio de pago'}</dt>
                <dd>−{pesos(v.descuento_medio_pago)}</dd>
              </div>
            </>
          )}
          {v.pagos.map((p) => (
            <div key={p.medio}>
              <dt>{MEDIOS[p.medio]}</dt>
              <dd>{pesos(p.monto)}</dd>
            </div>
          ))}
          <div className="total">
            <dt>Total</dt>
            <dd>{pesos(v.total)}</dd>
          </div>
        </dl>
      </section>

      {v.devoluciones.length > 0 && (
        <section className="bloque" aria-labelledby="t-devoluciones">
          <h2 id="t-devoluciones">Devoluciones</h2>
          <div className="desplazable">
            <table className="tabla">
              <tbody>
                {v.devoluciones.map((d) => (
                  <tr key={d.id}>
                    <th scope="row">{d.numero}</th>
                    <td>{fechaHora(d.creado_en, n.zona)}</td>
                    <td>{d.usuario}</td>
                    <td>{MEDIOS[d.medio_reintegro]}</td>
                    <td className="num">{pesos(d.total)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {abierto === 'anular' && (
        <PedirMotivo
          titulo={`Anular la venta ${v.numero}`}
          texto={`La mercadería vuelve al stock y la venta deja de contar. Devolvé ${pesos(v.total)} al cliente. No se puede deshacer.`}
          boton="Anular la venta"
          envio={anular}
          enviar={(motivo) => anular.mutate(motivo, { onSuccess: () => q.refetch().then(cerrar) })}
          cerrar={cerrar}
        />
      )}
      {abierto === 'devolver' && <Devolver venta={v} cerrar={cerrar} listo={() => q.refetch().then(cerrar)} />}
    </div>
  )
}

const pendiente = (l: S['VentaLinea']) => Number(l.cantidad) - Number(l.devuelto)

function Devolver({ venta: v, cerrar, listo }: { venta: S['Venta']; cerrar: () => void; listo: () => void }) {
  const n = useNegocio()
  // The id is born with the form: sending it twice registers one return (ADR-0015).
  const [id] = useState(uuidv7)
  const [cantidades, setCantidades] = useState<Record<string, string>>({})
  const [medio, setMedio] = useState<Medio>(v.pagos[0]?.medio ?? 'efectivo')
  const envio = useCambio(
    n.id,
    (body: S['DevolucionNueva']) => datos(api.POST('/v1/ventas/{id}/devoluciones', { params: { ...h(n.id), path: { id: v.id } }, body })),
    'movido',
    { reintenta: true },
  )
  const escritas = Object.entries(cantidades).filter(([, c]) => c.trim() && c.trim() !== '0')
  const lineas = escritas.flatMap(([venta_linea_id, c]) => {
    const x = leerCantidad(c)
    return x ? [{ venta_linea_id, cantidad: x }] : []
  })
  return (
    <Dialogo titulo={`Devolución de la venta ${v.numero}`} cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          envio.mutate({ id, medio_reintegro: medio, lineas }, { onSuccess: listo })
        }}
      >
        <p className="nota">Poné cuánto trajo de vuelta de cada producto. Vuelve al stock, y se reintegra lo que pagó por eso.</p>
        {v.lineas
          .filter((l) => pendiente(l) > 0)
          .map((l) => (
            <Campo key={l.id} etiqueta={l.descripcion} ayuda={`Puede devolver hasta ${cantidad(String(pendiente(l)))}.`}>
              <input
                className="campo"
                inputMode="decimal"
                placeholder="0"
                aria-invalid={(!!cantidades[l.id]?.trim() && cantidades[l.id].trim() !== '0' && !leerCantidad(cantidades[l.id])) || undefined}
                value={cantidades[l.id] ?? ''}
                onChange={(e) => setCantidades({ ...cantidades, [l.id]: e.target.value })}
              />
            </Campo>
          ))}
        <Campo etiqueta="Le devolvés la plata por">
          <select value={medio} onChange={(e) => setMedio(e.target.value as Medio)}>
            {(Object.keys(MEDIOS) as Medio[]).map((m) => (
              <option key={m} value={m}>
                {MEDIOS[m]}
              </option>
            ))}
          </select>
        </Campo>
        <Acciones envio={envio} texto="Registrar la devolución" cancelar={cerrar} listo={lineas.length > 0 && lineas.length === escritas.length} />
      </form>
    </Dialogo>
  )
}
