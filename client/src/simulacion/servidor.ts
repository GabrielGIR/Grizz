// A stand-in for the API, until it exists (ADR-0024). It answers the same requests the real one will, by openapi.yaml,
// and keeps the business rules the docs give (RN-11 to RN-19, the role matrix, the plan states).
// It runs in the page, as the `fetch` of the API client: no service worker, so it also works where those are blocked.
// Money is counted in whole cents (BigInt), never in floats.

import type { components } from '../api/esquema'
import {
  CATEGORIAS,
  DOLAR,
  HOY,
  IPC,
  MEDIOS_NOVIEMBRE,
  MESES,
  NEGOCIO,
  PRIMER_MES,
  PRODUCTOS,
  PROMOCIONES,
  SUCURSALES,
  USUARIOS,
  VARIANTES,
  id,
} from './datos'
import type { Promocion, Rol, Variante } from './datos'

type S = components['schemas']
type Medio = S['MedioPago']
type Expresado = S['Dashboard']['expresado']

// ---------------------------------------------------------------- the simulated session

export type PlanSimulado = 'prueba' | 'basico' | 'pro' | 'vencida'

/** The simulated access token carries who is signed in and the plan's state: "sim.<rol>.<plan>". */
export const tokenSimulado = (rol: Rol, plan: PlanSimulado) => `sim.${rol}.${plan}`

function quien(request: Request): { rol: Rol; plan: PlanSimulado } | null {
  const m = request.headers.get('Authorization')?.match(/^Bearer sim\.(dueno|encargado|empleado)\.(prueba|basico|pro|vencida)$/)
  return m ? { rol: m[1] as Rol, plan: m[2] as PlanSimulado } : null
}

// ---------------------------------------------------------------- money in cents

const centavos = (pesos: number) => BigInt(Math.round(pesos * 100))
const leer = (decimal: string) => {
  const [e, f = ''] = decimal.replace('-', '').split('.')
  const v = BigInt(e) * 100n + BigInt((f + '00').slice(0, 2))
  return decimal.startsWith('-') ? -v : v
}
const texto = (c: bigint) => {
  const neg = c < 0n
  const a = neg ? -c : c
  return (neg ? '-' : '') + (a / 100n).toString() + '.' + (a % 100n).toString().padStart(2, '0')
}
/** Rounded half away from zero: a / b. */
const dividir = (a: bigint, b: bigint) => {
  const neg = a < 0n !== b < 0n
  const [x, y] = [a < 0n ? -a : a, b < 0n ? -b : b]
  const q = (2n * x + y) / (2n * y)
  return neg ? -q : q
}
/** A quantity as thousandths: "1.25" → 1250n. */
const milesimas = (cantidad: string) => {
  const [e, f = ''] = cantidad.split('.')
  return BigInt(e) * 1000n + BigInt((f + '000').slice(0, 3))
}
const porCantidad = (precio: bigint, cantidad: string) => dividir(precio * milesimas(cantidad), 1000n)
/** A share in % with one decimal: 612400 of 4820000 → "12.7". */
const tanto = (parte: bigint, todo: bigint) => {
  if (todo === 0n) return '0.0'
  const d = dividir(parte * 1000n, todo)
  const neg = d < 0n
  const a = neg ? -d : d
  return (neg ? '-' : '') + (a / 10n).toString() + '.' + (a % 10n).toString()
}

// ---------------------------------------------------------------- answers

class Problema extends Error {
  readonly status: number
  readonly type: string
  readonly title: string
  readonly extra: Record<string, unknown>
  constructor(status: number, type: string, title: string, extra: Record<string, unknown> = {}) {
    super(title)
    this.status = status
    this.type = type
    this.title = title
    this.extra = extra
  }
}

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

const problema = (p: Problema) =>
  new Response(JSON.stringify({ type: 'https://grizz/problemas/' + p.type, title: p.title, status: p.status, ...p.extra }), {
    status: p.status,
    headers: { 'Content-Type': 'application/problem+json' },
  })

// ---------------------------------------------------------------- state that changes: sales made in this session

