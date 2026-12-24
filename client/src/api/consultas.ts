import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useRef, useState } from 'react'
import { uuidv7 } from '../formato'
import { recordado, recordar } from '../memoria'
import { api, datos, ErrorApi, h, reintentar, sinRespuesta } from './cliente'
import type { S } from './cliente'

// What more than one screen asks for. What a single screen needs lives next to it.
// Every key is [what, business, ...]: changing something invalidates by its first two.

export const useYo = () => useQuery({ queryKey: ['yo'], queryFn: () => datos(api.GET('/v1/me')) })

export const usePermisos = (negocio: string | undefined) =>
  useQuery({
    queryKey: ['permisos', negocio],
    queryFn: () => datos(api.GET('/v1/me/permisos', { params: h(negocio!) })),
    enabled: !!negocio,
  })

export const useSucursales = (negocio: string | undefined) =>
  useQuery({
    queryKey: ['sucursales', negocio],
    queryFn: () => datos(api.GET('/v1/sucursales', { params: h(negocio!) })),
    enabled: !!negocio,
  })

export const useDashboard = (negocio: string, mes: string | undefined, expresado: S['Expresado']) =>
  useQuery({
    queryKey: ['dashboard', negocio, mes ?? 'actual', expresado],
    // Without a month the server answers the current one, in the business's time zone: the device's clock never decides it.
    queryFn: () => datos(api.GET('/v1/dashboard', { params: { ...h(negocio), query: { ...(mes ? { mes } : {}), expresado } } })),
    // Refetch keeps the frame: the previous month stays on screen, dimmed, until the new one arrives.
    placeholderData: keepPreviousData,
  })

/** The search of something to sell or move, also for asking it directly: a scanner's Enter does not wait for the typing to settle. */
export const consultaVariantes = (negocio: string, sucursal: string, buscar: string) => ({
  queryKey: ['variantes', negocio, sucursal, buscar],
  queryFn: () => datos(api.GET('/v1/variantes', { params: { ...h(negocio), query: { sucursal_id: sucursal, buscar: buscar || undefined, limite: 12 } } })),
})

export const useVariantes = (negocio: string, sucursal: string, buscar: string) =>
  useQuery({ ...consultaVariantes(negocio, sucursal, buscar), placeholderData: keepPreviousData })

export const useCategorias = (negocio: string, archivadas = false) =>
  useQuery({
    queryKey: ['categorias', negocio, archivadas],
    queryFn: () => datos(api.GET('/v1/categorias', { params: { ...h(negocio), query: { archivadas } } })),
  })

export const useProveedores = (negocio: string, archivadas = false) =>
  useQuery({
    queryKey: ['proveedores', negocio, archivadas],
    queryFn: () => datos(api.GET('/v1/proveedores', { params: { ...h(negocio), query: { archivadas } } })),
  })

export const usePromociones = (negocio: string, sucursal: string) =>
  useQuery({
    queryKey: ['promociones', negocio, sucursal, 'vigentes'],
    queryFn: () => datos(api.GET('/v1/promociones', { params: { ...h(negocio), query: { sucursal_id: sucursal, vigentes: true } } })),
  })

export const useVistaPrevia = (negocio: string, borrador: S['BorradorVenta']) =>
  useQuery({
    queryKey: ['vista-previa', negocio, borrador],
    queryFn: () => datos(api.POST('/v1/ventas/vista-previa', { params: h(negocio), body: borrador })),
    enabled: borrador.lineas.length > 0,
    // Prices and stock may have changed since the same basket was last on screen.
    staleTime: 0,
    gcTime: 0,
    placeholderData: keepPreviousData,
    retry: false,
    // Without it nothing can be charged: it keeps trying until the connection is back.
    refetchInterval: (q) => (sinRespuesta(q.state.error) ? 3000 : false),
  })

export const useVenta = (negocio: string, id: string) =>
  useQuery({
    queryKey: ['venta', negocio, id],
    queryFn: () => datos(api.GET('/v1/ventas/{id}', { params: { ...h(negocio), path: { id } } })),
  })

/** Everything that a sale, a purchase or an adjustment changes: stock on every list, and the month's numbers. */
export const MOVIDO = ['variantes', 'productos', 'producto', 'stock', 'movimientos', 'venta', 'ventas', 'compra', 'compras', 'ajustes', 'transferencias', 'dashboard', 'dia']

