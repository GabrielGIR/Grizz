import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { MOVIDO, useAlta, useProveedores, yaRegistrado } from '../api/consultas'
import { Etiquetas } from '../componentes/Etiquetas'
import { Acciones, Campo } from '../componentes/Formulario'
import { leerRenglones, Renglones } from '../componentes/Renglones'
import type { Renglon } from '../componentes/Renglones'
import { YaRegistrado } from '../componentes/YaRegistrado'
import { multiplicar, pesos, sumar } from '../formato'
import { recordado, recordar } from '../memoria'
import { useNegocio } from '../negocio'

// Loading a purchase (CU-08). A long one takes a while to type: it stays in this tab until it is registered, so
// leaving to create a missing product, or a reload, loses nothing.

type Borrador = { proveedor: string; renglones: Renglon[] }

const VACIO: Borrador = { proveedor: '', renglones: [] }

export function CompraNueva() {
  const { id, sucursal, usuario } = useNegocio()
  // Another branch is another purchase.
  return <Cargar key={id + sucursal.id} clave={`grizz-compra-${id}-${sucursal.id}-${usuario.id}`} />
}

function Cargar({ clave }: { clave: string }) {
  const n = useNegocio()
  const ir = useNavigate()
  const cliente = useQueryClient()
  const proveedores = useProveedores(n.id)
  const [borrador, setBorrador] = useState(() => recordado<Borrador>(clave) ?? VACIO)
  const [editarProveedores, setEditarProveedores] = useState(false)
  useEffect(() => recordar(clave, borrador.renglones.length ? borrador : null), [clave, borrador])
  const envio = useAlta(n.id, (body: S['CompraNueva']) => datos(api.POST('/v1/compras', { params: h(n.id), body })), MOVIDO, { clave })
  const anterior = yaRegistrado(envio.error)
  const lineas = leerRenglones(borrador.renglones, true)
  const total = lineas?.reduce((t, l) => sumar(t, multiplicar(l.cantidad, l.costo_unitario)), '0')

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <p className="nota">
            <Link to="/compras">← Compras</Link>
          </p>
          <h1>Cargar una compra</h1>
          <p className="nota">La mercadería entra en {n.sucursal.nombre}.</p>
        </div>
      </header>
      <form
        className="bloque formulario formulario-ancho"
        onSubmit={(e) => {
          e.preventDefault()
          envio.mutate(
            { sucursal_id: n.sucursal.id, proveedor_id: borrador.proveedor || null, lineas: lineas! },
            {
              onSuccess: (c) => {
                cliente.setQueryData(['compra', n.id, c.id], c)
                ir(`/compras/${c.id}`, { replace: true })
              },
            },
          )
        }}
      >
        <div className="barra">
          <Campo etiqueta="Proveedor">
            <select value={borrador.proveedor} onChange={(e) => setBorrador({ ...borrador, proveedor: e.target.value })}>
              <option value="">Sin indicar</option>
              {proveedores.data?.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.nombre}
                </option>
              ))}
            </select>
          </Campo>
          <button type="button" className="btn btn-sec" onClick={() => setEditarProveedores(true)}>
            Agregar un proveedor
          </button>
        </div>
        <Renglones negocio={n.id} sucursal={n.sucursal.id} conCosto renglones={borrador.renglones} cambiar={(con) => setBorrador((b) => ({ ...b, renglones: con(b.renglones) }))} />
        <p className="nota">
          ¿Es un producto nuevo? <Link to="/productos/nuevo">Crealo</Link> y volvé: lo que cargaste acá no se pierde.
          {n.rol === 'dueno' ? ' Poné el costo como lo pagaste, sin el IVA si sos responsable inscripto.' : ' Poné el costo de la factura.'}
        </p>
        {total && (
          <dl className="totales">
            <div className="total">
              <dt>Total</dt>
              <dd>{pesos(total)}</dd>
            </div>
          </dl>
        )}
        {anterior ? (
          <YaRegistrado
            que="compra"
            id={anterior}
            otra={envio.empezarOtra}
            deCero={() => {
              envio.empezarOtra()
              setBorrador(VACIO)
            }}
          />
        ) : (
          <Acciones envio={envio} texto="Registrar la compra" enviando="Registrando…" listo={!!lineas} />
        )}
      </form>
      {editarProveedores && <Etiquetas titulo="Proveedores" que="proveedores" cerrar={() => setEditarProveedores(false)} />}
    </div>
  )
}