type VentaGuardada = S['Venta'] & { costos: { producto_id: string; ventas: bigint; costo: bigint }[]; pagosC: { medio: Medio; monto: bigint }[] }
const VENTAS = new Map<string, VentaGuardada>()

// The landing's sale: a helmet and two oils, paid part in cash and part with Mercado Pago.
VENTAS.set(id(5001), {
  id: id(5001),
  numero: '0001-00000318',
  negocio: { nombre: NEGOCIO.nombre },
  sucursal: { id: SUCURSALES[0].id, nombre: SUCURSALES[0].nombre },
  vendedor: { nombre: USUARIOS.encargado.nombre },
  creado_en: '2026-11-14T20:42:00Z',
  lineas: [
    { descripcion: 'Casco integral · M · Negro', cantidad: '1', precio_lista: '92000.00', precio_cobrado: '92000.00', promocion: null, importe: '92000.00', total: '92000.00' },
    { descripcion: 'Aceite 4T 1 L', cantidad: '2', precio_lista: '9800.00', precio_cobrado: '9800.00', promocion: null, importe: '19600.00', total: '19600.00' },
  ],
  pagos: [
    { medio: 'efectivo', monto: '60000.00' },
    { medio: 'mercado_pago', monto: '51600.00' },
  ],
  promocion_medio: null,
  subtotal: '111600.00',
  descuento_medio_pago: '0.00',
  total: '111600.00',
  anulado_en: null,
  costos: [],
  pagosC: [],
})

// ---------------------------------------------------------------- the request, as the contract allows it

// The real API validates every body against openapi.yaml before the handler (ADR-0015) and answers 400.
// The simulation checks the same patterns for what it reads, so a badly built request fails the same way.
const PATRON = {
  id: /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i,
  monto: /^-?\d{1,12}(\.\d{1,2})?$/,
  cantidad: /^\d{1,9}(\.\d{1,3})?$/,
}
const MEDIOS_VALIDOS: Medio[] = ['efectivo', 'debito', 'credito', 'transferencia', 'mercado_pago', 'otro']

function invalido(campo: string): never {
  throw new Problema(400, 'pedido-invalido', 'El pedido no respeta el contrato de la API.', { detail: `${campo} no es válido.` })
}

function validarBorrador(b: unknown, nueva: boolean): asserts b is S['VentaNueva'] {
  const o = (x: unknown): x is Record<string, unknown> => typeof x === 'object' && x !== null && !Array.isArray(x)
  const texto = (x: unknown, re: RegExp) => typeof x === 'string' && re.test(x)
  if (!o(b)) invalido('El cuerpo')
  if (!texto(b.sucursal_id, PATRON.id)) invalido('sucursal_id')
  if (!Array.isArray(b.lineas) || b.lineas.length > 200) invalido('lineas')
  if (!Array.isArray(b.pagos) || b.pagos.length > 6) invalido('pagos')
  b.lineas.forEach((l: unknown, i: number) => {
    if (!o(l)) invalido(`lineas[${i}]`)
    if (!texto(l.variante_id, PATRON.id)) invalido(`lineas[${i}].variante_id`)
    if (!texto(l.cantidad, PATRON.cantidad)) invalido(`lineas[${i}].cantidad`)
    if (l.precio_manual !== undefined && !texto(l.precio_manual, PATRON.monto)) invalido(`lineas[${i}].precio_manual`)
    if (l.promocion_id !== undefined && !texto(l.promocion_id, PATRON.id)) invalido(`lineas[${i}].promocion_id`)
  })
  b.pagos.forEach((p: unknown, i: number) => {
    if (!o(p)) invalido(`pagos[${i}]`)
    if (!MEDIOS_VALIDOS.includes(p.medio as Medio)) invalido(`pagos[${i}].medio`)
    if (!texto(p.monto, PATRON.monto)) invalido(`pagos[${i}].monto`)
  })
  if (b.promocion_medio_id !== undefined && !texto(b.promocion_medio_id, PATRON.id)) invalido('promocion_medio_id')
  if (nueva) {
    if (!texto(b.id, PATRON.id)) invalido('id')
    if (!texto(b.total, PATRON.monto)) invalido('total')
    if (!b.lineas.length) invalido('lineas')
    if (!b.pagos.length) invalido('pagos')
  }
}

