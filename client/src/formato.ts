// Amounts arrive as decimal strings ("4820000.00", ADR-0015) and are shown in Argentine style ($4.820.000, 12,7 %).
// They are formatted as text, never through a float, and never added up here: totals come from the server.

const MENOS = '−'

function partes(decimal: string) {
  const negativo = decimal.startsWith('-')
  const [entero, fraccion = ''] = (negativo ? decimal.slice(1) : decimal).split('.')
  return { negativo, entero: entero.replace(/^0+(?=\d)/, ''), fraccion }
}

const miles = (entero: string) => entero.replace(/\B(?=(\d{3})+(?!\d))/g, '.')

/** 4820000.00 → 4.820.000; cents only when there are any, or always with `centavos`. */
export function numero(decimal: string, { centavos = false, decimales = 2 } = {}): string {
  const { negativo, entero, fraccion } = partes(decimal)
  const f = fraccion.padEnd(decimales, '0').slice(0, decimales)
  const conFraccion = centavos || /[1-9]/.test(f)
  return (negativo && /[1-9]/.test(entero + f) ? MENOS : '') + miles(entero) + (conFraccion && decimales ? ',' + f : '')
}

export type Expresado = 'pesos' | 'reales' | 'oficial' | 'blue'

/** An amount in its unit: pesos ($) or dollars (US$). Adjusted amounts (sin inflación, dólares) are estimates: whole. */
export function monto(decimal: string, expresado: Expresado = 'pesos', opciones?: { centavos?: boolean }): string {
  const dolar = expresado === 'oficial' || expresado === 'blue'
  const texto = numero(expresado === 'pesos' ? decimal : redondear(decimal), opciones)
  const signo = texto.startsWith(MENOS) ? MENOS : ''
  return signo + (dolar ? 'US$' : '$') + texto.slice(signo.length)
}

/** For the dashboard: whole pesos or dollars. Cents say nothing next to a month's total. */
export const montoEntero = (decimal: string, expresado: Expresado = 'pesos') => monto(redondear(decimal), expresado)

export const pesos = (decimal: string, opciones?: { centavos?: boolean }) => monto(decimal, 'pesos', opciones)

/** Rounds a decimal string to a whole number, half away from zero, as text. */
function redondear(decimal: string): string {
  const { negativo, entero, fraccion } = partes(decimal)
  if (!fraccion || fraccion[0] < '5') return (negativo ? '-' : '') + entero
  const digitos = entero.split('').map(Number)
  let i = digitos.length - 1
  while (i >= 0 && digitos[i] === 9) digitos[i--] = 0
  if (i < 0) digitos.unshift(1)
  else digitos[i]++
  return (negativo ? '-' : '') + digitos.join('')
}

/** 12.7 → 12,7 %. */
export const porcentaje = (p: string) => numero(p, { centavos: true, decimales: 1 }) + ' %'

/** A signed change: +8,0 %, −2,1 %. */
export function variacion(p: string): string {
  const texto = porcentaje(p)
  return texto.startsWith(MENOS) ? texto : '+' + texto
}

/** 2 → 2; 1.250 → 1,25. */
export function cantidad(c: string): string {
  const { entero, fraccion } = partes(c)
  const f = fraccion.replace(/0+$/, '')
  return miles(entero) + (f ? ',' + f : '')
}

export const esCero = (decimal: string) => !/[1-9]/.test(decimal)
export const esNegativo = (decimal: string) => decimal.startsWith('-') && !esCero(decimal)

/**
 * What a person types as an amount, as the API's decimal string, or null.
 * The comma is the decimal mark; a dot before exactly three digits groups thousands ("60.000", "1.250,50").
 */
export function leerMonto(texto: string): string | null {
  let t = texto.replace(/[\s$]/g, '').replace(/^US/, '')
  if (!t) return null
  if (t.includes(',')) t = t.replace(/\./g, '').replace(',', '.')
  else if (/^[1-9]\d{0,2}(\.\d{3})+$/.test(t)) t = t.replace(/\./g, '')
  if (!/^\d{1,12}(\.\d{1,2})?$/.test(t)) return null
  return t
}

/** What a person types as a percentage: 12,5 → 12.5. */
export function leerPorcentaje(texto: string): string | null {
  const t = texto.replace(/[\s%]/g, '').replace(',', '.')
  return /^\d{1,4}(\.\d{1,2})?$/.test(t) && !esCero(t) ? t : null
}

/** What a person types as a quantity: comma or dot as the decimal mark, up to three decimals. */
export function leerCantidad(texto: string): string | null {
  const t = texto.trim().replace(',', '.')
  if (!/^\d{1,9}(\.\d{1,3})?$/.test(t) || esCero(t)) return null
  return t.replace(/^0+(?=\d)/, '')
}

/** a + b, two amounts as decimal strings, exact (in cents). Only to fill in a field: totals come from the server. */
export function sumar(a: string, b: string): string {
  const c = (x: string) => {
    const [e, f = ''] = x.replace('-', '').split('.')
    const v = BigInt(e) * 100n + BigInt((f + '00').slice(0, 2))
    return x.startsWith('-') ? -v : v
  }
  const t = c(a) + c(b)
  const abs = t < 0n ? -t : t
  return (t < 0n ? '-' : '') + (abs / 100n).toString() + '.' + (abs % 100n).toString().padStart(2, '0')
}

