// Sample numbers shown in the landing's interface fragments must add up.
import assert from "node:assert/strict"
const pct = (x) => Math.round(x * 1000) / 10

// Compra: 5 u. a $48.400 + 10 u. a $52.000 -> costo promedio
const avg = (5 * 48400 + 10 * 52000) / 15
assert.equal(avg, 50800)

// Venta: casco 1 x 92.000 + aceite 2 x 9.800, pagada con efectivo + Mercado Pago
const venta = 92000 + 2 * 9800
assert.equal(venta, 111600)
assert.equal(60000 + 51600, venta)

// Cierre de noviembre, margen por producto
const productos = [
  ["Casco integral Talle M", 14, 92000, 50800],
  ["Cubierta 90/90-18", 22, 41000, 26500],
  ["Aceite 4T 1 L", 120, 9800, 7600],
  ["Kit de arrastre CB190", 9, 118000, 104500],
]
const filas = productos.map(([n, q, p, c]) => ({ n, ventas: q * p, costo: q * c }))
filas.push({ n: "Otros 38 productos", ventas: 392000, costo: 268500 })
const ventas = filas.reduce((s, f) => s + f.ventas, 0)
const costo = filas.reduce((s, f) => s + f.costo, 0)
const gastos = { Alquiler: 420000, Sueldos: 260000, Servicios: 52400, Comisiones: 60000 }
const totalGastos = Object.values(gastos).reduce((a, b) => a + b, 0)
assert.equal(ventas, 4820000)
assert.equal(costo, 3415200)
assert.equal(totalGastos, 792400)
assert.equal(ventas - costo - totalGastos, 612400)
assert.equal(pct(612400 / 4820000), 12.7)
const margenes = filas.map(f => [f.n, f.ventas, f.costo, pct((f.ventas - f.costo) / f.ventas)])
assert.deepEqual(margenes.map(m => m[3]), [44.8, 35.4, 22.4, 11.4, 31.5])
// Cierre: aumento del 10 % en cascos, stock del casco al 30/11 (15 tras la compra, 14 vendidos), noviembre en dólares
assert.deepEqual([92000, 118000, 64000].map((n) => Math.round(n * 1.1)), [101200, 129800, 70400])
assert.equal(15 - productos[0][1], 1)
assert.deepEqual([ventas, 612400].flatMap((n) => [Math.round(n / 1650), Math.round(n / 1700)]), [2921, 2835, 371, 360])
console.log("ok", JSON.stringify(margenes))
