// Browser checks of the app against the simulated API (ADR-0024): every role, every plan state, desktop and phone.
// Usage: npm run verificar (builds, serves dist/ with vite preview and runs these checks in Chromium).
// Screenshots go to pruebas/capturas/ (ignored by git). Exit code 1 if any check fails.
//
// First time on a machine: npx playwright install chromium

import { spawn } from 'node:child_process'
import { mkdirSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright'

const RAIZ = join(dirname(fileURLToPath(import.meta.url)), '..')
const CAPTURAS = join(RAIZ, 'pruebas', 'capturas')
const PUERTO = Number(process.env.PUERTO ?? 4317)
const BASE = `http://localhost:${PUERTO}`
mkdirSync(CAPTURAS, { recursive: true })

const resultados = []
const ok = (nombre, cumple, detalle = '') => resultados.push({ nombre, cumple: !!cumple, detalle })
const captura = (page, nombre, opciones = {}) => page.screenshot({ path: join(CAPTURAS, nombre + '.png'), ...opciones })
const espera = (ms) => new Promise((r) => setTimeout(r, ms))

/** A fresh browser context: its own storage, so its own simulated API (the simulation lives in the page's memory). */
async function abrir(browser, sesion, { ancho = 1440, alto = 900, oscuro = false } = {}) {
  const ctx = await browser.newContext({ viewport: { width: ancho, height: alto }, deviceScaleFactor: 1, colorScheme: oscuro ? 'dark' : 'light' })
  if (sesion) await ctx.addInitScript((s) => localStorage.setItem('grizz-sim', JSON.stringify(s)), sesion)
  const page = await ctx.newPage()
  const errores = []
  page.on('console', (m) => m.type() === 'error' && errores.push(m.text()))
  page.on('pageerror', (e) => errores.push(String(e)))
  return { ctx, page, errores }
}

async function servidor() {
  const vite = spawn(join(RAIZ, 'node_modules', '.bin', 'vite'), ['preview', '--port', String(PUERTO), '--strictPort'], { cwd: RAIZ, stdio: 'pipe' })
  for (let i = 0; i < 50; i++) {
    try {
      if ((await fetch(BASE)).ok) return vite
    } catch {
      // Not up yet.
    }
    await espera(200)
  }
  vite.kill()
  throw new Error(`vite preview no respondió en ${BASE}. ¿Corriste npm run build?`)
}

async function entrar(browser) {
  const { ctx, page, errores } = await abrir(browser, null)
  await page.goto(BASE + '/')
  await page.getByRole('heading', { name: /Entrá a Repuestos La Curva/ }).waitFor()
  await captura(page, '01-entrar', { fullPage: true })
  await page.getByRole('button', { name: /Laura Méndez/ }).click()
  await page.getByText(/Ganancia de diciembre/).waitFor()
  ok('la dueña entra al dashboard del mes en curso (diciembre)', true)
  await captura(page, '02-dashboard-diciembre', { fullPage: true })
  ok('entrar: sin errores de consola', errores.length === 0, errores.join(' | '))
  await ctx.close()
}

async function dashboard(browser) {
  const { ctx, page, errores } = await abrir(browser, { rol: 'dueno', plan: 'pro' })
  await page.goto(BASE + '/?mes=2026-11')
  await page.getByText(/Ganancia de noviembre/).waitFor()
  const cifra = await page.locator('.cifra').innerText()
  ok('ganancia de noviembre: $612.400', cifra === '$612.400', cifra)
  const detalle = await page.locator('.cifra-detalle').innerText()
  ok('margen de noviembre: 12,7 %', detalle.includes('12,7 %'), detalle)
  const kpis = await page.locator('.kpis').innerText()
  ok('ventas de noviembre: $4.820.000; costo $3.415.200; gastos $792.400', ['$4.820.000', '$3.415.200', '$792.400'].every((x) => kpis.includes(x)), kpis.replace(/\n/g, ' / '))
  await captura(page, '03-dashboard-noviembre', { fullPage: true })

  await page.locator('.columna').first().hover()
  const tip = await page.locator('.columnas .tooltip').innerText().catch(() => '')
  ok('el gráfico de meses muestra un tooltip al pasar el mouse', tip.length > 0, tip.replace(/\n/g, ' / '))
  await page.locator('.segmento').first().focus()
  const tip2 = await page.locator('.segmentos .tooltip').innerText().catch(() => '')
  ok('la barra segmentada muestra un tooltip al enfocarla con el teclado', tip2.length > 0, tip2.replace(/\n/g, ' / '))

  await page.getByRole('button', { name: 'Sin inflación' }).click()
  await espera(700)
  const real = await page.locator('.cifra').innerText()
  const nota = await page.locator('.cifra-principal .nota').innerText().catch(() => '')
  ok('sin inflación: noviembre es la base del IPC, misma cifra y nota', real === cifra && /noviembre/.test(nota), `${real} — ${nota}`)
  const octubre = (await page.locator('.columna').nth(4).getAttribute('aria-label')) ?? ''
  ok('sin inflación: octubre queda en pesos de noviembre (cambia)', /oct/.test(octubre) && !octubre.includes('$335.700'), octubre)
  ok('la unidad queda en la dirección (en=reales)', page.url().includes('en=reales'), page.url())
  await page.getByRole('button', { name: 'Dólar blue' }).click()
  await espera(700)
  const blue = await page.locator('.cifra').innerText()
  ok('dólar blue: montos en US$ enteros', /^US\$[\d.]+$/.test(blue), blue)
  await captura(page, '04-dashboard-blue')

  await page.getByRole('button', { name: 'Mes anterior' }).click()
  await page.getByText(/Ganancia de octubre/).waitFor()
  ok('el botón de mes anterior lleva a octubre', true)

  await page.goto(BASE + '/?mes=2026-10')
  await page.getByText(/Ganancia de octubre/).waitFor()
  await page.getByRole('button', { name: /Ver los \d+ productos/ }).click()
  const octubreTexto = await page.locator('main').innerText()
  const conCentavos = octubreTexto.match(/\$[\d.]+,\d\d/g) ?? []
  ok('octubre: los montos del dashboard van en pesos enteros, sin centavos inventados', conCentavos.length === 0, conCentavos.join(', '))

  await page.goto(BASE + '/?en=reales')
  await page.getByText(/Ganancia de diciembre/).waitFor()
  const etiqueta = await page.locator('#t-ganancia').innerText()
  ok('sin inflación, diciembre (sin IPC) dice "en pesos de diciembre"', etiqueta.includes('en pesos de diciembre'), etiqueta)

  await page.goto(BASE + '/?mes=2026-11')
  await page.getByText(/Ganancia de noviembre/).waitFor()
  await page.getByRole('button', { name: /Ver los \d+ productos/ }).click()
  const etiquetas = await page.locator('.etiqueta').allInnerTexts()
  ok('el espejo retrovisor figura "Se vende a pérdida"', etiquetas.includes('Se vende a pérdida'), etiquetas.join(', '))

  await page.goto(BASE + '/?mes=2027-05')
  await page.getByText(/No hay datos de ese mes/).waitFor()
  await page.getByRole('button', { name: 'Probar de nuevo' }).click()
  await page.getByText(/Ganancia de diciembre/).waitFor()
  ok('un mes sin datos muestra el error y "Probar de nuevo" vuelve al mes en curso', !page.url().includes('mes='), page.url())
  ok('dashboard: sin errores de consola salvo el 422 pedido a propósito', errores.filter((e) => !e.includes('422')).length === 0, errores.join(' | '))
  await ctx.close()
}

async function basico(browser) {
  const { ctx, page } = await abrir(browser, { rol: 'dueno', plan: 'basico' })
  await page.goto(BASE + '/?en=blue')
  await page.getByText(/Ganancia de diciembre/).waitFor()
  const cifra = await page.locator('.cifra').innerText()
  ok('plan básico: ignora en=blue y muestra pesos', cifra.startsWith('$'), cifra)
  ok('plan básico: "Dólar blue" deshabilitado', await page.getByRole('button', { name: 'Dólar blue' }).isDisabled())
  await ctx.close()
}

async function venta(browser) {
  const { ctx, page, errores } = await abrir(browser, { rol: 'dueno', plan: 'prueba' })
  await page.goto(BASE + '/vender')
  const buscar = page.getByRole('searchbox', { name: 'Producto' })
  await buscar.fill('casco integral')
  await page.getByRole('button', { name: /Casco integral · M · Negro/ }).click()
  // A barcode scanner types the code and Enter.
  await buscar.fill('7794100000200')
  await espera(400)
  await buscar.press('Enter')
  await page.locator('.linea').nth(1).waitFor()
  ok('el código de barras + Enter agrega el producto (Aceite 4T 1 L)', (await page.locator('.linea').nth(1).innerText()).includes('Aceite 4T 1 L'))
  await page.getByRole('button', { name: 'Uno más' }).nth(1).click()
  await page.getByRole('button', { name: 'Uno más' }).nth(1).click()
  await espera(600)

  // A real scanner: 5 ms between keys and Enter at once, for the spark plug, which is not among the most sold.
  await buscar.pressSequentially('7794100001100', { delay: 5 })
  await buscar.press('Enter')
  await page.locator('.linea').nth(2).waitFor({ timeout: 3000 }).catch(() => {})
  const tercera = (await page.locator('.linea').nth(2).innerText().catch(() => '')) || ''
  ok('un lector rápido (Enter antes de que termine la búsqueda) agrega la Bujía', tercera.includes('Bujía'), tercera.split('\n')[0])
  ok('después de agregarla, el buscador queda vacío', (await buscar.inputValue()) === '', await buscar.inputValue())
  if (tercera.includes('Bujía')) await page.getByRole('button', { name: /Quitar Bujía/ }).click()
  await espera(600)
  const promoCasco = page.locator('.linea').first().locator('select')
  ok('el casco ofrece la promoción "10 % en cascos"', (await promoCasco.locator('option').allInnerTexts()).includes('10 % en cascos'))
  await promoCasco.selectOption({ label: '10 % en cascos' })
  await espera(600)
  await page.locator('.linea').nth(1).locator('select').selectOption({ label: 'Aceite 4T: llevá 3, pagá 2' })
  await espera(700)
  const total = await page.locator('.totales .total dd').innerText()
  ok('total con promociones: $82.800 + $19.600 = $102.400', total === '$102.400', total)

  await page.getByRole('button', { name: 'Efectivo' }).click()
  await espera(300)
  const efectivo = page.locator('.pagos-lista input').first()
  ok('el primer pago se completa con el total', (await efectivo.inputValue()) === '102.400', await efectivo.inputValue())
  await efectivo.fill('60.000')
  await page.getByRole('button', { name: 'Mercado Pago' }).click()
  await espera(800)
  const mp = page.locator('.pagos-lista input').nth(1)
  ok('el segundo pago se completa con lo que falta, aun tocándolo enseguida', (await mp.inputValue()) === '42.400', await mp.inputValue())
  await espera(500)
  await captura(page, '05-vender-lista', { fullPage: true })
  const cobrar = page.locator('.btn-cobrar')
  ok('Cobrar habilitado cuando los pagos suman el total', (await cobrar.getAttribute('aria-disabled')) === 'false', await cobrar.innerText())
  await cobrar.click()
  await page.getByRole('heading', { name: /Cobraste/ }).waitFor()
  const hecha = await page.locator('.hecha').innerText()
  ok('la venta queda registrada como 0001-00000319', hecha.includes('0001-00000319'), hecha.replace(/\n/g, ' / '))
  await captura(page, '06-vender-hecha')

  await page.getByRole('link', { name: 'Ver el comprobante' }).click()
  await page.locator('.comprobante').waitFor()
  const comprobante = await page.locator('.comprobante').innerText()
  ok('el comprobante lleva la leyenda "Documento no válido como factura"', /Documento no válido como factura/i.test(comprobante))
  ok('el título de la página propone el nombre del PDF', (await page.title()) === 'Comprobante 0001-00000319', await page.title())
  await captura(page, '07-comprobante-a4', { fullPage: true })
  await page.getByRole('button', { name: 'Ticket 80 mm' }).click()
  await espera(200)
  await page.locator('.comprobante').screenshot({ path: join(CAPTURAS, '08-comprobante-ticket.png') })
  await page.emulateMedia({ media: 'print' })
  ok('al imprimir se ve solo el comprobante', !(await page.locator('.lateral').isVisible()))
  const pdf = await page.pdf({ path: join(CAPTURAS, '09-ticket.pdf'), preferCSSPageSize: true })
  ok('se genera el PDF del ticket', pdf.length > 1000, `${pdf.length} bytes`)
  ok('venta: sin errores de consola', errores.length === 0, errores.join(' | '))
  await ctx.close()
}

async function encargado(browser) {
  const { ctx, page } = await abrir(browser, { rol: 'encargado', plan: 'pro' })
  await page.goto(BASE + '/')
  await page.waitForURL(/\/vender$/)
  ok('el encargado arranca en Vender (no ve el dashboard)', true)
  const menu = await page.locator('.secciones').innerText()
  ok('menú del encargado sin Inicio, Gastos, Equipo ni Plan', !/Inicio|Gastos|Equipo|Plan/.test(menu), menu.replace(/\n/g, ', '))
  await page.getByRole('searchbox', { name: 'Producto' }).fill('cubierta 90')
  await page.getByRole('button', { name: /Cubierta 90\/90-18/ }).click()
  await espera(500)
  await page.getByRole('button', { name: 'Efectivo' }).click()
  await espera(600)
  await page.locator('.promo-medio select').selectOption({ label: '5 % pagando en efectivo' })
  await espera(700)
  const totales = await page.locator('.totales').innerText()
  ok('5 % pagando en efectivo: $45.100 → $42.845', totales.includes('$42.845'), totales.replace(/\n/g, ' / '))
  const motivo = await page.locator('.motivo').innerText().catch(() => '')
  ok('avisa que los pagos suman de más', /de más/.test(motivo), motivo)
  await page.locator('.pagos-lista input').fill('42845')
  await espera(700)
  ok('Cobrar habilitado con la promoción por medio de pago', (await page.locator('.btn-cobrar').getAttribute('aria-disabled')) === 'false')
  await page.getByRole('button', { name: 'Cambiar' }).click()
  const precio = page.locator('.precio-manual input')
  await precio.fill('40000')
  await espera(700)
  ok('el encargado puede poner un precio manual', (await page.locator('.linea').first().innerText()).includes('$40.000'))
  await precio.fill('abc')
  await espera(400)
  ok('un precio mal escrito bloquea el cobro', /Revisá/.test(await page.locator('.motivo').innerText()))
  await captura(page, '10-encargado', { fullPage: true })
  await page.getByRole('button', { name: 'Precio de lista' }).click()
  await page.locator('.cantidad input').fill('1,5')
  await espera(500)
  const lineaDecimal = await page.locator('.linea').first().innerText()
  ok('una cantidad decimal en un producto por unidad se marca, sin quedar "Calculando…"', /unidades enteras/.test(lineaDecimal) && /Revisá/.test(await page.locator('.motivo').innerText()), lineaDecimal.replace(/\s+/g, ' '))

  await page.goto(BASE + '/gastos')
  await page.locator('.estado-titulo').waitFor()
  ok('una sección de otro rol, abierta por dirección, dice que no es para su rol', /no es para tu rol/.test(await page.locator('.estado-titulo').innerText()))
  await page.goto(BASE + '/a/b')
  await page.locator('.estado-titulo').waitFor()
  ok('una dirección que no existe dice "Esta página no existe." dentro del marco', (await page.locator('.estado-titulo').innerText()) === 'Esta página no existe.' && (await page.locator('.secciones').isVisible()))
  await ctx.close()
}

async function empleada(browser) {
  const { ctx, page, errores } = await abrir(browser, { rol: 'empleado', plan: 'pro' })
  await page.goto(BASE + '/')
  await page.waitForURL(/\/vender$/)
  ok('la empleada vende en su sucursal (Norte)', (await page.locator('.pagina-cabeza .nota').innerText()).includes('Norte'))
  await page.getByRole('searchbox', { name: 'Producto' }).fill('casco integral')
  await espera(600)
  ok('sin stock en Norte: el resultado está deshabilitado', await page.getByRole('button', { name: /Casco integral · M · Blanco/ }).isDisabled())
  await page.getByRole('button', { name: /Casco integral · S · Negro/ }).click()
  await espera(600)
  ok('la empleada no puede cambiar el precio', (await page.getByRole('button', { name: 'Cambiar' }).count()) === 0)
  await page.locator('.cantidad input').fill('3')
  await espera(700)
  const linea = await page.locator('.linea').innerText()
  ok('avisa cuando la cantidad supera el stock ("queda 1")', /No alcanza: queda 1/.test(linea), linea.replace(/\s+/g, ' '))
  await captura(page, '11-empleada-sin-stock', { fullPage: true })
  await page.goto(BASE + '/ventas/0193f2a0-0000-7000-8000-000000001389')
  await page.getByText(/Esa venta es de otra sucursal/).waitFor()
  ok('no ve comprobantes de otra sucursal (403)', true)
  ok('empleada: sin errores de consola salvo el 403 pedido a propósito', errores.filter((e) => !e.includes('403')).length === 0, errores.join(' | '))
  await ctx.close()
}

async function vencida(browser) {
  const { ctx, page } = await abrir(browser, { rol: 'dueno', plan: 'vencida' })
  await page.goto(BASE + '/vender')
  await page.locator('.estado-titulo').waitFor()
  ok('plan vencido: aviso arriba', /venció/.test(await page.locator('.aviso').innerText()))
  ok('plan vencido: Vender muestra la cuenta en solo lectura, sin mostrador', /solo lectura/.test(await page.locator('.estado-titulo').innerText()) && (await page.getByRole('searchbox').count()) === 0)
  await captura(page, '12-vencida')
  await page.goto(BASE + '/?mes=2026-11')
  await page.getByText(/Ganancia de noviembre/).waitFor()
  ok('plan vencido: el dashboard se sigue viendo', (await page.locator('.cifra').innerText()) === '$612.400')
  await ctx.close()
}

async function celular(browser) {
  const { ctx, page, errores } = await abrir(browser, { rol: 'dueno', plan: 'pro' }, { ancho: 390, alto: 844, oscuro: true })
  await page.goto(BASE + '/?mes=2026-11')
  await page.getByText(/Ganancia de noviembre/).waitFor()
  await captura(page, '13-celular-oscuro', { fullPage: true })
  ok('celular: el dashboard no desborda a lo ancho', (await page.evaluate(() => document.documentElement.scrollWidth)) <= 390)
  await page.getByRole('button', { name: 'Menú' }).click()
  await page.getByRole('link', { name: 'Vender' }).click()
  await page.waitForURL(/\/vender$/)
  await espera(300)
  ok('celular: el menú se cierra al navegar', !(await page.locator('#navegacion').isVisible()))
  ok('celular: Vender no desborda a lo ancho', (await page.evaluate(() => document.documentElement.scrollWidth)) <= 390)
  await captura(page, '14-celular-vender', { fullPage: true })
  ok('celular: sin errores de consola', errores.length === 0, errores.join(' | '))
  await ctx.close()
}

const vite = await servidor()
const browser = await chromium.launch()
try {
  for (const prueba of [entrar, dashboard, basico, venta, encargado, empleada, vencida, celular]) {
    try {
      await prueba(browser)
    } catch (e) {
      ok(`${prueba.name}: terminó con un error`, false, String(e).split('\n')[0])
    }
  }
} finally {
  await browser.close()
  vite.kill()
}

for (const r of resultados) console.log(`${r.cumple ? 'OK  ' : 'FALLA'} ${r.nombre}${r.detalle && !r.cumple ? ' — ' + r.detalle : ''}`)
const fallas = resultados.filter((r) => !r.cumple).length
console.log(`\n${resultados.length - fallas} de ${resultados.length} verificaciones bien. Capturas en pruebas/capturas/.`)
process.exit(fallas ? 1 : 0)
