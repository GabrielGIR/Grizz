import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, datos } from './cliente'
import type { S } from './cliente'

// One hook per operation of openapi.yaml that the screens use. The business id travels as X-Negocio-Id.

const h = (negocio: string) => ({ header: { 'X-Negocio-Id': negocio } })

export const useYo = () => useQuery({ queryKey: ['me'], queryFn: () => datos(api.GET('/me')) })

export const usePermisos = (negocio: string | undefined) =>
  useQuery({
    queryKey: ['permisos', negocio],
    queryFn: () => datos(api.GET('/me/permisos', { params: h(negocio!) })),
    enabled: !!negocio,
  })

export const useSucursales = (negocio: string | undefined) =>
  useQuery({
    queryKey: ['sucursales', negocio],
    queryFn: () => datos(api.GET('/sucursales', { params: h(negocio!) })),
    enabled: !!negocio,
  })

export const useDashboard = (negocio: string, mes: string | undefined, expresado: S['Dashboard']['expresado']) =>
  useQuery({
    queryKey: ['dashboard', negocio, mes ?? 'actual', expresado],
    // Without a month the server answers the current one, in the business's time zone: the device's clock never decides it.
    queryFn: () => datos(api.GET('/dashboard', { params: { ...h(negocio), query: { ...(mes ? { mes } : {}), expresado } } })),
    // Refetch keeps the frame: the previous month stays on screen, dimmed, until the new one arrives.
    placeholderData: keepPreviousData,
  })

/** The search, also for asking it directly: a scanner's Enter does not wait for the typing to settle. */
export const consultaVariantes = (negocio: string, sucursal: string, buscar: string) => ({
  queryKey: ['variantes', negocio, sucursal, buscar],
  queryFn: () =>
    datos(api.GET('/variantes', { params: { ...h(negocio), query: { sucursal_id: sucursal, buscar: buscar || undefined, limite: 12 } } })),
})

export const useVariantes = (negocio: string, sucursal: string, buscar: string) =>
  useQuery({ ...consultaVariantes(negocio, sucursal, buscar), placeholderData: keepPreviousData })

export const usePromociones = (negocio: string) =>
  useQuery({
    queryKey: ['promociones', negocio],
    queryFn: () => datos(api.GET('/promociones', { params: h(negocio) })),
    staleTime: 5 * 60_000,
  })

export const useVistaPrevia = (negocio: string, borrador: S['BorradorVenta']) =>
  useQuery({
    queryKey: ['vista-previa', negocio, borrador],
    queryFn: () => datos(api.POST('/ventas/vista-previa', { params: h(negocio), body: borrador })),
    enabled: borrador.lineas.length > 0,
    placeholderData: keepPreviousData,
    retry: false,
  })

export function useRegistrarVenta(negocio: string) {
  const cliente = useQueryClient()
  return useMutation({
    mutationFn: (venta: S['VentaNueva']) => datos(api.POST('/ventas', { params: h(negocio), body: venta })),
    // Retrying is safe: the sale carries its own id (ADR-0015).
    retry: (n, e) => n < 2 && 'status' in e && (e as { status: number }).status === 0,
    onSuccess: (venta) => {
      cliente.setQueryData(['venta', negocio, venta.id], venta)
      // Stock and this month's numbers changed.
      cliente.invalidateQueries({ queryKey: ['variantes', negocio] })
      cliente.invalidateQueries({ queryKey: ['dashboard', negocio] })
    },
  })
}

export const useVenta = (negocio: string, id: string) =>
  useQuery({
    queryKey: ['venta', negocio, id],
    queryFn: () => datos(api.GET('/ventas/{id}', { params: { ...h(negocio), path: { id } } })),
  })
