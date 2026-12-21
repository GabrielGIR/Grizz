// The simulated business: a motorcycle parts shop with two branches, the same example as the landing.
// November is the landing's month to the peso: $4.820.000 sold, $612.400 of profit, 12,7 % of sales.
// Every name here is invented.

/** Fixed, readable ids in the shape of a UUID v7. */
export const id = (n: number) => `0193f2a0-0000-7000-8000-${n.toString(16).padStart(12, '0')}`

/** The simulation's "today": the data runs from June to this day, in the business's time zone. */
export const HOY = '2026-12-21'
export const ZONA = 'America/Argentina/Buenos_Aires'
export const PRIMER_MES = '2026-06'

export const NEGOCIO = { id: id(1), nombre: 'Repuestos La Curva', zona_horaria: ZONA }

export const SUCURSALES = [
  { id: id(11), nombre: 'Centro', punto: '0001', ultimo: 318 },
  { id: id(12), nombre: 'Norte', punto: '0002', ultimo: 141 },
]

export type Rol = 'dueno' | 'encargado' | 'empleado'

export const USUARIOS: Record<Rol, { id: string; nombre: string; email: string; sucursal_id: string | null }> = {
  dueno: { id: id(21), nombre: 'Laura Méndez', email: 'laura@ejemplo.com', sucursal_id: null },
  encargado: { id: id(22), nombre: 'Diego Ríos', email: 'diego@ejemplo.com', sucursal_id: id(11) },
  empleado: { id: id(23), nombre: 'Sofía Paz', email: 'sofia@ejemplo.com', sucursal_id: id(12) },
}

export const CATEGORIAS = [
  { id: id(31), nombre: 'Cascos' },
  { id: id(32), nombre: 'Cubiertas y cámaras' },
  { id: id(33), nombre: 'Lubricantes' },
  { id: id(34), nombre: 'Transmisión' },
  { id: id(35), nombre: 'Frenos y encendido' },
  { id: id(36), nombre: 'Accesorios' },
]
const cat = (nombre: string) => CATEGORIAS.find((c) => c.nombre === nombre)!.id

type Unidad = 'unidad' | 'kg' | 'litro' | 'metro'

export type Producto = {
  id: string
  nombre: string
  categoria_id: string
  unidad: Unidad
  atributos: string[]
  precio: string
  /** Weighted average cost, as a fraction of the price. */
  costo: number
  /** One entry per variant: its values, stock in Centro and Norte, and its minimum. */
  variantes: { valores: string[]; centro: number; norte: number; minimo?: number }[]
  /** Sold in November, in pesos and cost (the dashboard's anchor). */
  noviembre: [number, number]
}

