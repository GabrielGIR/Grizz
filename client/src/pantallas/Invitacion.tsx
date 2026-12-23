import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { api, datos } from '../api/cliente'
import { Acciones, Campo } from '../componentes/Formulario'

// Accepting an invitation (CU-03). The code comes after the #, which browsers never send to a server:
// it does not end up in anyone's logs.

/** The link the owner shares. */
export const enlaceDeInvitacion = (codigo: string) => `${window.location.origin}/invitacion#${codigo}`

/** From a whole link or the code alone. */
const codigoDe = (texto: string) => texto.trim().split('#').at(-1)!

export function Invitacion() {
  const { hash } = useLocation()
  const ir = useNavigate()
  const cliente = useQueryClient()
  const [texto, setTexto] = useState(hash.slice(1))
  const aceptar = useMutation({
    mutationFn: () => datos(api.POST('/v1/invitaciones/aceptar', { body: { codigo: codigoDe(texto) } })),
    onSuccess: async (m) => {
      try {
        localStorage.setItem('grizz-negocio', m.negocio.id)
      } catch {
        // Then the first business opens.
      }
      await cliente.invalidateQueries()
      void ir('/', { replace: true })
    },
  })
  return (
    <main className="entrar" id="contenido">
      <p className="marca">Grizz</p>
      <h1>Sumate a un negocio</h1>
      <p className="entrar-nota">Con la invitación vas a poder vender y ver lo que el dueño te habilitó.</p>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          aceptar.mutate()
        }}
      >
        {!hash && (
          <Campo etiqueta="Link o código de la invitación">
            <input className="campo" required autoFocus autoComplete="off" value={texto} onChange={(e) => setTexto(e.target.value)} />
          </Campo>
        )}
        <Acciones envio={aceptar} texto="Aceptar la invitación" enviando="Entrando…" listo={!!codigoDe(texto)} />
      </form>
      <p className="nota">
        <Link to="/">Ahora no</Link>
      </p>
    </main>
  )
}