/** What a person types as a unit cost: like an amount, with up to four decimals (what a supplier's per-unit price needs). */
export function leerCosto(texto: string): string | null {
  const [entero, decimales = ''] = texto.replace(/[\s$]/g, '').split(',')
  const e = decimales || /^[1-9]\d{0,2}(\.\d{3})+$/.test(entero) ? entero.replace(/\./g, '') : entero
  const t = decimales ? `${e}.${decimales}` : e
  return /^\d{1,10}(\.\d{1,4})?$/.test(t) ? t : null
}

const enteroDe = (decimal: string, decimales: number) => {
  const { negativo, entero, fraccion } = partes(decimal)
  const v = BigInt(entero + fraccion.padEnd(decimales, '0').slice(0, decimales))
  return negativo ? -v : v
}

/** cantidad × costo to the cent, exact, as the server rounds each line. Only to check against the supplier's bill while typing. */
export function multiplicar(cantidad: string, costo: string): string {
  const centavos = (enteroDe(cantidad, 3) * enteroDe(costo, 4) + 50_000n) / 100_000n
  return `${centavos / 100n}.${String(centavos % 100n).padStart(2, '0')}`
}

/** a − b, two quantities, exact: what a count changes. */
export function restarCantidad(a: string, b: string): string {
  const d = enteroDe(a, 3) - enteroDe(b, 3)
  const abs = d < 0n ? -d : d
  return `${d < 0n ? '-' : ''}${abs / 1000n}.${String(abs % 1000n).padStart(3, '0')}`
}

/** a + b, two quantities, exact and as short as it gets: 0.118 + 1 → 1.118. */
export function sumarCantidad(a: string, b: string): string {
  const t = enteroDe(a, 3) + enteroDe(b, 3)
  return `${t / 1000n}.${String(t % 1000n).padStart(3, '0')}`.replace(/\.?0+$/, '')
}

/** A quantity that came in or went out: +10, −2. */
export const conSigno = (c: string) => (c.startsWith('-') ? MENOS : '+') + cantidad(c.replace('-', ''))

/** For an input, as a person would type it: 60000.50 → 60.000,50; leerMonto reads it back. */
export function paraEditar(decimal: string): string {
  const { negativo, entero, fraccion } = partes(decimal)
  const f = /[1-9]/.test(fraccion) ? ',' + fraccion.padEnd(2, '0').slice(0, 2) : ''
  return (negativo ? '-' : '') + miles(entero) + f
}

const MESES = ['enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio', 'julio', 'agosto', 'septiembre', 'octubre', 'noviembre', 'diciembre']

/** 2026-11 → noviembre (or noviembre de 2025 when `anio`). */
export function nombreMes(mes: string, { anio = false } = {}): string {
  const [a, m] = mes.split('-')
  return MESES[Number(m) - 1] + (anio ? ' de ' + a : '')
}

export const mayuscula = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

/** 2026-11 → nov. */
export const mesCorto = (mes: string) => nombreMes(mes).slice(0, 3)

/** The month after or before, as YYYY-MM. */
export function sumarMes(mes: string, n: number): string {
  const [a, m] = mes.split('-').map(Number)
  const total = a * 12 + (m - 1) + n
  return `${Math.floor(total / 12)}-${String((total % 12) + 1).padStart(2, '0')}`
}

/** A date-only string (2026-12-21) as "21 de diciembre". */
export function fechaLarga(fecha: string): string {
  const [, m, d] = fecha.split('-')
  return `${Number(d)} de ${MESES[Number(m) - 1]}`
}

/** An instant in the business's time zone: 14/11/2026 17:42. */
export function fechaHora(instante: string, zona: string): string {
  const f = new Intl.DateTimeFormat('es-AR', {
    timeZone: zona,
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).formatToParts(new Date(instante))
  const p = (t: string) => f.find((x) => x.type === t)?.value ?? ''
  return `${p('day')}/${p('month')}/${p('year')} ${p('hour')}:${p('minute')}`
}

/** The day of an instant in the business's time zone, as 2026-12-21. */
export const fechaISO = (instante: string | number, zona: string) => new Intl.DateTimeFormat('en-CA', { timeZone: zona }).format(new Date(instante))

export const MEDIOS = {
  efectivo: 'Efectivo',
  debito: 'Débito',
  credito: 'Crédito',
  transferencia: 'Transferencia',
  mercado_pago: 'Mercado Pago',
  otro: 'Otro',
} as const

export type Medio = keyof typeof MEDIOS

export const ROLES = { dueno: 'Dueño', encargado: 'Encargado', empleado: 'Empleado' } as const
export const UNIDADES = { unidad: 'Unidad', kg: 'Kilo', litro: 'Litro', metro: 'Metro' } as const
export const PLANES = { basico: 'Básico', pro: 'Pro', avanzado: 'Avanzado' } as const

/** UUID v7 (ADR-0009): the client names what it creates, so a retry never duplicates it (ADR-0015). */
export function uuidv7(): string {
  const b = crypto.getRandomValues(new Uint8Array(16))
  let ms = Date.now()
  for (let i = 5; i >= 0; i--) {
    b[i] = ms % 256
    ms = Math.floor(ms / 256)
  }
  b[6] = (b[6] & 0x0f) | 0x70
  b[8] = (b[8] & 0x3f) | 0x80
  const h = [...b].map((x) => x.toString(16).padStart(2, '0')).join('')
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`
}