// The four the landing names, then the rest of the shop. November's sales and cost add up to the landing's totals.
export const PRODUCTOS: Producto[] = [
  {
    id: id(101),
    nombre: 'Casco integral',
    categoria_id: cat('Cascos'),
    unidad: 'unidad',
    atributos: ['Talle', 'Color'],
    precio: '92000.00',
    costo: 0.552,
    variantes: [
      { valores: ['S', 'Negro'], centro: 2, norte: 1 },
      { valores: ['M', 'Negro'], centro: 1, norte: 3, minimo: 3 },
      { valores: ['M', 'Blanco'], centro: 2, norte: 0 },
      { valores: ['L', 'Negro'], centro: 4, norte: 2 },
      { valores: ['XL', 'Negro'], centro: 0, norte: 1 },
    ],
    noviembre: [1288000, 711200],
  },
  {
    id: id(102),
    nombre: 'Cubierta 90/90-18',
    categoria_id: cat('Cubiertas y cámaras'),
    unidad: 'unidad',
    atributos: [],
    precio: '45100.00',
    costo: 0.646,
    variantes: [{ valores: [], centro: 2, norte: 4, minimo: 6 }],
    noviembre: [902000, 583000],
  },
  {
    id: id(103),
    nombre: 'Aceite 4T 1 L',
    categoria_id: cat('Lubricantes'),
    unidad: 'unidad',
    atributos: [],
    precio: '9800.00',
    costo: 0.776,
    variantes: [{ valores: [], centro: 9, norte: 31, minimo: 24 }],
    noviembre: [1176000, 912000],
  },
  {
    id: id(104),
    nombre: 'Kit de arrastre CB190',
    categoria_id: cat('Transmisión'),
    unidad: 'unidad',
    atributos: [],
    precio: '59000.00',
    costo: 0.886,
    variantes: [{ valores: [], centro: 5, norte: 3 }],
    noviembre: [1062000, 940500],
  },
  {
    id: id(105),
    nombre: 'Casco rebatible',
    categoria_id: cat('Cascos'),
    unidad: 'unidad',
    atributos: ['Talle'],
    precio: '118000.00',
    costo: 0.6,
    variantes: [
      { valores: ['M'], centro: 1, norte: 0 },
      { valores: ['L'], centro: 2, norte: 1 },
    ],
    noviembre: [0, 0],
  },
  {
    id: id(106),
    nombre: 'Casco jet',
    categoria_id: cat('Cascos'),
    unidad: 'unidad',
    atributos: ['Talle'],
    precio: '64000.00',
    costo: 0.6,
    variantes: [
      { valores: ['S'], centro: 3, norte: 2 },
      { valores: ['M'], centro: 2, norte: 2 },
    ],
    noviembre: [0, 0],
  },
  { id: id(107), nombre: 'Cubierta 110/90-17', categoria_id: cat('Cubiertas y cámaras'), unidad: 'unidad', atributos: [], precio: '58000.00', costo: 0.68, variantes: [{ valores: [], centro: 3, norte: 2 }], noviembre: [58000, 39400] },
  { id: id(108), nombre: 'Cámara 18"', categoria_id: cat('Cubiertas y cámaras'), unidad: 'unidad', atributos: [], precio: '7500.00', costo: 0.62, variantes: [{ valores: [], centro: 14, norte: 8 }], noviembre: [45000, 27900] },
  { id: id(109), nombre: 'Aceite 4T 4 L', categoria_id: cat('Lubricantes'), unidad: 'unidad', atributos: [], precio: '34500.00', costo: 0.74, variantes: [{ valores: [], centro: 6, norte: 4 }], noviembre: [69000, 51100] },
  { id: id(110), nombre: 'Cadena 428', categoria_id: cat('Transmisión'), unidad: 'unidad', atributos: [], precio: '21000.00', costo: 0.7, variantes: [{ valores: [], centro: 7, norte: 5 }], noviembre: [42000, 29400] },
  { id: id(111), nombre: 'Pastillas de freno', categoria_id: cat('Frenos y encendido'), unidad: 'unidad', atributos: [], precio: '8900.00', costo: 0.66, variantes: [{ valores: [], centro: 12, norte: 9 }], noviembre: [35600, 23500] },
  { id: id(112), nombre: 'Bujía CR7HSA', categoria_id: cat('Frenos y encendido'), unidad: 'unidad', atributos: [], precio: '4200.00', costo: 0.64, variantes: [{ valores: [], centro: 30, norte: 18 }], noviembre: [29400, 18800] },
  { id: id(113), nombre: 'Batería 12 V 5 Ah', categoria_id: cat('Frenos y encendido'), unidad: 'unidad', atributos: [], precio: '38000.00', costo: 0.72, variantes: [{ valores: [], centro: 2, norte: 1 }], noviembre: [38000, 27400] },
  { id: id(114), nombre: 'Guantes de cuero', categoria_id: cat('Accesorios'), unidad: 'unidad', atributos: ['Talle'], precio: '14500.00', costo: 0.58, variantes: [{ valores: ['M'], centro: 4, norte: 3 }, { valores: ['L'], centro: 5, norte: 2 }], noviembre: [29000, 16800] },
  { id: id(115), nombre: 'Candado de disco', categoria_id: cat('Accesorios'), unidad: 'unidad', atributos: [], precio: '16800.00', costo: 0.6, variantes: [{ valores: [], centro: 6, norte: 4 }], noviembre: [16800, 10100] },
  { id: id(116), nombre: 'Funda cubre moto', categoria_id: cat('Accesorios'), unidad: 'unidad', atributos: [], precio: '19900.00', costo: 0.62, variantes: [{ valores: [], centro: 3, norte: 3 }], noviembre: [19900, 12300] },
  { id: id(117), nombre: 'Espejo retrovisor', categoria_id: cat('Accesorios'), unidad: 'unidad', atributos: [], precio: '5600.00', costo: 0.59, variantes: [{ valores: [], centro: 10, norte: 6 }], noviembre: [9300, 11800] },
]

