import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { api, datos, ErrorApi, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { MOVIDO, useAlta } from '../api/consultas'
import { cantidad, conSigno, esCero, leerCantidad, leerCosto, restarCantidad } from '../formato'
import { useNegocio } from '../negocio'
import { BuscarVariante, describir } from './BuscarVariante'
import { mensaje } from './Estado'
import { Acciones, Campo, Dialogo } from './Formulario'

export const MOTIVOS: Record<S['MotivoAjuste'], string> = {
  conteo: 'Conté y no coincide',
  merma: 'Se venció o se perdió',
  rotura: 'Se rompió',
  otro: 'Otro',
}

type Variante = { id: string; producto: string; nombre: string }

/**
 * How many the system says there are, as of when the count starts. It does not refresh on its own: if something is sold
 * while counting, the difference still has to be against what was there, and the API is the one that notices (409).
 */
function useStockVisto(v: Variante | null) {
  const n = useNegocio()
  return useQuery({
    queryKey: ['stock-visto', n.id, n.sucursal.id, v?.id],
    queryFn: async () => {
      const p = await datos(api.GET('/v1/productos/{id}', { params: { ...h(n.id), path: { id: v!.producto } } }))
      return p.variantes.find((x) => x.id === v!.id)?.sucursales.find((s) => s.sucursal_id === n.sucursal.id)?.stock ?? '0'
    },
    enabled: !!v,
    staleTime: Infinity,
    gcTime: 0,
    refetchOnReconnect: false,
  })
}

/**
 * An adjustment (CU-09). A count asks how many there are and works out the difference; a loss asks how many;
 * anything else, also which way. The cost is asked only when the API says that this product never had one.
 */
export function AjusteNuevo({ variante, cerrar }: { variante?: Variante; cerrar: () => void }) {
  const n = useNegocio()
  const [elegida, setElegida] = useState<Variante | null>(variante ?? null)
  const [motivo, setMotivo] = useState<S['MotivoAjuste']>('conteo')
  const [texto, setTexto] = useState('')
  const [entra, setEntra] = useState(false)
  const [detalle, setDetalle] = useState('')
  const [costo, setCosto] = useState('')
  const envio = useAlta(n.id, (body: S['AjusteNuevo']) => datos(api.POST('/v1/ajustes', { params: h(n.id), body })), MOVIDO)
  const visto = useStockVisto(elegida)
  const stock = visto.isFetching ? undefined : visto.data
  const faltaCosto = envio.error instanceof ErrorApi && envio.error.codigo === 'falta_costo'
  const [pideCosto, setPideCosto] = useState(false)

  const contado = /^0+$/.test(texto.trim()) ? '0' : leerCantidad(texto)
  const cambio = !elegida || !contado || stock === undefined ? null : motivo === 'conteo' ? restarCantidad(contado, stock) : motivo === 'otro' && entra ? contado : `-${contado}`
  const listo = !!cambio && !esCero(cambio) && (!pideCosto || !!leerCosto(costo))

  return (
    <Dialogo titulo="Ajustar el stock" cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          envio.mutate(
            {
              sucursal_id: n.sucursal.id,
              variante_id: elegida!.id,
              cantidad: cambio!,
              motivo,
              detalle: detalle.trim(),
              costo_unitario: pideCosto ? leerCosto(costo)! : undefined,
              stock_visto: motivo === 'conteo' ? stock : undefined,
            },
            {
              onSuccess: cerrar,
              onError: (err) => {
                if (!(err instanceof ErrorApi)) return
                if (err.codigo === 'falta_costo') setPideCosto(true)
                // What was counted may or may not include what moved meanwhile: only the person knows, so it is asked again.
                if (err.codigo === 'stock_cambio') {
                  setTexto('')
                  void visto.refetch()
                }
              },
            },
          )
        }}
      >
        {elegida ? (
          <p className="recuadro">
            {elegida.nombre}. {stock === undefined ? (visto.isError ? mensaje(visto.error) : 'Buscando cuántos hay…') : `En ${n.sucursal.nombre} hay ${cantidad(stock)}.`}
            {visto.isError && !visto.isFetching && (
              <button type="button" className="link" onClick={() => visto.refetch()}>
                Probar de nuevo
              </button>
            )}
            {!variante && (
              <button type="button" className="link" onClick={() => setElegida(null)}>
                Cambiar
              </button>
            )}
          </p>
        ) : (
          <BuscarVariante negocio={n.id} sucursal={n.sucursal.id} elegir={(v) => setElegida({ id: v.id, producto: v.producto_id, nombre: describir(v) })} />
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
