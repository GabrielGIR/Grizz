import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, datos, h, reintentar } from './cliente'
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
  })

export const useVenta = (negocio: string, id: string) =>
  useQuery({
    queryKey: ['venta', negocio, id],
    queryFn: () => datos(api.GET('/v1/ventas/{id}', { params: { ...h(negocio), path: { id } } })),
  })

/** Everything that a sale, a purchase or an adjustment changes: stock on every list, and the month's numbers. */
const MOVIDO = ['variantes', 'productos', 'producto', 'stock', 'movimientos', 'ventas', 'compras', 'ajustes', 'transferencias', 'dashboard', 'dia']

/**
 * A change sent to the API. `cambia` are the lists it makes old; 'movido' stands for all that moving stock touches.
 * Sending it twice is safe for what carries its own id (ADR-0015), so a lost connection retries.
 */
export function useCambio<Pedido, Respuesta>(negocio: string, enviar: (p: Pedido) => Promise<Respuesta>, cambia: string[] | 'movido', { reintenta = false } = {}) {
  const cliente = useQueryClient()
  return useMutation({
    mutationFn: enviar,
    retry: reintenta ? reintentar : false,
    onSuccess: () => Promise.all((cambia === 'movido' ? MOVIDO : cambia).map((k) => cliente.invalidateQueries({ queryKey: [k, negocio] }))).then(() => undefined),
  })
}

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

export function useRegistrarVenta(negocio: string) {
  const cliente = useQueryClient()
  const cambio = useCambio(negocio, (venta: S['VentaNueva']) => datos(api.POST('/v1/ventas', { params: h(negocio), body: venta })), 'movido', { reintenta: true })
  return {
    ...cambio,
    registrar: (venta: S['VentaNueva'], lista: (v: S['Venta']) => void) =>
      cambio.mutate(venta, {
        onSuccess: (v) => {
          cliente.setQueryData(['venta', negocio, v.id], v)
          lista(v)
        },
      }),
  }
}
