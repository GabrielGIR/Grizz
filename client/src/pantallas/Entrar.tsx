import { useState } from 'react'
import { USUARIOS } from '../simulacion/datos'
import type { Rol } from '../simulacion/datos'
import type { PlanSimulado } from '../simulacion/servidor'
import { useSesion } from '../sesion'

// The simulated sign-in: who to be while there is no API. Auth0's Universal Login replaces this screen (ADR-0010).

const PERSONAS: { rol: Rol; puesto: string; ve: string }[] = [
  { rol: 'dueno', puesto: 'Dueña', ve: 'Ve la ganancia del mes, vende y administra todo.' },
  { rol: 'encargado', puesto: 'Encargado, sucursal Centro', ve: 'Vende, cambia precios y carga compras. No ve costos ni ganancia.' },
  { rol: 'empleado', puesto: 'Empleada, sucursal Norte', ve: 'Vende y consulta stock y precios de su sucursal.' },
]

const PLANES: [PlanSimulado, string][] = [
  ['prueba', 'En prueba'],
  ['basico', 'Básico'],
  ['pro', 'Pro'],
  ['vencida', 'Vencida'],
]

export function Entrar() {
  const { entrar } = useSesion()
  const [plan, setPlan] = useState<PlanSimulado>('prueba')
  return (
    <main className="entrar" id="contenido">
      <p className="marca">Grizz</p>
      <h1>Entrá a Repuestos La Curva</h1>
      <p className="entrar-nota">
        La API de Grizz todavía no existe: esta app responde con datos de ejemplo. Elegí con quién entrar para verla como la ve
        cada persona.
      </p>
      <ul className="personas">
        {PERSONAS.map((p) => (
          <li key={p.rol}>
            <button type="button" onClick={() => entrar({ rol: p.rol, plan })}>
              <span className="persona-nombre">{USUARIOS[p.rol].nombre}</span>
              <span className="persona-puesto">{p.puesto}</span>
              <span className="persona-ve">{p.ve}</span>
            </button>
          </li>
        ))}
      </ul>
      <fieldset className="entrar-plan">
        <legend>Estado del plan</legend>
        <div className="seg">
          {PLANES.map(([valor, texto]) => (
            <button key={valor} type="button" aria-pressed={plan === valor} onClick={() => setPlan(valor)}>
              {texto}
            </button>
          ))}
        </div>
      </fieldset>
    </main>
  )
}