async function cuerpo(request: Request): Promise<unknown> {
  try {
    return await request.json()
  } catch {
    invalido('El cuerpo')
  }
}

// ---------------------------------------------------------------- rules

const normal = (s: string) =>
  s
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()

const descripcion = (v: Variante) => [v.producto.nombre, ...v.valores].join(' · ')

const ahora = () => new Date(`${HOY}T${new Date().toISOString().slice(11)}`)
const vigente = (p: Promocion) => new Date(p.desde) <= ahora() && ahora() < new Date(p.hasta)

function sucursalPermitida(rol: Rol, sucursalId: string) {
  const s = SUCURSALES.find((x) => x.id === sucursalId)
  if (!s) throw new Problema(404, 'no-existe', 'La sucursal no existe.')
  const propia = USUARIOS[rol].sucursal_id
  if (propia && propia !== sucursalId) throw new Problema(403, 'otra-sucursal', 'Solo podés operar en tu sucursal.')
  return s
}

/** RN-12 to RN-15: what each line costs, the payment-method discount spread over the lines, what is left to pay. */
function calcular(rol: Rol, b: S['BorradorVenta']) {
  sucursalPermitida(rol, b.sucursal_id)
  const pedidas = new Map<string, bigint>()
  const lineas = b.lineas.map((l) => {
    const v = VARIANTES.find((x) => x.id === l.variante_id)
    if (!v) throw new Problema(422, 'validacion', 'Hay un producto que no existe.')
    if (milesimas(l.cantidad) === 0n) throw new Problema(422, 'validacion', 'Una cantidad no puede ser cero.')
    if (v.producto.unidad === 'unidad' && l.cantidad.includes('.')) throw new Problema(422, 'validacion', `${descripcion(v)} se vende por unidad.`)
    const lista = leer(v.producto.precio)
    const promociones = PROMOCIONES.filter(
      (p) => p.tipo !== 'medio_pago' && vigente(p) && (p.producto_ids.includes(v.producto.id) || p.categoria_ids.includes(v.producto.categoria_id)),
    )
    let cobrado = lista
    let total = porCantidad(lista, l.cantidad)
    let promocion: string | null = null
    if (l.precio_manual !== undefined) {
      if (rol === 'empleado') throw new Problema(403, 'rol', 'Un empleado no puede cambiar el precio de lista.')
      if (l.precio_manual.startsWith('-')) throw new Problema(422, 'validacion', `El precio de ${descripcion(v)} no puede ser negativo.`)
      cobrado = leer(l.precio_manual)
      total = porCantidad(cobrado, l.cantidad)
    } else if (l.promocion_id) {
      const p = promociones.find((x) => x.id === l.promocion_id)
      if (p?.tipo === 'porcentaje') {
        cobrado = dividir(lista * (1000n - BigInt(Math.round(Number(p.porcentaje) * 10))), 1000n)
        total = porCantidad(cobrado, l.cantidad)
        promocion = p.id
      } else if (p?.tipo === 'cantidad') {
        // The free units are the line's own (RN-13 picks the cheapest; within one line they are all the same price).
        const unidades = milesimas(l.cantidad) / 1000n
        const gratis = (unidades / BigInt(p.lleva)) * BigInt(p.lleva - p.paga)
        total = porCantidad(lista, l.cantidad) - lista * gratis
        cobrado = dividir(total * 1000n, milesimas(l.cantidad))
        promocion = p.id
      }
    }
    pedidas.set(v.id, (pedidas.get(v.id) ?? 0n) + milesimas(l.cantidad))
    return { v, l, lista, cobrado, total, promocion, promociones: promociones.map((p) => p.id), descuentoMedio: 0n }
  })

  // RN-13: a payment-method promotion holds only if the sale is paid entirely by that method. With nothing paid yet, it is assumed.
  const promoMedio = PROMOCIONES.find((p) => p.id === b.promocion_medio_id && p.tipo === 'medio_pago' && vigente(p))
  const aplica = !!promoMedio && promoMedio.tipo === 'medio_pago' && b.pagos.every((p) => p.medio === promoMedio.medio_pago)
  const bruto = lineas.reduce((s, l) => s + l.total, 0n)
  if (aplica && promoMedio.tipo === 'medio_pago' && bruto > 0n) {
    const descuento = dividir(bruto * BigInt(Math.round(Number(promoMedio.porcentaje) * 10)), 1000n)
    let repartido = 0n
    lineas.forEach((l, i) => {
      // RN-15: in proportion to each line, the rounding left on the last one.
      l.descuentoMedio = i === lineas.length - 1 ? descuento - repartido : dividir(descuento * l.total, bruto)
      repartido += l.descuentoMedio
    })
  }
  const descuentoMedio = lineas.reduce((s, l) => s + l.descuentoMedio, 0n)
  const total = bruto - descuentoMedio
  const pagado = b.pagos.reduce((s, p) => s + leer(p.monto), 0n)
  const stock = (v: Variante) => BigInt(v.stock[b.sucursal_id] ?? 0) * 1000n
  return {
    lineas,
    promoMedio: aplica ? promoMedio : undefined,
    vista: {
      lineas: lineas.map((l) => ({
        variante_id: l.v.id,
        cantidad: l.l.cantidad,
        precio_lista: texto(l.lista),
        precio_cobrado: texto(l.cobrado),
        promociones: l.promociones,
        promocion_id: l.promocion,
        importe: texto(l.total),
        descuento_medio_pago: texto(l.descuentoMedio),
        total: texto(l.total - l.descuentoMedio),
        stock: String(l.v.stock[b.sucursal_id] ?? 0),
        alcanza: (pedidas.get(l.v.id) ?? 0n) <= stock(l.v),
      })),
      promociones_medio: PROMOCIONES.filter((p) => p.tipo === 'medio_pago' && vigente(p)).map((p) => p.id),
      promocion_medio_aplica: aplica,
      subtotal: texto(bruto),
      descuento_medio_pago: texto(descuentoMedio),
      total: texto(total),
      pagado: texto(pagado),
      falta: texto(total - pagado),
    } satisfies S['VistaPrevia'],
  }
}

