import { useState } from 'react'
import { Link } from 'react-router'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { useCambio } from '../api/consultas'
import { Aviso, Campo } from '../componentes/Formulario'
import { uuidv7 } from '../formato'
import { useNegocio } from '../negocio'

// Bringing the products from a spreadsheet (CU-07): choose the file, read what is wrong row by row, and only
// then import. With a single mistake nothing is imported.

const COLUMNAS = ['producto', 'categoria', 'unidad', 'descripcion', 'atributo1', 'valor1', 'atributo2', 'valor2', 'atributo3', 'valor3', 'sku', 'codigo_barras', 'precio', 'costo', 'cantidad']
const EJEMPLO = [
  ['Casco integral', 'Cascos', 'unidad', '', 'Talle', 'M', 'Color', 'Negro', '', '', 'CAS-M-N', '', '185000', '112000', '4'],
  ['Casco integral', 'Cascos', 'unidad', '', 'Talle', 'L', 'Color', 'Negro', '', '', 'CAS-L-N', '', '185000', '112000', '3'],
  ['Aceite 4T 20W50', 'Lubricantes', 'unidad', 'Botella de 1 litro', '', '', '', '', '', '', '', '7790001000012', '14500', '9200', '24'],
]

/** With semicolons and a byte order mark, which is how Excel in Spanish opens it with the columns and accents in place. */
function bajarPlantilla() {
  const texto = '\uFEFF' + [COLUMNAS, ...EJEMPLO].map((f) => f.join(';')).join('\r\n') + '\r\n'
  const url = URL.createObjectURL(new Blob([texto], { type: 'text/csv;charset=utf-8' }))
  const a = document.createElement('a')
  a.href = url
  a.download = 'plantilla-grizz.csv'
  a.click()
  URL.revokeObjectURL(url)
}

/** The text of the file. Excel saves "CSV" in Windows' own encoding unless told otherwise: what is not UTF-8 is that. */
async function leerArchivo(archivo: File) {
  const bytes = await archivo.arrayBuffer()
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes)
  } catch {
    return new TextDecoder('windows-1252').decode(bytes)
  }
}

type Planilla = { id: string; nombre: string; csv: string }