/** Every variant, with its sku, barcode and per-branch stock (mutable: a sale takes from it). */
export const VARIANTES = PRODUCTOS.flatMap((p, pi) =>
  p.variantes.map((v, vi) => {
    const codigo = p.nombre
      .normalize('NFD')
      .replace(/[^A-Za-z0-9 ]/g, '')
      .split(' ')
      .filter(Boolean)
      .map((w) => w.slice(0, 3).toUpperCase())
      .slice(0, 3)
      .join('-')
    return {
      id: id(1000 + pi * 10 + vi),
      producto: p,
      valores: v.valores,
      sku: [codigo, ...v.valores.map((x) => x.slice(0, 3).toUpperCase())].join('-'),
      codigo_barras: '779' + String(4100000000 + pi * 100 + vi).padStart(10, '0'),
      stock: { [SUCURSALES[0].id]: v.centro, [SUCURSALES[1].id]: v.norte } as Record<string, number>,
      minimo: v.minimo ?? 0,
      vendidas: 30 - pi,
    }
  }),
)

export type Variante = (typeof VARIANTES)[number]

// RN-06: a SKU names one variant of the business. A product whose name would repeat another's code fails here, not on screen.
{
  const repetido = VARIANTES.find((v, i) => VARIANTES.findIndex((w) => w.sku === v.sku) !== i)
  if (repetido) throw new Error(`SKU repetido en los datos simulados: ${repetido.sku}`)
}

export const PROMOCIONES = [
  {
    id: id(201),
    nombre: '10 % en cascos',
    tipo: 'porcentaje' as const,
    porcentaje: '10.0',
    categoria_ids: [cat('Cascos')],
    producto_ids: [] as string[],
    desde: '2026-12-01T03:00:00Z',
    hasta: '2027-01-01T03:00:00Z',
  },
  {
    id: id(202),
    nombre: 'Aceite 4T: llevá 3, pagá 2',
    tipo: 'cantidad' as const,
    lleva: 3,
    paga: 2,
    categoria_ids: [] as string[],
    producto_ids: [id(103)],
    desde: '2026-12-01T03:00:00Z',
    hasta: '2027-01-01T03:00:00Z',
  },
  {
    id: id(203),
    nombre: '5 % pagando en efectivo',
    tipo: 'medio_pago' as const,
    porcentaje: '5.0',
    medio_pago: 'efectivo' as const,
    desde: '2026-06-01T03:00:00Z',
    hasta: '2027-06-01T03:00:00Z',
  },
]

export type Promocion = (typeof PROMOCIONES)[number]

/** Each month in pesos of that month: sales, refunds, cost of what was sold, expenses. December runs to HOY. */
export const MESES: Record<string, { ventas: number; devoluciones: number; costo: number; gastos: number }> = {
  '2026-06': { ventas: 3712000, devoluciones: 18400, costo: 2655900, gastos: 702000 },
  '2026-07': { ventas: 3958000, devoluciones: 0, costo: 2810000, gastos: 731500 },
  '2026-08': { ventas: 4016500, devoluciones: 25000, costo: 2869000, gastos: 745000 },
  '2026-09': { ventas: 4288000, devoluciones: 12600, costo: 3050000, gastos: 760800 },
  '2026-10': { ventas: 4463000, devoluciones: 0, costo: 3165000, gastos: 778000 },
  '2026-11': { ventas: 4820000, devoluciones: 0, costo: 3415200, gastos: 792400 },
  '2026-12': { ventas: 3611300, devoluciones: 41000, costo: 2562000, gastos: 598000 },
}

/** INDEC's national CPI, monthly change in %. December is not published yet (RN-21). */
export const IPC: Record<string, number | null> = {
  '2026-06': 2.3,
  '2026-07': 2.5,
  '2026-08': 2.4,
  '2026-09': 2.6,
  '2026-10': 2.8,
  '2026-11': 2.96,
  '2026-12': null,
}

/** The month's average selling rate, official and blue (RN-22 converts each day; the simulation, each month). */
export const DOLAR: Record<string, { oficial: number; blue: number }> = {
  '2026-06': { oficial: 1495, blue: 1540 },
  '2026-07': { oficial: 1520, blue: 1565 },
  '2026-08': { oficial: 1550, blue: 1600 },
  '2026-09': { oficial: 1585, blue: 1640 },
  '2026-10': { oficial: 1615, blue: 1670 },
  '2026-11': { oficial: 1650, blue: 1700 },
  '2026-12': { oficial: 1690, blue: 1745 },
}

/** November's sales by payment method; other months keep the same shares. */
export const MEDIOS_NOVIEMBRE: Record<string, number> = {
  efectivo: 1450000,
  mercado_pago: 1180000,
  debito: 980000,
  credito: 610000,
  transferencia: 520000,
  otro: 80000,
}