function registrar(rol: Rol, plan: PlanSimulado, b: S['VentaNueva']): [number, S['Venta']] {
  const ya = VENTAS.get(b.id)
  if (ya) return [200, publica(ya)]
  if (plan === 'vencida') throw soloLectura()
  const { lineas, vista, promoMedio } = calcular(rol, b)
  const sin = vista.lineas.find((l) => !l.alcanza)
  if (sin) {
    const v = VARIANTES.find((x) => x.id === sin.variante_id)!
    throw new Problema(409, 'sin-stock', `No alcanza el stock de ${descripcion(v)}: ${sin.stock === '1' ? 'queda 1' : 'quedan ' + sin.stock}.`, { variante_id: v.id })
  }
  if (b.promocion_medio_id && !promoMedio) throw new Problema(422, 'promocion', 'La promoción por medio de pago no corresponde a estos pagos.')
  if (b.pagos.some((p) => !esPositivo(p.monto))) throw new Problema(422, 'validacion', 'Cada pago tiene que ser mayor que cero.')
  if (leer(vista.falta) !== 0n) throw new Problema(422, 'pagos', 'Los pagos no suman el total.')
  if (leer(b.total) !== leer(vista.total)) throw new Problema(409, 'total', 'El total cambió: revisá la venta antes de cobrar.')

  const s = SUCURSALES.find((x) => x.id === b.sucursal_id)!
  s.ultimo += 1
  for (const l of lineas) l.v.stock[s.id] -= Number(milesimas(l.l.cantidad)) / 1000
  const venta: VentaGuardada = {
    id: b.id,
    numero: `${s.punto}-${String(s.ultimo).padStart(8, '0')}`,
    negocio: { nombre: NEGOCIO.nombre },
    sucursal: { id: s.id, nombre: s.nombre },
    vendedor: { nombre: USUARIOS[rol].nombre },
    creado_en: ahora().toISOString(),
    lineas: lineas.map((l, i) => ({
      descripcion: descripcion(l.v),
      cantidad: l.l.cantidad,
      precio_lista: texto(l.lista),
      precio_cobrado: texto(l.cobrado),
      promocion: PROMOCIONES.find((p) => p.id === l.promocion)?.nombre ?? null,
      importe: vista.lineas[i].importe,
      total: vista.lineas[i].total,
    })),
    pagos: b.pagos.map((p) => ({ medio: p.medio, monto: texto(leer(p.monto)) })),
    promocion_medio: promoMedio?.nombre ?? null,
    subtotal: vista.subtotal,
    descuento_medio_pago: vista.descuento_medio_pago,
    total: vista.total,
    anulado_en: null,
    // RN-10: each line's cost is the weighted average at the moment of the sale.
    costos: lineas.map((l, i) => ({
      producto_id: l.v.producto.id,
      ventas: leer(vista.lineas[i].total),
      costo: porCantidad(centavos(Number(l.v.producto.precio) * l.v.producto.costo), l.l.cantidad),
    })),
    pagosC: b.pagos.map((p) => ({ medio: p.medio, monto: leer(p.monto) })),
  }
  VENTAS.set(venta.id, venta)
  return [201, publica(venta)]
}

