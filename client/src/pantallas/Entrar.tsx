import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { useLocation } from 'react-router'
import { Aviso, Campo } from '../componentes/Formulario'
import { useSesion } from '../sesion'

// The way in. Auth0 has its own page for the password (ADR-0010); here is only the door.

export function Entrar() {
  const { entrar } = useSesion()
  const invitado = useLocation().pathname === '/invitacion'
  return (
    <main className="entrar" id="contenido">
      <p className="marca">Grizz</p>
      <h1>{invitado ? 'Te invitaron a un negocio' : 'Cuánto ganás de verdad'}</h1>
      <p className="entrar-nota">
        {invitado
          ? 'Entrá o creá tu cuenta para aceptar la invitación.'
          : 'Cargá tus ventas, compras y gastos, y mirá la ganancia real de tu negocio, mes a mes.'}
      </p>
      {entrar ? (
        <button type="button" className="btn" onClick={entrar}>
          Entrar o crear una cuenta
        </button>
      ) : (
        <EntrarLocal />
      )}
    </main>
  )
}

/** Development only: any email gets in, without a password. The API that answers this never runs in production. */
function EntrarLocal() {
  const { entrarLocal } = useSesion()
  const [email, setEmail] = useState('')
  const [nombre, setNombre] = useState('')
  const envio = useMutation({ mutationFn: () => entrarLocal!(email.trim(), nombre.trim()) })
  return (
    <form
      className="formulario"
      onSubmit={(e) => {
        e.preventDefault()
        envio.mutate()
      }}
    >
      <Aviso>Estás en tu máquina: entrás con cualquier email, sin contraseña. Cada email es una persona distinta.</Aviso>
      <Campo etiqueta="Email">
        <input className="campo" type="email" required autoComplete="email" autoFocus value={email} onChange={(e) => setEmail(e.target.value)} />
      </Campo>
      <Campo etiqueta="Nombre">
        <input className="campo" required autoComplete="name" value={nombre} onChange={(e) => setNombre(e.target.value)} />
      </Campo>
      <Aviso error={envio.error} />
      <button className="btn" disabled={envio.isPending}>
        {envio.isPending ? 'Entrando…' : 'Entrar'}
      </button>
    </form>
  )
}
