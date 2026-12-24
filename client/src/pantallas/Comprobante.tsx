import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { Ref } from 'react'
import { Link, useParams } from 'react-router'
import type { S } from '../api/cliente'
import { useVenta } from '../api/consultas'
import { Estado } from '../componentes/Estado'
import { cantidad, esCero, fechaHora, MEDIOS, pesos } from '../formato'
import type { Medio } from '../formato'
import { useNegocio } from '../negocio'

// The sale's receipt (CU-16, RN-18): the API gives the sale, the page lays it out in A4 or as an 80 mm ticket,
// and the browser's print dialog prints it or saves it as a PDF. It is not an invoice and says so.

type Formato = 'a4' | 'ticket'
const CLAVE = 'grizz-comprobante'

/** The one chosen last on this device; before that, the ticket on a phone, where a whole sheet does not fit. */
function formatoGuardado(): Formato {
  const deEntrada = window.matchMedia('(max-width: 560px)').matches ? 'ticket' : 'a4'
  try {
    const guardado = localStorage.getItem(CLAVE)
    return guardado === 'ticket' || guardado === 'a4' ? guardado : deEntrada
  } catch {
    return deEntrada
  }
}

const MM = 25.4 / 96

export function Comprobante() {
  const { id = '' } = useParams()
  const n = useNegocio()
  const q = useVenta(n.id, id)
  const [formato, setFormato] = useState<Formato>(formatoGuardado)
  const [alto, setAlto] = useState(0)
  const [aviso, setAviso] = useState('')
  const hoja = useRef<HTMLElement>(null)

  function elegir(f: Formato) {
    setFormato(f)
    try {
      localStorage.setItem(CLAVE, f)
    } catch {
      // Lasts until reload.
    }
  }

  // A ticket is as long as what it lists: the page is measured so the roll is cut right after the legend.
  useLayoutEffect(() => {
    if (formato === 'ticket' && hoja.current) setAlto(Math.ceil(hoja.current.offsetHeight * MM) + 8)
  }, [formato, q.data])

  // A sheet built here and not a <style>: the page's security policy forbids inline ones (csp.json).
  useLayoutEffect(() => {
    const papel = new CSSStyleSheet()
    papel.replaceSync(formato === 'ticket' ? `@page { size: 80mm ${Math.max(alto, 100)}mm; margin: 0 }` : '@page { size: A4; margin: 16mm }')
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, papel]
    return () => {
      document.adoptedStyleSheets = document.adoptedStyleSheets.filter((h) => h !== papel)
    }
  }, [formato, alto])

  // The print dialog proposes the page title as the PDF's file name.
  const numero = q.data?.numero
  useEffect(() => {
    if (!numero) return
    const antes = document.title
    const propio = `Comprobante ${numero}`
    document.title = propio
    return () => {
      if (document.title === propio) document.title = antes
    }
  }, [numero])

  function imprimir() {
    setAviso('')
    try {
      window.print()
    } catch {
      setAviso('Este navegador no deja imprimir desde acá. Usá la opción Imprimir de su menú.')
    }
  }

  if (q.isPending) return <Estado tipo="cargando" texto="Buscando la venta…" />
  if (!q.data) return <Estado tipo="error" error={q.error} reintentar={() => q.refetch()} />
  const v = q.data

  return (
    <div className="pagina comprobante-pagina">
      <header className="pagina-cabeza no-imprimir">
        <div>
          <p className="nota">
            <Link to={`/ventas/${v.id}`}>← Venta {v.numero}</Link>
          </p>
          <h1>Comprobante</h1>
        </div>
      </header>

      <div className="comprobante-acciones no-imprimir">
        <div role="group" aria-label="Formato" className="seg">
          <button type="button" aria-pressed={formato === 'a4'} onClick={() => elegir('a4')}>
            Hoja A4
          </button>
          <button type="button" aria-pressed={formato === 'ticket'} onClick={() => elegir('ticket')}>
            Ticket 80 mm
          </button>
        </div>
        <button type="button" className="btn" onClick={imprimir}>
          Imprimir o guardar en PDF
        </button>
        <p className="nota">Para el PDF, elegí «Guardar como PDF» como impresora.</p>
        {aviso && (
          <p className="error" role="alert">
            {aviso}
          </p>
        )}
      </div>

      <div className="comprobante-fondo">
        <Hoja venta={v} formato={formato} zona={n.zona} ref={hoja} />
      </div>
    </div>
  )
}

function Hoja({ venta: v, formato, zona, ref }: { venta: S['Venta']; formato: Formato; zona: string; ref: Ref<HTMLElement> }) {
  return (
    <article className="comprobante" data-formato={formato} ref={ref} aria-label={`Comprobante de la venta ${v.numero}`}>
      <header className="comprobante-cabeza">
        <p className="comprobante-negocio">{v.negocio}</p>
        <p>Sucursal {v.sucursal.nombre}</p>
        <dl className="comprobante-datos">
          <div>
            <dt>Comprobante</dt>
            <dd>N.º {v.numero}</dd>
          </div>
          <div>
            <dt>Fecha</dt>
            <dd>{fechaHora(v.creado_en, zona)}</dd>
          </div>
          <div>
            <dt>Atendió</dt>
            <dd>{v.vendedor}</dd>
          </div>
        </dl>
      </header>

      {v.anulado_en && <p className="comprobante-anulada">Venta anulada el {fechaHora(v.anulado_en, zona)}</p>}

      <table className="comprobante-lineas">
        <thead>
          <tr>
            <th scope="col">Producto</th>
            <th scope="col" className="num">
              Cant.
            </th>
            <th scope="col" className="num">
              Precio
            </th>
            <th scope="col" className="num">
              Importe
            </th>
          </tr>
        </thead>
        <tbody>
          {v.lineas.map((l, i) => (
            <tr key={i}>
              <th scope="row">
                {l.descripcion}
                {l.promocion && <span className="comprobante-promo">{l.promocion}</span>}
              </th>
              <td className="num">{cantidad(l.cantidad)}</td>
              <td className="num">
                {l.precio_cobrado !== l.precio_lista && <s>{pesos(l.precio_lista)}</s>}
                {pesos(l.precio_cobrado)}
              </td>
              <td className="num">{pesos(l.importe)}</td>
            </tr>
          ))}
        </tbody>
      </table>

      <dl className="comprobante-totales">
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
        <div className="comprobante-total">
          <dt>Total</dt>
          <dd>{pesos(v.total)}</dd>
        </div>
      </dl>

      <dl className="comprobante-pagos">
        {v.pagos.map((p, i) => (
          <div key={i}>
            <dt>{MEDIOS[p.medio as Medio]}</dt>
            <dd>{pesos(p.monto)}</dd>
          </div>
        ))}
      </dl>

      <p className="comprobante-leyenda">Documento no válido como factura</p>
    </article>
  )
}