const esPositivo = (monto: string) => leer(monto) > 0n

/** RN-28: a lapsed account reads and exports, but writes nothing. The real API answers this before any handler. */
const soloLectura = () => new Problema(402, 'solo-lectura', 'La cuenta está vencida: elegí un plan para volver a vender.')

const publica = ({ costos: _c, pagosC: _p, ...venta }: VentaGuardada): S['Venta'] => venta

// ---------------------------------------------------------------- the dashboard

const MESES_CON_DATOS = Object.keys(MESES)
const sumarMes = (mes: string, n: number) => {
  const [a, m] = mes.split('-').map(Number)
  const t = a * 12 + m - 1 + n
  return `${Math.floor(t / 12)}-${String((t % 12) + 1).padStart(2, '0')}`
}
const ultimoDia = (mes: string) => {
  const [a, m] = mes.split('-').map(Number)
  return `${mes}-${String(new Date(Date.UTC(a, m, 0)).getUTCDate()).padStart(2, '0')}`
}
/** The last month with published CPI: amounts "in real pesos" are in pesos of that month (RN-21). */
const BASE_IPC = MESES_CON_DATOS.filter((m) => IPC[m] !== null).at(-1)!

/** What multiplies a peso of `mes` to express it in `expresado`, and whether that is pending. */
function factor(mes: string, expresado: Expresado): { f: number; pendiente: boolean } {
  if (expresado === 'oficial' || expresado === 'blue') return { f: 1 / DOLAR[mes][expresado], pendiente: false }
  if (expresado === 'pesos') return { f: 1, pendiente: false }
  if (mes > BASE_IPC) return { f: 1, pendiente: true }
  let f = 1
  for (let m = sumarMes(mes, 1); m <= BASE_IPC; m = sumarMes(m, 1)) f *= 1 + IPC[m]! / 100
  return { f, pendiente: false }
}

