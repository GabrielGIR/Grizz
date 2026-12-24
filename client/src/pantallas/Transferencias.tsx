import { useState } from 'react'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { useCambio, usePaginas } from '../api/consultas'
import { Estado } from '../componentes/Estado'
import { Acciones, Campo, Dialogo } from '../componentes/Formulario'
import { Lista } from '../componentes/Lista'
import { PestanasStock } from '../componentes/PestanasStock'
import { leerRenglones, Renglones } from '../componentes/Renglones'
import type { Renglon } from '../componentes/Renglones'
import { cantidad, fechaHora, uuidv7 } from '../formato'
import { useNegocio } from '../negocio'

/** What went from one branch to another (CU-10). It leaves one and enters the other at once, at its cost. */
export function Transferencias() {
  const n = useNegocio()
  const [nueva, setNueva] = useState(false)
  const q = usePaginas(['transferencias', n.id, n.sucursal.id], (despues) =>
    datos(api.GET('/v1/transferencias', { params: { ...h(n.id), query: { sucursal_id: n.sucursal.id, despues } } })),
  )
  const destinos = n.sucursales.filter((s) => s.id !== n.sucursal.id)
  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <h1>Transferencias</h1>
          <p className="nota">Las que salen o entran en {n.sucursal.nombre}</p>
        </div>
        {!n.soloLectura && destinos.length > 0 && (
          <div className="acciones">
            <button type="button" className="btn" onClick={() => setNueva(true)}>
              Mandar a otra sucursal
            </button>
          </div>
        )}
      </header>
      <PestanasStock />
      {destinos.length === 0 ? (
        <Estado tipo="vacio" titulo="Tu negocio tiene una sola sucursal." />
      ) : (
        <Lista q={q} vacio={{ titulo: 'Todavía no hay transferencias.' }}>
          <table className="tabla">
            <thead>
              <tr>
                <th scope="col">Qué</th>
                <th scope="col">De</th>
                <th scope="col">A</th>
                <th scope="col" className="ancha">Cuándo</th>
                <th scope="col" className="ancha">Quién</th>
              </tr>
            </thead>
            <tbody>
              {q.items.map((t) => (
                <tr key={t.id}>
                  <th scope="row">
                    {t.lineas.map((l) => (
                      <span key={l.variante_id} className="sub">
                        {cantidad(l.cantidad)} × {l.descripcion}
                      </span>
                    ))}
                    <span className="nota sub angosta">{fechaHora(t.creado_en, n.zona)}</span>
                  </th>
                  <td>{t.origen.nombre}</td>
                  <td>{t.destino.nombre}</td>
                  <td className="ancha">{fechaHora(t.creado_en, n.zona)}</td>
                  <td className="ancha">{t.usuario}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </Lista>
      )}
      {nueva && <Nueva destinos={destinos} cerrar={() => setNueva(false)} />}
    </div>
  )
}

function Nueva({ destinos, cerrar }: { destinos: S['Sucursal'][]; cerrar: () => void }) {
  const n = useNegocio()
  const [id] = useState(uuidv7)
  const [destino, setDestino] = useState(destinos[0].id)
  const [renglones, setRenglones] = useState<Renglon[]>([])
  const envio = useCambio(n.id, (body: S['TransferenciaNueva']) => datos(api.POST('/v1/transferencias', { params: h(n.id), body })), 'movido', { reintenta: true })
  const lineas = leerRenglones(renglones, false)
  return (
    <Dialogo titulo="Mandar a otra sucursal" cerrar={cerrar} ancho>
      <form
        className="formulario formulario-ancho"
        onSubmit={(e) => {
          e.preventDefault()
          envio.mutate(
            { id, origen_id: n.sucursal.id, destino_id: destino, lineas: lineas!.map(({ variante_id, cantidad }) => ({ variante_id, cantidad })) },
            { onSuccess: cerrar },
          )
        }}
      >
        <div className="campos">
          <div className="fila-campo">
            <span className="campo-etiqueta">Sale de</span>
            <p className="recuadro">{n.sucursal.nombre}</p>
          </div>
          <Campo etiqueta="Va a">
            <select value={destino} onChange={(e) => setDestino(e.target.value)}>
              {destinos.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.nombre}
                </option>
              ))}
            </select>
          </Campo>
        </div>
        <Renglones negocio={n.id} sucursal={n.sucursal.id} sale renglones={renglones} cambiar={setRenglones} />
        <Acciones envio={envio} texto="Transferir" enviando="Transfiriendo…" cancelar={cerrar} listo={!!lineas} />
      </form>
    </Dialogo>
  )
}