export function Importar() {
  const n = useNegocio()
  const [sucursal, setSucursal] = useState(n.sucursal.id)
  const [planilla, setPlanilla] = useState<Planilla | null>(null)
  const [mal, setMal] = useState<string | null>(null)
  const enviar = ({ id, csv, confirmar }: S['ImportacionPedida']) => datos(api.POST('/v1/importaciones', { params: h(n.id), body: { id, csv, confirmar, sucursal_id: sucursal } }))
  const revisar = useCambio(n.id, enviar, [])
  const importar = useCambio(n.id, enviar, 'movido', { reintenta: true })

  async function elegir(archivo: File | undefined) {
    setPlanilla(null)
    setMal(null)
    revisar.reset()
    importar.reset()
    if (!archivo) return
    if (/\.(xlsx?|ods)$/i.test(archivo.name)) return setMal('Ese archivo es una planilla de Excel. Guardala como CSV (Archivo, Guardar como, «CSV UTF-8») y elegí ese archivo.')
    if (archivo.size > 2_000_000) return setMal('El archivo pesa más de 2 MB. Dividilo en varios.')
    const p = { id: uuidv7(), nombre: archivo.name, csv: await leerArchivo(archivo) }
    if (!p.csv.trim()) return setMal('El archivo está vacío.')
    setPlanilla(p)
    revisar.mutate({ id: p.id, csv: p.csv, confirmar: false, sucursal_id: sucursal })
  }

  const informe = revisar.data
  const hecho = importar.data
  if (hecho?.confirmada)
    return (
      <div className="pagina">
        <div className="hecha">
          <h1>{hecho.productos === 1 ? 'Se importó 1 producto' : `Se importaron ${hecho.productos} productos`}</h1>
          <p>Ya tienen precio en todas las sucursales, y su stock y su costo en {n.sucursales.find((s) => s.id === sucursal)?.nombre}.</p>
          <div className="acciones">
            <Link className="btn" to="/productos">
              Ver los productos
            </Link>
            <Link className="btn btn-sec" to="/vender">
              Empezar a vender
            </Link>
          </div>
        </div>
      </div>
    )

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <p className="nota">
            <Link to="/productos">← Productos</Link>
          </p>
          <h1>Importar una planilla</h1>
          <p className="nota">Carga productos nuevos con su precio, su costo y cuántos hay. Primero la revisamos: con algún error no se importa nada.</p>
        </div>
      </header>

      <section className="bloque">
        <div className="formulario">
          <p>
            Bajá la plantilla, completala en Excel o en Google Sheets con una fila por variante, y guardala como CSV. El costo es obligatorio: sin él no hay ganancia que calcular.
          </p>
          <div>
            <button type="button" className="btn btn-sec" onClick={bajarPlantilla}>
              Bajar la plantilla
            </button>
          </div>
          {n.sucursales.length > 1 && (
            <Campo etiqueta="Dónde está la mercadería">
              <select value={sucursal} disabled={importar.isPending} onChange={(e) => setSucursal(e.target.value)}>
                {n.sucursales.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.nombre}
                  </option>
                ))}
              </select>
            </Campo>
          )}
          <Campo etiqueta="Tu planilla" ayuda="Un archivo CSV de hasta 2 MB y 5.000 filas.">
            <input
              className="campo campo-archivo"
              type="file"
              accept=".csv,text/csv"
              disabled={importar.isPending || n.soloLectura}
              // The same file, corrected, has to be read again.
              onClick={(e) => (e.currentTarget.value = '')}
              onChange={(e) => void elegir(e.target.files?.[0])}
            />
          </Campo>
          {mal && (
            <p className="error" role="alert">
              {mal}
            </p>
          )}
          {revisar.isPending && <p role="status">Revisando {planilla?.nombre}…</p>}
          <Aviso error={revisar.error} />
        </div>
      </section>

      {informe && planilla && informe.total_errores > 0 && (
        <section className="bloque" aria-labelledby="t-errores">
          <h2 id="t-errores">{informe.total_errores === 1 ? 'Hay 1 error' : `Hay ${informe.total_errores} errores`} para corregir</h2>
          <p className="nota">Corregilos en la planilla, guardala y volvé a elegirla. El número de fila es el que ves en Excel.</p>
          <div className="desplazable">
            <table className="tabla">
              <thead>
                <tr>
                  <th scope="col">Fila</th>
                  <th scope="col">Columna</th>
                  <th scope="col">Qué pasa</th>
                </tr>
              </thead>
              <tbody>
                {informe.errores.map((e, i) => (
                  <tr key={i}>
                    <td>{e.fila}</td>
                    <td>{e.columna || '—'}</td>
                    <td>{e.detalle}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {informe.total_errores > informe.errores.length && <p className="nota">Se muestran los primeros {informe.errores.length}.</p>}
        </section>
      )}

      {informe && planilla && informe.total_errores === 0 && (
        <section className="bloque" aria-labelledby="t-lista">
          <h2 id="t-lista">
            La planilla está bien: {informe.productos === 1 ? '1 producto' : `${informe.productos} productos`} en {informe.filas === 1 ? '1 fila' : `${informe.filas} filas`}
          </h2>
          <div className="formulario">
            {informe.categorias_nuevas.length > 0 && <p>Se crean estas categorías: {informe.categorias_nuevas.join(', ')}.</p>}
            <Aviso error={importar.error} />
            <div className="acciones">
              <button type="button" className="btn" disabled={importar.isPending} onClick={() => importar.mutate({ id: planilla.id, csv: planilla.csv, confirmar: true, sucursal_id: sucursal })}>
                {importar.isPending ? 'Importando…' : 'Importar'}
              </button>
            </div>
          </div>
        </section>
      )}
    </div>
  )
}