/** A month in pesos of that month, with this session's sales added to the current one. */
function mesNominal(mes: string) {
  const base = MESES[mes]
  const nov = MESES['2026-11']
  const escala = base.ventas / nov.ventas
  // Each product keeps roughly its November share; a deterministic wobble keeps the months from looking copied.
  // Whole pesos, like the month's totals: the spread must not invent cents nobody charged.
  const k = MESES_CON_DATOS.indexOf(mes)
  const enteros = (pesos: number) => BigInt(Math.round(pesos)) * 100n
  const crudos = PRODUCTOS.filter((p) => p.noviembre[0] > 0).map((p, i) => {
    const w = mes === '2026-11' ? 1 : 1 + 0.12 * Math.sin(i * 1.7 + k * 2.3)
    const ventas = enteros(p.noviembre[0] * escala * w)
    return { p, ventas, costo: enteros(p.noviembre[1] * escala * w) }
  })
  // Rounded to the month's own totals, exactly.
  const ajustar = (campo: 'ventas' | 'costo', total: bigint) => {
    const suma = crudos.reduce((s, x) => s + x[campo], 0n)
    if (mes !== '2026-11') for (const x of crudos) x[campo] = dividir(x[campo] * total, suma * 100n) * 100n
    const resto = total - crudos.reduce((s, x) => s + x[campo], 0n)
    crudos.reduce((a, b) => (b.ventas > a.ventas ? b : a))[campo] += resto
  }
  ajustar('ventas', centavos(base.ventas))
  ajustar('costo', centavos(base.costo))
  const productos = new Map(crudos.map((x) => [x.p.id, { ventas: x.ventas, costo: x.costo }]))

  const totalNov = Object.values(MEDIOS_NOVIEMBRE).reduce((s, x) => s + x, 0)
  const netas = centavos(base.ventas - base.devoluciones)
  const medios = new Map<Medio, bigint>(
    Object.entries(MEDIOS_NOVIEMBRE).map(([m, x]) => [m as Medio, dividir(netas * centavos(x), centavos(totalNov) * 100n) * 100n]),
  )
  medios.set('efectivo', medios.get('efectivo')! + netas - [...medios.values()].reduce((s, x) => s + x, 0n))

  let ventas = centavos(base.ventas)
  let costo = centavos(base.costo)
  if (mes === HOY.slice(0, 7)) {
    for (const v of VENTAS.values()) {
      if (v.anulado_en || !v.costos.length) continue
      for (const c of v.costos) {
        const x = productos.get(c.producto_id) ?? { ventas: 0n, costo: 0n }
        productos.set(c.producto_id, { ventas: x.ventas + c.ventas, costo: x.costo + c.costo })
        ventas += c.ventas
        costo += c.costo
      }
      for (const p of v.pagosC) medios.set(p.medio, (medios.get(p.medio) ?? 0n) + p.monto)
    }
  }
  return { ventas, devoluciones: centavos(base.devoluciones), costo, gastos: centavos(base.gastos), productos, medios }
}

/** Cents of a month's pesos in the unit asked: as they are, or adjusted and rounded to whole units (they are estimates). */
const ajustar = (f: number) => (c: bigint) => (f === 1 ? c : BigInt(Math.round((Number(c) * f) / 100)) * 100n)

function resumen(mes: string, expresado: Expresado): S['Resumen'] {
  const n = mesNominal(mes)
  const { f } = factor(mes, expresado)
  const x = ajustar(f)
  const [ventas, devoluciones, costo, gastos] = [x(n.ventas), x(n.devoluciones), x(n.costo), x(n.gastos)]
  const ganancia = ventas - devoluciones - costo - gastos
  return {
    ventas: texto(ventas),
    devoluciones: texto(devoluciones),
    costo: texto(costo),
    gastos: texto(gastos),
    ganancia: texto(ganancia),
    margen: tanto(ganancia, ventas - devoluciones),
  }
}

function dashboard(mes: string, expresado: Expresado): S['Dashboard'] {
  if (!MESES[mes]) throw new Problema(422, 'validacion', 'No hay datos de ese mes.')
  const n = mesNominal(mes)
  const { f, pendiente } = factor(mes, expresado)
  const x = ajustar(f)
  const fila = (id: string, nombre: string, v: { ventas: bigint; costo: bigint }): S['FilaMargen'] => ({
    id,
    nombre,
    ventas: texto(x(v.ventas)),
    costo: texto(x(v.costo)),
    ganancia: texto(x(v.ventas) - x(v.costo)),
    margen: tanto(x(v.ventas) - x(v.costo), x(v.ventas)),
  })
  const productos = [...n.productos.entries()]
    .map(([pid, v]) => fila(pid, PRODUCTOS.find((p) => p.id === pid)!.nombre, v))
    .sort((a, b) => Number(leer(b.ventas) - leer(a.ventas)))
  const categorias = CATEGORIAS.map((c) => {
    const suma = { ventas: 0n, costo: 0n }
    for (const [pid, v] of n.productos) {
      if (PRODUCTOS.find((p) => p.id === pid)!.categoria_id !== c.id) continue
      suma.ventas += v.ventas
      suma.costo += v.costo
    }
    return fila(c.id, c.nombre, suma)
  })
    .filter((c) => leer(c.ventas) > 0n)
    .sort((a, b) => Number(leer(b.ventas) - leer(a.ventas)))
  const anteriorMes = sumarMes(mes, -1)
  const serie = [-5, -4, -3, -2, -1, 0]
    .map((d) => sumarMes(mes, d))
    .filter((m) => m >= PRIMER_MES && MESES[m])
    .map((m) => {
      const r = resumen(m, expresado)
      return { mes: m, ventas: r.ventas, ganancia: r.ganancia, pendiente: factor(m, expresado).pendiente }
    })
  return {
    mes,
    expresado,
    hasta: mes === HOY.slice(0, 7) ? HOY : ultimoDia(mes),
    en_curso: mes === HOY.slice(0, 7),
    ipc: { base: BASE_IPC, pendiente },
    resumen: resumen(mes, expresado),
    anterior: MESES[anteriorMes] ? resumen(anteriorMes, expresado) : null,
    serie,
    por_producto: productos,
    por_categoria: categorias,
    por_medio: [...n.medios.entries()]
      .map(([medio, monto]) => ({ medio, monto: texto(x(monto)) }))
      .sort((a, b) => Number(leer(b.monto) - leer(a.monto))),
  }
}

