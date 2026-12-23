import { useState } from 'react'
import { api, datos, ErrorApi, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { useCambio } from '../api/consultas'
import { cantidad, conSigno, esCero, leerCantidad, leerCosto, restarCantidad, uuidv7 } from '../formato'
import { useNegocio } from '../negocio'
import { BuscarVariante, describir } from './BuscarVariante'
import { Acciones, Campo, Dialogo } from './Formulario'

export const MOTIVOS: Record<S['MotivoAjuste'], string> = {
  conteo: 'Conté y no coincide',
  merma: 'Se venció o se perdió',
  rotura: 'Se rompió',
  otro: 'Otro',
}

type Variante = { id: string; nombre: string; stock: string }

/**
 * An adjustment (CU-09). A count asks how many there are and works out the difference; a loss asks how many;
 * anything else, also which way. The cost is asked only when the API says that this product never had one.
 */
export function AjusteNuevo({ variante, cerrar }: { variante?: Variante; cerrar: () => void }) {
  const n = useNegocio()
  const [id] = useState(uuidv7)
  const [elegida, setElegida] = useState<Variante | null>(variante ?? null)
  const [motivo, setMotivo] = useState<S['MotivoAjuste']>('conteo')
  const [texto, setTexto] = useState('')
  const [entra, setEntra] = useState(false)
  const [detalle, setDetalle] = useState('')
  const [costo, setCosto] = useState('')
  const envio = useCambio(n.id, (body: S['AjusteNuevo']) => datos(api.POST('/v1/ajustes', { params: h(n.id), body })), 'movido', { reintenta: true })
  const faltaCosto = envio.error instanceof ErrorApi && envio.error.codigo === 'falta_costo'
  const [pideCosto, setPideCosto] = useState(false)

  const contado = /^0+$/.test(texto.trim()) ? '0' : leerCantidad(texto)
  const cambio = !elegida || !contado ? null : motivo === 'conteo' ? restarCantidad(contado, elegida.stock) : motivo === 'otro' && entra ? contado : `-${contado}`
  const listo = !!cambio && !esCero(cambio) && (!pideCosto || !!leerCosto(costo))

  return (
    <Dialogo titulo="Ajustar el stock" cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          envio.mutate(
            { id, sucursal_id: n.sucursal.id, variante_id: elegida!.id, cantidad: cambio!, motivo, detalle: detalle.trim(), costo_unitario: pideCosto ? leerCosto(costo)! : undefined },
            { onSuccess: cerrar, onError: (err) => err instanceof ErrorApi && err.codigo === 'falta_costo' && setPideCosto(true) },
          )
        }}
      >
        {elegida ? (
          <p className="recuadro">
            {elegida.nombre}. En {n.sucursal.nombre} hay {cantidad(elegida.stock)}.
            {!variante && (
              <button type="button" className="link" onClick={() => setElegida(null)}>
                Cambiar
              </button>
            )}
          </p>
        ) : (
          <BuscarVariante negocio={n.id} sucursal={n.sucursal.id} elegir={(v) => setElegida({ id: v.id, nombre: describir(v), stock: v.stock })} />
        )}
        <Campo etiqueta="Qué pasó">
          <select value={motivo} onChange={(e) => setMotivo(e.target.value as S['MotivoAjuste'])}>
            {Object.entries(MOTIVOS).map(([m, t]) => (
              <option key={m} value={m}>
                {t}
              </option>
            ))}
          </select>
        </Campo>
        {motivo === 'otro' && (
          <fieldset className="opciones">
            <legend className="sr-only">Entra o sale</legend>
            <label>
              <input type="radio" name="sentido" checked={!entra} onChange={() => setEntra(false)} />
              Sale mercadería
            </label>
            <label>
              <input type="radio" name="sentido" checked={entra} onChange={() => setEntra(true)} />
              Entra mercadería
            </label>
          </fieldset>
        )}
        <Campo
          etiqueta={motivo === 'conteo' ? 'Cuántos contaste' : 'Cuántos'}
          ayuda={motivo === 'conteo' && cambio ? (esCero(cambio) ? 'Coincide: no hay nada que ajustar.' : `Se ajusta ${conSigno(cambio)}.`) : undefined}
        >
          <input className="campo" inputMode="decimal" required aria-invalid={(!!texto && !contado) || undefined} value={texto} onChange={(e) => setTexto(e.target.value)} />
        </Campo>
        {pideCosto && (
          <Campo etiqueta="Cuánto te costó cada uno" ayuda="Este producto nunca tuvo un costo en esta sucursal. Sin él no se puede calcular la ganancia.">
            <input className="campo" inputMode="decimal" required autoFocus placeholder="$" value={costo} onChange={(e) => setCosto(e.target.value)} />
          </Campo>
        )}
        <Campo etiqueta="Detalle" ayuda="Opcional.">
          <input className="campo" maxLength={200} value={detalle} onChange={(e) => setDetalle(e.target.value)} />
        </Campo>
        <Acciones envio={faltaCosto ? { ...envio, error: null } : envio} texto="Ajustar" cancelar={cerrar} listo={listo} />
      </form>
    </Dialogo>
  )
}
