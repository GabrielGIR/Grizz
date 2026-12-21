import createClient from 'openapi-fetch'
import type { components, paths } from './esquema'
import { fetchSimulado } from '../simulacion/servidor'

export type S = components['schemas']

/** While the API does not exist the app answers itself (src/simulacion, ADR-0024). VITE_SIMULAR=no calls the real one. */
export const SIMULADA = import.meta.env.VITE_SIMULAR !== 'no'

export const api = createClient<paths>({
  // Simulated requests never leave the page; the host only has to make a valid URL.
  baseUrl: SIMULADA ? 'https://api.simulada/v1' : (import.meta.env.VITE_API_URL ?? '/v1'),
  fetch: SIMULADA ? fetchSimulado : undefined,
})

/** The session hands the API its access token through this. */
let token: () => Promise<string | null> = async () => null
export function usarToken(obtener: () => Promise<string | null>) {
  token = obtener
}

api.use({
  async onRequest({ request }) {
    const t = await token()
    if (t) request.headers.set('Authorization', 'Bearer ' + t)
    return request
  },
})

/** An answer in application/problem+json (RFC 9457), as an Error the UI can show. */
export class ErrorApi extends Error {
  readonly status: number
  readonly problema: S['Problema']
  constructor(status: number, problema: Partial<S['Problema']> | undefined) {
    const title = problema?.title ?? (status === 0 ? 'No hay conexión con Grizz.' : 'Algo salió mal. Probá de nuevo.')
    super(title)
    this.status = status
    this.problema = { type: problema?.type ?? 'about:blank', title, status, ...problema }
  }
}

/** The data of an openapi-fetch answer, or its problem thrown: for TanStack Query. */
export async function datos<T>(pedido: Promise<{ data?: T; error?: unknown; response: Response }>): Promise<T> {
  let r
  try {
    r = await pedido
  } catch {
    throw new ErrorApi(0, undefined)
  }
  if (r.error !== undefined || r.data === undefined) throw new ErrorApi(r.response.status, r.error as Partial<S['Problema']>)
  return r.data
}