// ---------------------------------------------------------------- permissions

const FUNCIONES_PRO: S['Permisos']['funciones'] = ['exportar_excel', 'alertas_stock', 'ajuste_inflacion', 'importar_csv', 'actualizar_precios']

function permisos(rol: Rol, plan: PlanSimulado): S['Permisos'] {
  return {
    rol,
    sucursal_id: USUARIOS[rol].sucursal_id,
    plan: plan === 'prueba' ? null : plan === 'vencida' ? 'pro' : plan,
    estado: plan === 'prueba' ? 'en_prueba' : plan === 'vencida' ? 'vencida' : 'activa',
    // The trial is 30 days from sign-up (RN-27): still running in 'prueba', long over for the others.
    prueba_hasta: plan === 'prueba' ? '2027-01-08T03:00:00Z' : '2026-07-01T03:00:00Z',
    plan_vence_en: plan === 'prueba' ? null : plan === 'vencida' ? '2026-12-01T03:00:00Z' : '2027-01-15T03:00:00Z',
    funciones: plan === 'basico' ? [] : FUNCIONES_PRO,
    limites: { sucursales: 2, usuarios: plan === 'basico' ? 2 : 5 },
    uso: { sucursales: 2, usuarios: 2 },
  }
}

// ---------------------------------------------------------------- the router

const espera = () => new Promise((r) => setTimeout(r, 90 + Math.random() * 160))

/** The API client's fetch while there is no API. Same paths, same bodies, same errors. */
export async function fetchSimulado(entrada: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  const request = entrada instanceof Request ? entrada : new Request(entrada, init)
  await espera()
  try {
    return await responder(request)
  } catch (e) {
    if (e instanceof Problema) return problema(e)
    // A bug in the simulation is the server's fault, as it would be in the real API: never a network failure.
    console.error(e)
    return problema(new Problema(500, 'interno', 'Algo falló de nuestro lado. Probá de nuevo en un momento.'))
  }
}

