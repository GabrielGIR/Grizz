import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { api, datos, h } from '../api/cliente'
import { MOVIDO, useCambio } from '../api/consultas'
import { Estado } from '../componentes/Estado'
import { PedirMotivo } from '../componentes/Formulario'
import { cantidad, fechaHora, multiplicar, pesos } from '../formato'
import { useNegocio } from '../negocio'

// One purchase, and voiding it (CU-13). A manager sees the costs only of the ones they loaded.

export function CompraDetalle() {
  const { id = '' } = useParams()
  const n = useNegocio()
  const [anulando, setAnulando] = useState(false)
  const q = useQuery({ queryKey: ['compra', n.id, id], queryFn: () => datos(api.GET('/v1/compras/{id}', { params: { ...h(n.id), path: { id } } })) })
  const anular = useCambio(
    n.id,
    (motivo: string) => datos(api.POST('/v1/compras/{id}/anular', { params: { ...h(n.id), path: { id } }, body: { motivo } })),
    MOVIDO,
  )
  if (q.isPending) return <Estado tipo="cargando" texto="Buscando la compra…" />
  if (!q.data) return <Estado tipo="error" error={q.error} reintentar={() => q.refetch()} />
  const c = q.data
  const conCosto = c.total !== undefined

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <p className="nota">
            <Link to="/compras">← Compras</Link>
          </p>
          <h1>Compra {c.numero}</h1>
          <p className="nota">
            {fechaHora(c.creado_en, n.zona)}, sucursal {c.sucursal.nombre}. {c.proveedor ? `De ${c.proveedor.nombre}. ` : ''}Cargó {c.usuario}.
          </p>
        </div>
        {!c.anulado_en && !n.soloLectura && (
          <div className="acciones">
            <button type="button" className="btn btn-sec" onClick={() => setAnulando(true)}>
              Anular
            </button>
          </div>
        )}
      </header>

      {c.anulado_en && (
        <p className="recuadro">
          Anulada el {fechaHora(c.anulado_en, n.zona)}: {c.motivo_anulacion}. La mercadería salió del stock.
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
                {conCosto && (
                  <>
                    <th scope="col" className="num ancha">
                      Costo de cada uno
                    </th>
                    <th scope="col" className="num">
                      Importe
                    </th>
                  </>
                )}
              </tr>
            </thead>
            <tbody>
              {c.lineas.map((l) => (
                <tr key={l.variante_id}>
                  <th scope="row">
                    {l.descripcion}
                    {conCosto && l.costo_unitario && <span className="nota sub angosta">A {pesos(l.costo_unitario)} cada uno</span>}
                  </th>
                  <td className="num">{cantidad(l.cantidad)}</td>
                  {conCosto && (
                    <>
                      <td className="num ancha">{l.costo_unitario && pesos(l.costo_unitario)}</td>
                      <td className="num">{l.costo_unitario && pesos(multiplicar(l.cantidad, l.costo_unitario))}</td>
                    </>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {conCosto ? (
          <dl className="totales">
            <div className="total">
              <dt>Total</dt>
              <dd>{pesos(c.total!)}</dd>
            </div>
          </dl>
        ) : (
          <p className="nota">Los costos los ve el dueño, y quien cargó la compra.</p>
        )}
      </section>

      {anulando && (
        <PedirMotivo
          titulo={`Anular la compra ${c.numero}`}
          texto="La mercadería sale del stock y el costo vuelve a como estaba. Si después de esta compra ya vendiste o moviste alguno de sus productos, no se puede: en ese caso registrá un ajuste."
          boton="Anular la compra"
          envio={anular}
          enviar={(motivo) => anular.mutate(motivo, { onSuccess: () => q.refetch().then(() => setAnulando(false)) })}
          cerrar={() => setAnulando(false)}
        />
      )}
    </div>
  )
}
