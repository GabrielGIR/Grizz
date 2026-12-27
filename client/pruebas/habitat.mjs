// The drawing of the month is a chart: the area of each part has to be its share. Needs nothing running.
//
//   node pruebas/habitat.mjs

import assert from 'node:assert/strict'
import { area, GRIZZLY, masa, POLAR, reparto } from '../src/componentes/habitat.ts'

const meses = {
  'el de la demo': ['9260606.00', '3293473.00', '2808336.00'],
  'sin gastos cargados': ['50000', '0', '40000'],
  'gana muchísimo': ['5', '5', '90'],
  'gana casi nada': ['700', '295', '5'],
  'solo ganancia': ['0', '0', '100'],
  pérdida: ['800', '400', '-200'],
  'sin ventas, con gastos': ['0', '400', '-400'],
  vacío: ['0', '0', '0'],
}
for (const [mes, [costo, gastos, ganancia]] of Object.entries(meses))
  for (const [oso, silueta] of Object.entries({ POLAR, GRIZZLY })) {
    const r = reparto({ costo, gastos, ganancia })
    const m = masa(silueta, r)
    const partes = { ganancia: area(m.arriba), gastos: area(m.gastos), costo: area(m.costo) }
    const total = partes.ganancia + partes.gastos + partes.costo || 1
    for (const k of Object.keys(partes)) assert.ok(Math.abs(partes[k] / total - r[k]) < 0.002, `${mes}, ${oso}: ${k} ocupa ${partes[k] / total} y es ${r[k]}`)
    assert.ok(m.fondo <= 380 && m.alto <= 1, `${mes}, ${oso}: entra en la pantalla`)
  }
console.log('OK: el dibujo reparte el área como las ventas.')