async function responder(request: Request): Promise<Response> {
  const url = new URL(request.url)
  const ruta = url.pathname.replace(/^.*\/v1/, '')
  const metodo = request.method
  const sesion = quien(request)
  if (!sesion) throw new Problema(401, 'token', 'Tu sesión venció: volvé a entrar.')
  const { rol, plan } = sesion
  const yo = USUARIOS[rol]

  if (metodo === 'GET' && ruta === '/me') {
    return json({
      usuario: { id: yo.id, nombre: yo.nombre, email: yo.email },
      membresias: [{ negocio: NEGOCIO, rol, sucursal_id: yo.sucursal_id }],
    } satisfies S['Yo'])
  }

  if (request.headers.get('X-Negocio-Id') !== NEGOCIO.id) throw new Problema(403, 'sin-membresia', 'No sos parte de ese negocio.')

  if (metodo === 'GET' && ruta === '/me/permisos') return json(permisos(rol, plan))

  if (metodo === 'GET' && ruta === '/sucursales') return json(SUCURSALES.map(({ id, nombre }) => ({ id, nombre })) satisfies S['Sucursal'][])

  if (metodo === 'GET' && ruta === '/variantes') {
    const sucursal = sucursalPermitida(rol, url.searchParams.get('sucursal_id') ?? '')
    const terminos = normal(url.searchParams.get('buscar') ?? '').split(/\s+/).filter(Boolean)
    const limite = Math.min(Number(url.searchParams.get('limite') ?? 50), 200)
    const items = VARIANTES.filter((v) => {
      const texto = normal([descripcion(v), v.sku, v.codigo_barras, v.producto.nombre].join(' '))
      return terminos.every((t) => texto.includes(t))
    })
      .sort((a, b) => (terminos.length ? descripcion(a).localeCompare(descripcion(b)) : b.vendidas - a.vendidas))
      .slice(0, limite)
      .map(
        (v): S['VarianteVenta'] => ({
          id: v.id,
          producto_id: v.producto.id,
          producto: v.producto.nombre,
          valores: v.valores.map((valor, i) => ({ atributo: v.producto.atributos[i], valor })),
          categoria_id: v.producto.categoria_id,
          categoria: CATEGORIAS.find((c) => c.id === v.producto.categoria_id)!.nombre,
          unidad: v.producto.unidad,
          sku: v.sku,
          codigo_barras: v.codigo_barras,
          precio: v.producto.precio,
          stock: String(v.stock[sucursal.id] ?? 0),
        }),
      )
    return json({ items, siguiente: null })
  }

  if (metodo === 'GET' && ruta === '/promociones') {
    return json(
      PROMOCIONES.filter(vigente).map((p): S['Promocion'] => {
        const { id, nombre, tipo, desde, hasta } = p
        if (p.tipo === 'porcentaje') return { id, nombre, tipo, desde, hasta, porcentaje: p.porcentaje, producto_ids: p.producto_ids, categoria_ids: p.categoria_ids }
        if (p.tipo === 'cantidad') return { id, nombre, tipo, desde, hasta, lleva: p.lleva, paga: p.paga, producto_ids: p.producto_ids, categoria_ids: p.categoria_ids }
        return { id, nombre, tipo, desde, hasta, porcentaje: p.porcentaje, medio_pago: p.medio_pago }
      }),
    )
  }

  // The permissions guide (section 5): a read-only account gets 402 on anything but GET, HEAD or OPTIONS.
  if (plan === 'vencida' && !['GET', 'HEAD', 'OPTIONS'].includes(metodo)) throw soloLectura()

  if (metodo === 'POST' && ruta === '/ventas/vista-previa') {
    const b = await cuerpo(request)
    validarBorrador(b, false)
    return json(calcular(rol, b).vista)
  }

  if (metodo === 'POST' && ruta === '/ventas') {
    const b = await cuerpo(request)
    validarBorrador(b, true)
    const [status, venta] = registrar(rol, plan, b)
    return json(venta, status)
  }

  const venta = metodo === 'GET' && ruta.match(/^\/ventas\/([\w-]+)$/)
  if (venta) {
    const v = VENTAS.get(venta[1])
    if (!v) throw new Problema(404, 'no-existe', 'Esa venta no existe.')
    // An operation on another branch is 403 (system design, section 4); another business's sale is a plain 404.
    const propia = yo.sucursal_id
    if (propia && v.sucursal.id !== propia) throw new Problema(403, 'otra-sucursal', 'Esa venta es de otra sucursal.')
    return json(publica(v))
  }

  if (metodo === 'GET' && ruta === '/dashboard') {
    if (rol !== 'dueno') throw new Problema(403, 'rol', 'El dashboard es solo del dueño.')
    const expresado = (url.searchParams.get('expresado') ?? 'pesos') as Expresado
    if (expresado !== 'pesos' && !permisos(rol, plan).funciones.includes('ajuste_inflacion'))
      throw new Problema(402, 'funcion-no-incluida', 'La ganancia ajustada por inflación y en dólares es de Pro.')
    return json(dashboard(url.searchParams.get('mes') ?? HOY.slice(0, 7), expresado))
  }

  throw new Problema(404, 'no-existe', `No hay ${metodo} ${ruta} en la API.`)
}
