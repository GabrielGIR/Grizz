import { useState } from 'react'
import type { S } from '../api/cliente'
import { useCategorias } from '../api/consultas'
import { useNegocio } from '../negocio'
import { Etiquetas } from './Etiquetas'
import { Campo } from './Formulario'

export type Datos = { nombre: string; categoria_id: string; descripcion: string; alicuota_iva: S['AlicuotaIva'] }

const ALICUOTAS: Record<S['AlicuotaIva'], string> = { '21': '21 %', '10.5': '10,5 %', '27': '27 %', '0': 'Exento' }

/** What a product has besides its variants, for creating it and for changing it. */
export function DatosProducto({ datos: d, cambiar, bloqueado, children }: { datos: Datos; cambiar: (d: Datos) => void; bloqueado?: string; children?: React.ReactNode }) {
  const n = useNegocio()
  const categorias = useCategorias(n.id)
  const [editar, setEditar] = useState(false)
  return (
    <>
      <Campo etiqueta="Nombre" ayuda={bloqueado}>
        <input className="campo" required maxLength={120} autoFocus={!bloqueado} disabled={!!bloqueado} value={d.nombre} onChange={(e) => cambiar({ ...d, nombre: e.target.value })} />
      </Campo>
      <div className="campos">
        <div className="fila-campo">
          <Campo etiqueta="Categoría">
            <select required value={d.categoria_id} onChange={(e) => cambiar({ ...d, categoria_id: e.target.value })}>
              <option value="">Elegí una</option>
              {categorias.data?.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.nombre}
                </option>
              ))}
            </select>
          </Campo>
          <button type="button" className="link al-inicio" onClick={() => setEditar(true)}>
            Agregar una categoría
          </button>
        </div>
        {children}
        <Campo etiqueta="IVA" ayuda="Solo cuenta si el negocio es responsable inscripto.">
          <select value={d.alicuota_iva} onChange={(e) => cambiar({ ...d, alicuota_iva: e.target.value as S['AlicuotaIva'] })}>
            {(['21', '10.5', '27', '0'] as const).map((a) => (
              <option key={a} value={a}>
                {ALICUOTAS[a]}
              </option>
            ))}
          </select>
        </Campo>
      </div>
      <Campo etiqueta="Descripción" ayuda="Opcional. Lo que ayude a reconocerlo: «compatible con Honda CB190».">
        <textarea className="campo" rows={2} maxLength={2000} value={d.descripcion} onChange={(e) => cambiar({ ...d, descripcion: e.target.value })} />
      </Campo>
      {editar && <Etiquetas titulo="Categorías" que="categorias" cerrar={() => setEditar(false)} />}
    </>
  )
}
