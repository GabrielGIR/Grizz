import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useSearchParams } from 'react-router'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { useCambio } from '../api/consultas'
import { Estado } from '../componentes/Estado'
import { Etiquetas } from '../componentes/Etiquetas'
import { Acciones, Campo, Dialogo, PedirMotivo } from '../componentes/Formulario'
import { esCero, fechaLarga, leerMonto, mayuscula, nombreMes, pesos, sumarMes, uuidv7 } from '../formato'
import { useHoy, useNegocio } from '../negocio'

// The month's expenses (CU-17): what is not merchandise. They come off the profit of the month they are dated in.

const useCategoriasDeGasto = (negocio: string) =>
  useQuery({
    queryKey: ['gasto-categorias', negocio, false],
    queryFn: () => datos(api.GET('/v1/gasto-categorias', { params: h(negocio) })),
  })

export function Gastos() {
  const n = useNegocio()
  const detalle = (g: S['Gasto']) => (g.anulado_en ? `Anulado: ${g.motivo_anulacion}` : g.descripcion)
  const donde = (g: S['Gasto']) => n.sucursales.find((s) => s.id === g.sucursal_id)?.nombre ?? (g.sucursal_id ? 'Archivada' : 'Todo el negocio')
  const hoy = useHoy()
  const [busqueda, setBusqueda] = useSearchParams()
  const mes = busqueda.get('mes') ?? hoy.slice(0, 7)
  const irA = (m: string) => setBusqueda(m === hoy.slice(0, 7) ? {} : { mes: m }, { replace: true })
  const [abierto, setAbierto] = useState<'nuevo' | 'categorias' | S['Gasto'] | null>(null)
  const cerrar = () => setAbierto(null)
  const q = useQuery({
    queryKey: ['gastos', n.id, mes],
    queryFn: () => datos(api.GET('/v1/gastos', { params: { ...h(n.id), query: { mes } } })),
    placeholderData: keepPreviousData,
  })
  const anular = useCambio(
    n.id,
    (p: { id: string; motivo: string }) => datos(api.POST('/v1/gastos/{id}/anular', { params: { ...h(n.id), path: { id: p.id } }, body: { motivo: p.motivo } })),
    ['gastos', 'dashboard'],
  )

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <h1>Gastos</h1>
        {!n.soloLectura && (
          <div className="acciones">
            <button type="button" className="btn" onClick={() => setAbierto('nuevo')}>
              Cargar un gasto
            </button>
            <button type="button" className="btn btn-sec" onClick={() => setAbierto('categorias')}>
              Categorías
            </button>
          </div>
        )}
      </header>

      <div className="mes" role="group" aria-label="Mes">
        <button type="button" className="btn-icono" aria-label="Mes anterior" onClick={() => irA(sumarMes(mes, -1))}>
          ←
        </button>
        <span aria-live="polite">{mayuscula(nombreMes(mes, { anio: true }))}</span>
        <button type="button" className="btn-icono" aria-label="Mes siguiente" disabled={mes >= hoy.slice(0, 7)} onClick={() => irA(sumarMes(mes, 1))}>
          →
        </button>
      </div>

      {q.isPending ? (
        <Estado tipo="cargando" />
      ) : q.isError ? (
        <Estado tipo="error" error={q.error} reintentar={() => q.refetch()} />
      ) : q.data.gastos.length === 0 ? (
        <Estado tipo="vacio" titulo={`No hay gastos cargados en ${nombreMes(mes)}.`} texto="Alquiler, sueldos, luz, impuestos: todo lo que no es mercadería. Sin ellos, la ganancia sale más alta de lo que es." />
      ) : (
        <section className="bloque" data-actualizando={q.isPlaceholderData || undefined}>
          <h2>Total: {pesos(q.data.total)}</h2>
          <div className="desplazable">
            <table className="tabla">
              <thead>
                <tr>
                  <th scope="col">Categoría</th>
                  <th scope="col" className="ancha">Día</th>
                  <th scope="col" className="ancha">Detalle</th>
                  <th scope="col" className="ancha">Sucursal</th>
                  <th scope="col" className="num">
                    Monto
                  </th>
                  <th scope="col">
                    <span className="sr-only">Acciones</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {q.data.gastos.map((g) => (
                  <tr key={g.id} data-anulado={!!g.anulado_en || undefined}>
                    <th scope="row">
                      {g.categoria.nombre}
                      <span className="nota sub angosta">{[fechaLarga(g.fecha), detalle(g), donde(g)].filter(Boolean).join(' · ')}</span>
                    </th>
                    <td className="ancha">{fechaLarga(g.fecha)}</td>
                    <td className="ancha">{detalle(g)}</td>
                    <td className="ancha">{donde(g)}</td>
                    <td className="num">{pesos(g.monto)}</td>
                    <td className="num">
                      {!g.anulado_en && !n.soloLectura && (
                        <button type="button" className="link" onClick={() => setAbierto(g)}>
                          Anular
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {abierto === 'nuevo' && <GastoNuevo hoy={hoy} cerrar={cerrar} listo={(fecha) => (cerrar(), irA(fecha.slice(0, 7)))} />}
      {abierto === 'categorias' && (
        <Etiquetas titulo="Categorías de gastos" que="gasto-categorias" cerrar={cerrar} />
      )}
      {abierto && typeof abierto === 'object' && (
        <PedirMotivo
          titulo={`Anular el gasto de ${pesos(abierto.monto)}`}
          texto="Deja de contar en la ganancia del mes. Queda a la vista, tachado, con el motivo."
          boton="Anular el gasto"
          envio={anular}
          enviar={(motivo) => anular.mutate({ id: abierto.id, motivo }, { onSuccess: cerrar })}
          cerrar={cerrar}
        />
      )}
    </div>
  )
}

function GastoNuevo({ hoy, cerrar, listo }: { hoy: string; cerrar: () => void; listo: (fecha: string) => void }) {
  const n = useNegocio()
  const categorias = useCategoriasDeGasto(n.id)
  const [id] = useState(uuidv7)
  const [monto, setMonto] = useState('')
  const envio = useCambio(n.id, (body: S['GastoNuevo']) => datos(api.POST('/v1/gastos', { params: h(n.id), body })), ['gastos', 'dashboard'], { reintenta: true })
  const leido = leerMonto(monto)
  return (
    <Dialogo titulo="Cargar un gasto" cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          const f = new FormData(e.currentTarget)
          const fecha = String(f.get('fecha'))
          envio.mutate(
            {
              id,
              fecha,
              categoria_id: String(f.get('categoria')),
              monto: leido!,
              descripcion: String(f.get('descripcion')).trim(),
              sucursal_id: String(f.get('sucursal') ?? '') || null,
            },
            { onSuccess: () => listo(fecha) },
          )
        }}
      >
        <Campo etiqueta="Categoría">
          <select name="categoria" required>
            {categorias.data?.map((c) => (
              <option key={c.id} value={c.id}>
                {c.nombre}
              </option>
            ))}
          </select>
        </Campo>
        <div className="campos">
          <Campo etiqueta="Monto en pesos">
            <input
              className="campo"
              inputMode="decimal"
              required
              autoFocus
              placeholder="350.000"
              aria-invalid={(!!monto && !leido) || undefined}
              value={monto}
              onChange={(e) => setMonto(e.target.value)}
            />
          </Campo>
          <Campo etiqueta="Día">
            <input className="campo" type="date" name="fecha" required max={hoy} defaultValue={hoy} />
          </Campo>
        </div>
        <Campo etiqueta="Detalle" ayuda="Opcional.">
          <input className="campo" name="descripcion" maxLength={200} />
        </Campo>
        {n.sucursales.length > 1 && (
          <Campo etiqueta="Sucursal">
            <select name="sucursal">
              <option value="">Todo el negocio</option>
              {n.sucursales.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.nombre}
                </option>
              ))}
            </select>
          </Campo>
        )}
        <Acciones envio={envio} texto="Cargar" cancelar={cerrar} listo={!!leido && !esCero(leido) && !!categorias.data?.length} />
      </form>
    </Dialogo>
  )
}
