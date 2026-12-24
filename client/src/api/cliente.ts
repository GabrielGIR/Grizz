import createClient from 'openapi-fetch'
import type { components, paths } from './esquema'

export type S = components['schemas']

/** Empty: the API answers on the same origin (Vite proxies /v1 while developing). */
export const URL_API = (import.meta.env.VITE_API_URL ?? '').replace(/\/$/, '')

export const api = createClient<paths>({ baseUrl: URL_API || window.location.origin })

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

/** An answer in application/problem+json (RFC 9457), as an Error the UI can show: `detail` is written for the person. */
export class ErrorApi extends Error {
  /** 0: the request never got an answer. */
  readonly status: number
  readonly codigo: string
  readonly variante?: string
  /** What to fix, when there is more than one thing: rows, names. */
  readonly lista: string[]
  /** The id this was sent with, when it was something new. */
  documento?: string
  constructor(status: number, problema?: Partial<S['Problema']>) {
    const texto = problema?.detail ?? problema?.title ?? (status === 0 ? 'No hay conexión con Grizz. Revisá internet y probá de nuevo.' : 'Algo salió mal. Probá de nuevo.')
    // Ours to solve: with this, support finds it in the logs (docs/guias/publicar.md).
    super(status === 500 && problema?.request_id ? `${texto} (código ${problema.request_id.slice(0, 8)})` : texto)
    this.status = status
    this.codigo = problema?.codigo ?? ''
    this.variante = problema?.variante_id
    this.lista = problema?.lista ?? []
  }
}

/** Told when the API stops accepting the session, to offer signing in again. */
let vencio = () => {}
export function alVencer(avisar: () => void) {
  vencio = avisar
}

/** The data of an openapi-fetch answer, or its problem thrown: for TanStack Query. */
export async function datos<T>(pedido: Promise<{ data?: T; error?: unknown; response: Response }>): Promise<T> {
  let r
  try {
    r = await pedido
  } catch (e) {
    if (e instanceof ErrorApi && e.status === 401) vencio()
    throw e instanceof ErrorApi ? e : new ErrorApi(0)
  }
  if (r.response.status === 401) vencio()
  if (!r.response.ok || r.data === undefined) throw new ErrorApi(r.response.status, r.error as Partial<S['Problema']>)
  return r.data
}

/** The business id travels in every request about it. */
export const h = (negocio: string) => ({ header: { 'X-Negocio-Id': negocio } })

/** A request that never got an answer may be sent again, or one that did not get past the front door; a 4xx is an answer, not a hiccup. */
export const reintentar = (n: number, e: Error) => n < 2 && (sinRespuesta(e) || (e instanceof ErrorApi && e.status === 429))

/** Nobody knows if it was done: the request, or its answer, got lost on the way. */
export const sinRespuesta = (e: unknown) => e instanceof ErrorApi && [0, 502, 503, 504].includes(e.status)

/** The API answered that no, so what was on screen is no longer true. An expired session or a busy moment do not say that. */
export const esNegativa = (e: unknown) => e instanceof ErrorApi && e.status >= 400 && e.status < 500 && ![401, 408, 429].includes(e.status)

/** Downloads a file the API builds (Excel, ZIP): a link cannot carry the token, so it goes through fetch. */
export async function descargar(pedido: Promise<{ data?: Blob; error?: unknown; response: Response }>, nombre: string) {
  const url = URL.createObjectURL(await datos(pedido))
  const a = document.createElement('a')
  a.href = url
  a.download = nombre
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}
