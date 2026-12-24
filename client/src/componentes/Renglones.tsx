import { cantidad, esCero, leerCantidad, leerCosto, multiplicar, pesos, restarCantidad, sumarCantidad } from '../formato'
import type { S } from '../api/cliente'
import { BuscarVariante, describir } from './BuscarVariante'

// The lines of a purchase or a transfer: a search that adds, and a row for each product.

export type Renglon = { variante: S['VarianteVenta']; cantidad: string; costo: string }

const cantidadDe = (r: Renglon) => {
  const c = leerCantidad(r.cantidad)
  return c && (r.variante.unidad !== 'unidad' || !c.includes('.')) ? c : null
}

/** The lines ready to send, or null while something in them does not read. */
export function leerRenglones(renglones: Renglon[], conCosto: boolean) {
  const lineas = renglones.map((r) => ({ variante_id: r.variante.id, cantidad: cantidadDe(r), costo_unitario: conCosto ? leerCosto(r.costo) : '0' }))
  return lineas.length > 0 && lineas.every((l) => l.cantidad && l.costo_unitario) ? (lineas as { variante_id: string; cantidad: string; costo_unitario: string }[]) : null
}

export function Renglones({
  negocio,
  sucursal,
  renglones,
  cambiar,
  conCosto = false,
  sale = false,
}: {
  negocio: string
  sucursal: string
  renglones: Renglon[]
  /** Takes what to do with the lines, not how they end up: two scans may answer at once, and none may undo the other. */
  cambiar: (con: (rs: Renglon[]) => Renglon[]) => void
  conCosto?: boolean
  /** The goods leave this branch: warn when there are not that many. */
  sale?: boolean
}) {
  const poner = (id: string, campo: 'cantidad' | 'costo', valor: string) => cambiar((rs) => rs.map((r) => (r.variante.id === id ? { ...r, [campo]: valor } : r)))

  // Scanning the same box again counts one more.
  const agregar = (v: S['VarianteVenta']) =>
    cambiar((rs) =>
      rs.some((r) => r.variante.id === v.id)
        ? rs.map((r) => (r.variante.id === v.id ? { ...r, variante: v, cantidad: sumarCantidad(leerCantidad(r.cantidad) ?? '0', '1').replace('.', ',') } : r))
        : [...rs, { variante: v, cantidad: '1', costo: '' }],
    )

  return (
    <div className="renglones">
      <BuscarVariante negocio={negocio} sucursal={sucursal} elegir={agregar} etiqueta="Agregar un producto" />
      {renglones.length > 0 && (
        <div className="desplazable">
          <table className="tabla tabla-campos">
            <thead>
              <tr>
                <th scope="col">Producto</th>
                <th scope="col">Cantidad</th>
                {conCosto && <th scope="col">Costo de cada uno</th>}
                {conCosto && (
                  <th scope="col" className="num">
                    Importe
                  </th>
                )}
                <th scope="col">
                  <span className="sr-only">Quitar</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {renglones.map((r) => {
                const c = cantidadDe(r)
                const costo = leerCosto(r.costo)
                const falta = sale && c !== null && restarCantidad(r.variante.stock, c).startsWith('-')
                const nombre = describir(r.variante)
                return (
                  <tr key={r.variante.id}>
                    <th scope="row">
                      {nombre}
                      <span className={falta ? 'error sub' : 'nota sub'}>
                        {falta ? 'Solo hay ' : 'Hay '}
                        {esCero(r.variante.stock) ? 'cero' : cantidad(r.variante.stock)}
                      </span>
                    </th>
                    <td>
                      <input
                        className="campo"
                        inputMode="decimal"
                        aria-label={`Cantidad de ${nombre}`}
                        aria-invalid={!c || falta || undefined}
                        value={r.cantidad}
                        onChange={(e) => poner(r.variante.id, 'cantidad', e.target.value)}
                      />
                    </td>
                    {conCosto && (
                      <td>
                        <input
                          className="campo"
                          inputMode="decimal"
                          placeholder="$"
                          aria-label={`Costo de ${nombre}`}
                          aria-invalid={(!!r.costo && !costo) || undefined}
                          value={r.costo}
                          onChange={(e) => poner(r.variante.id, 'costo', e.target.value)}
                        />
                      </td>
                    )}
                    {conCosto && <td className="num">{c && costo ? pesos(multiplicar(c, costo)) : '—'}</td>}
                    <td className="num">
                      <button type="button" className="btn-icono" aria-label={`Quitar ${nombre}`} onClick={() => cambiar((rs) => rs.filter((x) => x.variante.id !== r.variante.id))}>
                        ×
                      </button>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