/** Asks again for those lists of a business. Resolves when the ones on screen arrived. */
function useInvalidar(negocio: string) {
  const cliente = useQueryClient()
  return (claves: string[]) => Promise.all(claves.map((k) => cliente.invalidateQueries({ queryKey: [k, negocio] }))).then(() => undefined)
}

/**
 * A change to something that already exists. `cambia` are the lists it makes old, asked again also when it fails:
 * if the API refused it, what was on screen may be why.
 */
export function useCambio<Pedido, Respuesta>(negocio: string, enviar: (p: Pedido) => Promise<Respuesta>, cambia: string[]) {
  const invalidar = useInvalidar(negocio)
  return useMutation({ mutationFn: enviar, onSuccess: () => invalidar(cambia), onError: () => void invalidar(cambia) })
}

const SIN_RESPUESTA =
  'Grizz no respondió, y puede haberse registrado igual. Revisá internet y probá de nuevo desde acá: no se carga dos veces.'

/**
 * Sends something new, whose id this app names so that a retry never registers it twice (ADR-0015).
 *
 * The id is born when it is first sent, not when the screen opens: the API refuses one from more than ten minutes ago,
 * and a counter stays open all day. It is kept until the API says that it was registered, because until then nobody
 * knows if the last attempt was. If it grew old waiting, the API's answer proves that it was not: it takes a new one.
 *
 * With `clave`, the id outlives the screen, next to the draft saved under that name.
 */
export function useIdDeAlta(clave?: string) {
  const [inicial] = useState(() => (clave ? recordado<string>(clave + '-id') : null))
  const id = useRef(inicial)
  const poner = (nuevo: string | null) => {
    id.current = nuevo
    if (clave) recordar(clave + '-id', nuevo)
  }
  return {
    async mandar<R>(enviar: (id: string) => Promise<R>): Promise<R> {
      const intento = () => {
        if (!id.current) poner(uuidv7())
        return enviar(id.current!)
      }
      try {
        return await intento().catch((e) => {
          if (!(e instanceof ErrorApi) || e.codigo !== 'reloj_corrido') throw e
          poner(null)
          return intento()
        })
      } catch (e) {
        const error = sinRespuesta(e) ? new ErrorApi((e as ErrorApi).status, { detail: SIN_RESPUESTA }) : e
        if (error instanceof ErrorApi) error.documento = id.current ?? undefined
        throw error
      }
    },
    /** What comes next is something else. */
    olvidar: () => poner(null),
  }
}

/**
 * Registers something new. It is said as soon as the API answers: waiting for the lists would leave a sale already
 * charged on "Cobrando…". With `clave`, the draft saved under that name is thrown away, even if the person already left the screen.
 */
export function useAlta<Pedido extends { id?: string }, Respuesta>(
  negocio: string,
  enviar: (p: Pedido) => Promise<Respuesta>,
  cambia: string[],
  { clave, siFalla = [] }: { clave?: string; siFalla?: string[] } = {},
) {
  const invalidar = useInvalidar(negocio)
  const { mandar, olvidar } = useIdDeAlta(clave)
  const cambio = useMutation({
    mutationFn: (pedido: Omit<Pedido, 'id'>) => mandar((id) => enviar({ ...pedido, id } as Pedido)),
    retry: reintentar,
    onSuccess: () => {
      olvidar()
      if (clave) recordar(clave, null)
      void invalidar(cambia)
    },
    onError: () => void invalidar([...cambia, ...siFalla]),
  })
  return {
    ...cambio,
    /** Forgets the attempt that was not resolved: the next one is another document. */
    empezarOtra: () => {
      olvidar()
      cambio.reset()
    },
  }
}

/** The document that an earlier attempt did register, when this one was refused because it says something else. */
export const yaRegistrado = (e: unknown) => (e instanceof ErrorApi && e.codigo === 'id_con_otro_contenido' ? e.documento : undefined)

/** A list served in pages: every page so far, flattened, and how to ask for the next. */
export function usePaginas<T>(clave: unknown[], pagina: (despues: string | undefined) => Promise<{ items: T[]; siguiente: string | null }>) {
  const q = useInfiniteQuery({
    queryKey: clave,
    queryFn: ({ pageParam }) => pagina(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (p) => p.siguiente ?? undefined,
    placeholderData: keepPreviousData,
  })
  return { ...q, items: q.data?.pages.flatMap((p) => p.items) ?? [] }
}
