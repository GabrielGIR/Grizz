import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { useCambio, useCategorias } from '../api/consultas'
import { Acciones, Aviso, Campo } from '../componentes/Formulario'
import { SoloPro } from '../componentes/SoloPro'
import { esCero, leerPorcentaje, pesos } from '../formato'
import { useNegocio } from '../negocio'

// Raising many prices at once (CU-20). Prices never change on their own (RN-23): first the list of what would
// change, then the person takes out what they do not want and applies the rest, all or nothing.

const REDONDEOS = { 0: 'No redondear', 10: 'A la decena', 50: 'A los $50', 100: 'A los $100', 500: 'A los $500', 1000: 'A los $1.000' } as const
type Redondeo = S['Redondeo']
type Simulado = S['PrecioSimulado']

const TANDA = 200
const claveDe = (p: Simulado) => p.sucursal_id + p.variante_id

export function Precios() {
  const n = useNegocio()
  const categorias = useCategorias(n.id)
  const esDueno = n.rol === 'dueno'
  const [modo, setModo] = useState<'aumento' | 'margen'>('aumento')
  const [texto, setTexto] = useState('')
  const [baja, setBaja] = useState(false)
  const [sucursal, setSucursal] = useState(esDueno && n.sucursales.length > 1 ? '' : n.sucursal.id)
  const [categoria, setCategoria] = useState('')
  const [redondeo, setRedondeo] = useState<Redondeo>(100)
  const [fuera, setFuera] = useState<Set<string>>(new Set())
  const [visibles, setVisibles] = useState(TANDA)

  const simular = useMutation({
    mutationFn: async () => {
      const comun = { sucursal_id: sucursal || null, categoria_id: categoria || null, redondear_a: redondeo }
      const p = leerPorcentaje(texto)!
      const r =
        modo === 'margen'
          ? await datos(api.POST('/v1/precios/sugeridos', { params: h(n.id), body: { ...comun, margen: p } }))
          : await datos(api.POST('/v1/precios/aumento', { params: h(n.id), body: { ...comun, porcentaje: baja ? `-${p}` : p } }))
      return r.precios
    },
    onSuccess: () => {
      setFuera(new Set())
      setVisibles(TANDA)
      aplicar.reset()
    },
  })
  const aplicar = useCambio(n.id, (precios: S['PrecioNuevo'][]) => datos(api.PUT('/v1/precios', { params: h(n.id), body: { precios } })), ['productos', 'producto', 'variantes', 'stock'])

  if (!n.tiene('actualizar_precios'))
    return <SoloPro titulo="Los aumentos masivos son de Pro." texto="Subís todos los precios de una categoría por un porcentaje, o los calculás por la ganancia que querés, y ves cada uno antes de aplicarlo." />

  // Rounding a cheap product to the nearest $500 can leave it at zero: those stay as they are.
  const enCero = simular.data?.filter((p) => esCero(p.nuevo)).length ?? 0
  const lista = simular.data?.filter((p) => p.nuevo !== p.anterior && !esCero(p.nuevo)) ?? []
  const elegidos = lista.filter((p) => !fuera.has(claveDe(p)))
  const varias = new Set(lista.map((p) => p.sucursal_id)).size > 1
  const conCosto = lista.some((p) => p.costo_promedio !== undefined)
  // What is on screen has to be what the form says.
  const alCambiar = <T,>(poner: (v: T) => void) => (v: T) => {
    poner(v)
    simular.reset()
  }

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <p className="nota">
            <Link to="/productos">← Productos</Link>
          </p>
          <h1>Aumentar precios</h1>
          <p className="nota">Primero ves cómo quedarían. No cambia nada hasta que lo aplicás.</p>
        </div>
      </header>

      <form
        className="bloque formulario"
        onSubmit={(e) => {
          e.preventDefault()
          simular.mutate()
        }}
      >
        {esDueno && (
          <fieldset className="opciones">
            <legend className="sr-only">Cómo calcularlos</legend>
            <label>
              <input type="radio" name="modo" checked={modo === 'aumento'} onChange={() => alCambiar(setModo)('aumento')} />
              Por un porcentaje
            </label>
            <label>
              <input type="radio" name="modo" checked={modo === 'margen'} onChange={() => alCambiar(setModo)('margen')} />
              Por la ganancia que quiero en cada uno
            </label>
          </fieldset>
        )}
        <div className="campos">
          <Campo
            etiqueta={modo === 'margen' ? 'Ganancia sobre el precio, en %' : baja ? 'Bajar un %' : 'Aumentar un %'}
            ayuda={modo === 'margen' ? 'Con 40, de cada $100 que cobrás ganás $40. Queda afuera lo que no tiene costo.' : undefined}
          >
            <input className="campo" inputMode="decimal" required autoFocus placeholder={modo === 'margen' ? '40' : '8,5'} value={texto} onChange={(e) => alCambiar(setTexto)(e.target.value)} />
          </Campo>
          <Campo etiqueta="Redondear">
            <select value={redondeo} onChange={(e) => alCambiar(setRedondeo)(Number(e.target.value) as Redondeo)}>
              {Object.entries(REDONDEOS).map(([v, t]) => (
                <option key={v} value={v}>
                  {t}
                </option>
              ))}
            </select>
          </Campo>
          <Campo etiqueta="Categoría">
            <select value={categoria} onChange={(e) => alCambiar(setCategoria)(e.target.value)}>
              <option value="">Todas</option>
              {categorias.data?.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.nombre}
                </option>
              ))}
            </select>
          </Campo>
          {esDueno && n.sucursales.length > 1 && (
            <Campo etiqueta="Sucursal">
              <select value={sucursal} onChange={(e) => alCambiar(setSucursal)(e.target.value)}>
                <option value="">Todas</option>
                {n.sucursales.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.nombre}
                  </option>
                ))}
              </select>
            </Campo>
          )}
        </div>
        {modo === 'aumento' && (
          <label className="opcion">
            <input type="checkbox" checked={baja} onChange={(e) => alCambiar(setBaja)(e.target.checked)} />
            Es una baja de precios
          </label>
        )}
        <Acciones envio={simular} texto="Ver cómo quedan" enviando="Calculando…" listo={!!leerPorcentaje(texto) && !n.soloLectura} />
      </form>

      {aplicar.data && (
        <p className="recuadro" role="status">
          Listo: {aplicar.data.cambiados === 1 ? 'cambió 1 precio' : `cambiaron ${aplicar.data.cambiados} precios`}.
        </p>
      )}
      {simular.data && !aplicar.data && lista.length === 0 && <p className="recuadro">Con esos datos no cambia ningún precio.</p>}

      {!aplicar.data && enCero > 0 && (
        <p className="recuadro">
          {enCero === 1 ? 'Un precio queda como está' : `${enCero} precios quedan como están`}: con ese redondeo daría $0. Para {enCero === 1 ? 'cambiarlo' : 'cambiarlos'}, elegí un redondeo más chico.
        </p>
      )}
      {!aplicar.data && lista.length > 0 && (
        <section className="bloque" aria-labelledby="t-simulados">
          <h2 id="t-simulados">{elegidos.length === 1 ? 'Cambiaría 1 precio' : `Cambiarían ${elegidos.length} precios`}</h2>
          <div className="desplazable">
            <table className="tabla">
              <thead>
                <tr>
                  <th scope="col">
                    <span className="sr-only">Aplicar</span>
                  </th>
                  <th scope="col">Producto</th>
                  {varias && <th scope="col">Sucursal</th>}
                  {conCosto && (
                    <th scope="col" className="num">
                      Costo
                    </th>
                  )}
                  <th scope="col" className="num">
                    Hoy
                  </th>
                  <th scope="col" className="num">
                    Quedaría
                  </th>
                </tr>
              </thead>
              <tbody>
                {lista.slice(0, visibles).map((p) => {
                  const clave = claveDe(p)
                  return (
                    <tr key={clave}>
                      <td>
                        <input
                          type="checkbox"
                          aria-label={`Cambiar el precio de ${p.descripcion}`}
                          checked={!fuera.has(clave)}
                          onChange={(e) => {
                            const s = new Set(fuera)
                            if (e.target.checked) s.delete(clave)
                            else s.add(clave)
                            setFuera(s)
                          }}
                        />
                      </td>
                      <th scope="row">{p.descripcion}</th>
                      {varias && <td>{n.sucursales.find((s) => s.id === p.sucursal_id)?.nombre}</td>}
                      {conCosto && <td className="num">{p.costo_promedio && !esCero(p.costo_promedio) ? pesos(p.costo_promedio) : '—'}</td>}
                      <td className="num">{p.anterior ? pesos(p.anterior) : 'Sin precio'}</td>
                      <td className="num">{pesos(p.nuevo)}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
          {lista.length > visibles && (
            <button type="button" className="link" onClick={() => setVisibles(visibles + TANDA)}>
              Ver más ({lista.length - visibles})
            </button>
          )}
          <Aviso error={aplicar.error} />
          <div className="acciones">
            <button
              type="button"
              className="btn"
              disabled={aplicar.isPending || elegidos.length === 0}
              onClick={() =>
                aplicar.mutate(elegidos.map((p) => ({ sucursal_id: p.sucursal_id, variante_id: p.variante_id, precio: p.nuevo, ...(p.anterior && { anterior: p.anterior }) })))
              }
            >
              {aplicar.isPending ? 'Aplicando…' : elegidos.length === 1 ? 'Cambiar 1 precio' : `Cambiar ${elegidos.length} precios`}
            </button>
          </div>
        </section>
      )}
    </div>
  )
}
