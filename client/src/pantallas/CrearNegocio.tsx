import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'
import { api, datos, reintentar } from '../api/cliente'
import type { S } from '../api/cliente'
import { useIdDeAlta } from '../api/consultas'
import { Acciones, Campo } from '../componentes/Formulario'
import { useSesion } from '../sesion'

// Whoever signs in without a business starts one here (CU-01), or came to accept an invitation.

export function CrearNegocio() {
  const { salir } = useSesion()
  const cliente = useQueryClient()
  const [nombre, setNombre] = useState('')
  const [sucursal, setSucursal] = useState('')
  const [iva, setIva] = useState<S['CondicionIva']>('monotributo')
  const { mandar } = useIdDeAlta()
  const crear = useMutation({
    mutationFn: () => mandar((id) => datos(api.POST('/v1/negocios', { body: { id, nombre: nombre.trim(), condicion_iva: iva, sucursal: sucursal.trim() || undefined } }))),
    retry: reintentar,
    onSuccess: () => cliente.invalidateQueries({ queryKey: ['yo'] }),
  })
  return (
    <div className="entrar">
      <p className="marca">Grizz</p>
      <h1>Creá tu negocio</h1>
      <p className="entrar-nota">Tenés 30 días para probar todo, sin tarjeta.</p>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          crear.mutate()
        }}
      >
        <Campo etiqueta="Nombre del negocio" ayuda="Sale en los comprobantes.">
          <input className="campo" required maxLength={80} autoFocus value={nombre} onChange={(e) => setNombre(e.target.value)} />
        </Campo>
        <Campo etiqueta="Nombre de la sucursal" ayuda="Si tenés una sola, dejalo vacío: se llama «Principal».">
          <input className="campo" maxLength={80} value={sucursal} onChange={(e) => setSucursal(e.target.value)} />
        </Campo>
        <fieldset className="opciones">
          <legend className="campo-etiqueta">Condición frente al IVA</legend>
          <label>
            <input type="radio" name="iva" checked={iva === 'monotributo'} onChange={() => setIva('monotributo')} />
            <span>
              Monotributo
              <span className="nota">El IVA de tus compras es parte del costo.</span>
            </span>
          </label>
          <label>
            <input type="radio" name="iva" checked={iva === 'responsable_inscripto'} onChange={() => setIva('responsable_inscripto')} />
            <span>
              Responsable inscripto
              <span className="nota">La ganancia se calcula sin IVA.</span>
            </span>
          </label>
        </fieldset>
        <Acciones envio={crear} texto="Crear negocio" enviando="Creando…" listo={!!nombre.trim()} />
      </form>
      <p className="nota">
        ¿Te invitaron a uno? <Link to="/invitacion">Pegá el código de la invitación</Link>, o{' '}
        <button type="button" className="link" onClick={salir}>
          salí de esta cuenta
        </button>
        .
      </p>
    </div>
  )
}
