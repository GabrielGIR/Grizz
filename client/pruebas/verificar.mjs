// Checks of the app in a real browser, against the real API: what each role sees and does, on a desktop and a phone.
//
// It needs the local API running with the demo business loaded (docs/guias/desarrollo-local.md), and it writes to it:
// it sells, buys and invites. Load the demo again for a clean start.
//
//   npm run build && npm run verificar            API at http://localhost:8080
//   API_LOCAL=http://localhost:9000 npm run verificar
//   APP=http://localhost:5174 npm run verificar   the one npm run dev is serving
//   npm run verificar -- vender importar          only those
//
// Screenshots go to pruebas/capturas/ (ignored by git). Exit code 1 if any check fails.
// First time on a machine: npx playwright install chromium

import { spawn } from 'node:child_process'
import { mkdirSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright'

const RAIZ = join(dirname(fileURLToPath(import.meta.url)), '..')
const CAPTURAS = join(RAIZ, 'pruebas', 'capturas')
const API = process.env.API_LOCAL ?? 'http://localhost:8080'
// With APP, an app already being served; without it, this script serves dist/.
const PUERTO = 4317
const BASE = process.env.APP ?? `http://localhost:${PUERTO}`
mkdirSync(CAPTURAS, { recursive: true })

const PERSONAS = { marta: ['marta@lacurva.test', 'Marta Ríos'], nahuel: ['nahuel@lacurva.test', 'Nahuel Paz'], luz: ['luz@lacurva.test', 'Luz Vega'] }

const resultados = []
const espera = (ms) => new Promise((r) => setTimeout(r, ms))
const sinEspacios = (s) => s.replace(/\s+/g, ' ').trim()

/** A signed-in browser of one person, on its own storage, that remembers every error it runs into. */
async function abrir(browser, prueba, persona, { ancho = 1280, alto = 900, oscuro = false } = {}) {
  const ctx = await browser.newContext({ viewport: { width: ancho, height: alto }, colorScheme: oscuro ? 'dark' : 'light', acceptDownloads: true, permissions: ['clipboard-write', 'clipboard-read'] })
  const page = await ctx.newPage()
  page.__prueba = prueba
  page.setDefaultTimeout(8000)
  const errores = []
  page.on('pageerror', (e) => errores.push(String(e)))
  page.on('console', (m) => m.type() === 'error' && !m.text().startsWith('Failed to load resource') && errores.push(m.text()))
  page.on('response', (r) => r.status() >= 400 && errores.push(`${r.status()} ${r.request().method()} ${new URL(r.url()).pathname}`))
  if (persona) {
    const [email, nombre] = PERSONAS[persona] ?? persona
    const r = await fetch(API + '/local/token', { method: 'POST', body: JSON.stringify({ email, nombre }) })
    const { token } = await r.json()
    await ctx.addInitScript((t) => localStorage.setItem('grizz-token-local', t), token)
  }
  const ok = (nombre, cumple, detalle = '') => resultados.push({ prueba, nombre, cumple: !!cumple, detalle: sinEspacios(String(detalle)) })
  return {
    ctx,
    page,
    ok,
    errores,
    ir: (ruta) => page.goto(BASE + ruta),
    titulo: (t) => page.getByRole('heading', { name: t }).first().waitFor(),
    boton: (t, exacto = true) => page.getByRole('button', { name: t, exact: exacto }),
    // A label over a <select> also carries the text of its options: by role, only its name counts.
    lista: (t) => page.getByRole('combobox', { name: t, exact: true }),
    campo: (t) => page.getByLabel(t, { exact: true }),
    texto: (sel) => page.locator(sel).first().innerText().then(sinEspacios),
    captura: async (nombre) => {
      await page.waitForLoadState('networkidle')
      await page.screenshot({ path: join(CAPTURAS, `${nombre}.png`), fullPage: true })
    },
    /** Neither the page nor a table goes past the screen: what is cut off is not seen. */
    entra: async (que) => {
      const cortadas = await page.evaluate(() => [...document.querySelectorAll('.desplazable')].filter((d) => d.scrollWidth > d.clientWidth + 1).length)
      ok(`${que}: ninguna tabla queda cortada`, cortadas === 0)
      ok(`${que}: no desborda a lo ancho`, (await page.evaluate(() => document.documentElement.scrollWidth)) <= ancho)
    },
    /** Closes, and checks that nothing failed besides what the test provoked on purpose. */
    cerrar: async (...aProposito) => {
      const otros = errores.filter((e) => !aProposito.some((a) => e.startsWith(a)))
      ok('sin errores inesperados', otros.length === 0, otros.join(' | '))
      await ctx.close()
    },
  }
}

const numero = (texto) => Number(texto.replace(/[^\d,−-]/g, '').replace('−', '-').replace(',', '.'))

/** Puts a product on the ticket, as a scanner does. */
async function escanear(v, codigo) {
  const antes = await v.page.locator('.linea').count()
  const buscar = v.page.getByRole('searchbox', { name: 'Producto' })
  await buscar.pressSequentially(codigo, { delay: 5 })
  await buscar.press('Enter')
  await v.page.locator('.linea').nth(antes).waitFor()
}

/** Pays with one method the whole ticket and charges it. Returns the receipt number. */
async function cobrar(v, medio = 'Efectivo') {
  await v.boton(medio).click()
  const boton = v.page.locator('.btn-cobrar[aria-disabled="false"]')
  await boton.waitFor()
  await boton.click()
  await v.page.getByRole('heading', { name: /Cobraste/ }).waitFor()
  return (await v.texto('.hecha')).match(/\d{4}-\d{8}/)?.[0]
}

const pruebas = {
  async entrar(browser) {
    const v = await abrir(browser, 'entrar')
    await v.ir('/')
    await v.titulo('Cuánto ganás de verdad')
    await v.captura('entrar')
    await v.campo('Email').fill('marta@lacurva.test')
    await v.campo('Nombre').fill('Marta Ríos')
    await v.boton('Entrar').click()
    await v.page.getByText(/^Ganancia de/).first().waitFor()
    v.ok('la dueña entra al mes en curso', true)
    await v.boton('Salir').click()
    await v.titulo('Cuánto ganás de verdad')
    v.ok('al salir vuelve a la entrada', true)
    await v.cerrar()
  },

  async negocioNuevo(browser) {
    const v = await abrir(browser, 'negocioNuevo', [`nueva-${Date.now()}@lacurva.test`, 'Persona Nueva'])
    await v.ir('/')
    await v.campo('Nombre del negocio').fill('Ferretería Sur')
    await v.captura('crear-negocio')
    await v.boton('Crear negocio').click()
    await v.page.locator('.secciones').waitFor()
    await v.page.waitForLoadState('networkidle')
    await v.captura('negocio-nuevo')
    v.ok('el negocio recién creado abre', (await v.texto('.lateral')).includes('Ferretería Sur'))

    await v.ir('/productos/nuevo')
    await v.campo('Nombre').fill('Taladro 650 W')
    await v.boton('Agregar una categoría').click()
    const dialogo = v.page.getByRole('dialog')
    await dialogo.getByLabel(/categoría|Nombre/i).first().fill('Herramientas')
    await dialogo.getByRole('button', { name: 'Agregar' }).click()
    await dialogo.getByText('Herramientas').waitFor()
    await v.page.keyboard.press('Escape')
    await v.lista('Categoría').selectOption({ label: 'Herramientas' })
    await v.campo('Precio').fill('90.000')
    await v.boton('Crear el producto').click()
    await v.titulo('Taladro 650 W')
    v.ok('crea su primera categoría y su primer producto', true)
    await v.captura('producto-nuevo')

    await v.ir('/compras/nueva')
    await v.campo('Agregar un producto').fill('taladro')
    await v.page.getByRole('button', { name: /Taladro 650 W/ }).click()
    await v.campo('Cantidad de Taladro 650 W').fill('4')
    await v.campo('Costo de Taladro 650 W').fill('50.000')
    await v.boton('Registrar la compra').click()
    await v.titulo(/^Compra 0001-/)
    v.ok('registra una compra por $200.000', (await v.texto('.totales .total')).includes('$200.000'), await v.texto('.totales .total'))

    await v.ir('/vender')
    await v.page.getByRole('button', { name: /Taladro 650 W/ }).click()
    const comprobante = await cobrar(v)
    v.ok('su primera venta es la 0001-00000001', comprobante === '0001-00000001', comprobante)

    await v.ir('/')
    await v.page.locator('.cifra').waitFor()
    v.ok('gana $40.000: vendió a $90.000 lo que costó $50.000', (await v.texto('.cifra')) === '$40.000', await v.texto('.cifra'))
    await v.captura('primer-mes')
    await v.cerrar()
  },

  async dashboard(browser) {
    const v = await abrir(browser, 'dashboard', 'marta')
    await v.ir('/')
    await v.page.locator('.cifra').waitFor()
    const [ventas, devoluciones, costo, gastos] = (await v.page.locator('.kpi-valor').allInnerTexts()).map(numero)
    const ganancia = numero(await v.texto('.cifra'))
    v.ok('ventas − devoluciones − costo − gastos = ganancia (a $2, por el redondeo de cada una)', Math.abs(ventas - devoluciones - costo - gastos - ganancia) <= 2, `${ventas} − ${devoluciones} − ${costo} − ${gastos} ≠ ${ganancia}`)
    v.ok('los montos van en pesos enteros', !/\$[\d.]+,\d\d/.test(await v.texto('main')))
    await v.captura('dashboard')

    await v.page.locator('.columna').first().hover()
    v.ok('el gráfico de meses muestra un tooltip', (await v.page.locator('.columnas .tooltip').count()) === 1)
    await v.boton('Mes anterior').click()
    await v.page.waitForURL(/mes=/)
    await v.page.locator('.tablero:not([data-actualizando]) .cifra-detalle', { hasText: 'frente a' }).waitFor()
    v.ok('un mes cerrado se compara con el anterior', true)
    const pesos = await v.texto('.cifra')
    await v.boton('Dólar blue').click()
    await v.page.locator('.cifra', { hasText: 'US$' }).waitFor()
    v.ok('en dólares muestra US$ enteros', /^US\$[\d.]+$/.test(await v.texto('.cifra')), await v.texto('.cifra'))
    await v.captura('dashboard-blue')
    await v.boton('Sin inflación').click()
    await v.page.locator('.cifra-etiqueta', { hasText: 'en pesos de' }).waitFor()
    v.ok('la unidad y el mes quedan en la dirección', /mes=.*en=reales|en=reales.*mes=/.test(v.page.url()), v.page.url())
    await v.boton('Pesos').click()
    await v.page.locator('.cifra', { hasText: pesos }).waitFor()
    await v.ir('/?mes=2019-01')
    await v.boton('Probar de nuevo').click()
    await v.page.locator('.cifra').waitFor()
    v.ok('un mes sin datos lo dice, y vuelve al mes en curso', !v.page.url().includes('mes='))
    await v.cerrar('422 GET /v1/dashboard')
  },

  async vender(browser) {
    const v = await abrir(browser, 'vender', 'luz')
    await v.ir('/')
    await v.page.waitForURL(/\/vender$/)
    v.ok('la empleada arranca en Vender, en su sucursal', (await v.texto('.pagina-cabeza')).includes('Centro'))
    const menu = await v.texto('.secciones')
    v.ok('su menú no tiene Inicio, Compras, Gastos, Equipo ni Plan', !/Inicio|Compras|Gastos|Equipo|plan/.test(menu), menu)

    await escanear(v, 'ACE-4T')
    await escanear(v, 'CAM-18')
    v.ok('un lector rápido agrega cada producto y limpia el buscador', (await v.page.getByRole('searchbox').inputValue()) === '')
    v.ok('la empleada no puede cambiar el precio', (await v.boton('Cambiar').count()) === 0)
    await v.boton('Uno más').first().click()
    await espera(500)
    const lineas = v.page.locator('.linea')
    const importes = (await v.page.locator('.linea-total').allInnerTexts()).map(numero)
    const total = numero(await v.texto('.totales .total dd'))
    v.ok('el total es la suma de las líneas', importes.length === 2 && importes[0] + importes[1] === total, `${importes} ≠ ${total}`)

    await v.boton('Débito').click()
    const pagos = v.page.locator('.pagos-lista input')
    await v.page.locator('.btn-cobrar[aria-disabled="false"]').waitFor()
    v.ok('el primer pago se completa con el total', numero(await pagos.first().inputValue()) === total, await pagos.first().inputValue())
    await pagos.first().fill('10.000')
    await v.boton('Mercado Pago').click()
    await v.page.locator('.btn-cobrar[aria-disabled="false"]').waitFor()
    v.ok('el segundo, con lo que falta', numero(await pagos.nth(1).inputValue()) === total - 10000, await pagos.nth(1).inputValue())
    await v.captura('vender')

    await lineas.nth(1).locator('.cantidad input').fill('500')
    await lineas.nth(1).getByText(/No alcanza/).waitFor()
    v.ok('avisa cuando no alcanza el stock y no deja cobrar', (await v.page.locator('.btn-cobrar').getAttribute('aria-disabled')) === 'true')
    await lineas.nth(1).locator('.cantidad input').fill('1,5')
    await v.page.getByText(/unidades enteras/).waitFor()
    await lineas.nth(1).locator('.cantidad input').fill('1')
    const boton = v.page.locator('.btn-cobrar[aria-disabled="false"]')
    await boton.waitFor()
    await boton.click()
    await v.page.getByRole('heading', { name: /Cobraste/ }).waitFor()
    await v.captura('vender-hecha')
    await v.page.getByRole('link', { name: 'Ver el comprobante' }).click()
    await v.page.locator('.comprobante').waitFor()
    v.ok('el comprobante dice que no es una factura', /Documento no válido como factura/i.test(await v.texto('.comprobante')))
    await v.captura('comprobante-a4')
    await v.boton('Ticket 80 mm').click()
    await v.page.emulateMedia({ media: 'print' })
    v.ok('al imprimir se ve solo el comprobante', !(await v.page.locator('.lateral').isVisible()))
    const pdf = await v.page.pdf({ path: join(CAPTURAS, 'ticket.pdf'), preferCSSPageSize: true })
    const [, puntos] = pdf.toString('latin1').match(/\/MediaBox \[0 0 ([\d.]+)/) ?? []
    v.ok('el PDF del ticket mide 80 mm de ancho', Math.abs((puntos / 72) * 25.4 - 80) < 1, `${puntos} puntos`)
    await v.page.emulateMedia({ media: 'screen' })
    v.ok('el comprobante no muestra costos', !/costo/i.test(await v.texto('main')))

    await v.ir('/gastos')
    v.ok('una sección de otro rol dice que no es para ella', /no es para tu rol/.test(await v.texto('.estado-titulo')))
    await v.ir('/no/existe')
    v.ok('una dirección que no existe lo dice, dentro del marco', (await v.texto('.estado-titulo')) === 'Esta página no existe.' && (await v.page.locator('.secciones').isVisible()))
    await v.cerrar()
  },

  async promociones(browser) {
    const v = await abrir(browser, 'promociones', 'marta')
    await v.ir('/vender')
    await escanear(v, 'BUJ-C7')
    const linea = v.page.locator('.linea').first()
    await linea.locator('.linea-total', { hasText: '$' }).waitFor()
    const uno = numero(await linea.locator('.linea-total').innerText())
    await linea.locator('.cantidad input').fill('4')
    await linea.locator('select').selectOption({ label: 'Bujías 4x3' })
    await v.page.locator('.totales:not([data-calculando])').waitFor()
    await espera(500)
    v.ok('lleva 4, paga 3', numero(await v.texto('.totales .total dd')) === uno * 3, await v.texto('.totales'))
    await linea.locator('.cantidad input').fill('3')
    await v.page.locator('.motivo', { hasText: 'Faltan unidades' }).waitFor()
    v.ok('con 3 avisa que no se completa y no deja cobrar', (await v.page.locator('.btn-cobrar').getAttribute('aria-disabled')) === 'true')
    await linea.locator('select').selectOption({ index: 0 })
    await v.boton('Efectivo').click()
    await v.page.locator('.btn-cobrar[aria-disabled="false"]').waitFor()
    await v.page.locator('.promo-medio select').selectOption({ label: '10 % en efectivo' })
    await v.page.getByText(/de más/).waitFor()
    v.ok('10 % pagando todo en efectivo', numero(await v.texto('.totales .total dd')) === uno * 3 * 0.9, await v.texto('.totales'))

    await v.boton('Cambiar').click()
    const precio = v.page.locator('.precio-manual input')
    await precio.fill('abc')
    await v.page.getByText(/Revisá/).waitFor()
    await precio.fill('5000')
    await v.page.locator('.linea', { hasText: '$15.000' }).waitFor()
    v.ok('la dueña puede poner un precio a mano', true)
    await v.captura('vender-promocion')

    await v.ir('/promociones')
    await v.boton('Crear una promoción').click()
    await v.captura('promocion-nueva')
    await v.cerrar()
  },

  async devolver(browser) {
    const v = await abrir(browser, 'devolver', 'marta')
    await v.ir('/vender')
    await escanear(v, 'LAM-H4')
    await v.boton('Uno más').click()
    await espera(400)
    await cobrar(v)
    await v.page.getByRole('link', { name: 'Ver el comprobante' }).click()
    await v.page.getByRole('link', { name: /← Venta/ }).click()
    await v.boton('Registrar una devolución').click()
    const dialogo = v.page.getByRole('dialog')
    await dialogo.getByLabel('Lámpara H4').fill('1')
    await v.captura('devolucion')
    await dialogo.getByRole('button', { name: 'Registrar la devolución' }).click()
    await v.page.getByText('Devolvió 1').waitFor()
    v.ok('la devolución queda en la venta', true)
    await v.captura('venta-con-devolucion')

    await v.ir('/vender')
    await escanear(v, 'LAM-H4')
    await cobrar(v)
    await v.page.getByRole('link', { name: 'Ver el comprobante' }).click()
    await v.page.getByRole('link', { name: /← Venta/ }).click()
    await v.boton('Anular').click()
    await v.page.getByRole('dialog').getByRole('textbox').fill('Me equivoqué de producto')
    await v.page.getByRole('dialog').getByRole('button', { name: 'Anular la venta' }).click()
    await v.page.getByText(/Me equivoqué de producto/).waitFor()
    v.ok('la venta anulada muestra el motivo y ya no se puede devolver', (await v.boton('Registrar una devolución').count()) === 0)
    await v.captura('venta-anulada')
    await v.cerrar()
  },

  async stock(browser) {
    const v = await abrir(browser, 'stock', 'nahuel')
    await v.ir('/stock')
    await v.page.getByRole('link', { name: 'Candado de disco' }).click()
    await v.page.locator('.tabla tbody tr').first().waitFor()
    await v.captura('movimientos')
    v.ok('el encargado no ve el costo promedio', !/Costo promedio/.test(await v.texto('main')))
    const habia = numero(await v.page.locator('.tabla tbody tr').first().locator('td').last().innerText())
    await v.boton('Ajustar el stock').click()
    const dialogo = v.page.getByRole('dialog')
    await dialogo.getByLabel('Qué pasó').selectOption({ index: 0 })
    await v.captura('ajuste')
    await dialogo.getByLabel(/^Cuántos/).fill('1')
    await dialogo.getByRole('button', { name: 'Ajustar', exact: true }).click()
    await dialogo.waitFor({ state: 'detached' })
    await v.page.waitForLoadState('networkidle')
    const quedo = numero(await v.page.locator('.tabla tbody tr').first().locator('td').last().innerText())
    v.ok('el ajuste cambia el stock', quedo !== habia, `${habia} → ${quedo}`)

    await v.ir('/stock/transferencias')
    await v.boton('Mandar a otra sucursal').click()
    const mandar = v.page.getByRole('dialog')
    await mandar.getByLabel('Agregar un producto').fill('espejos')
    await mandar.getByRole('button', { name: /Espejos universales/ }).click()
    await mandar.getByLabel(/^Cantidad de/).fill('999')
    await mandar.getByText(/Solo hay/).waitFor()
    await mandar.getByLabel(/^Cantidad de/).fill('1')
    await v.captura('transferencia')
    await mandar.getByRole('button', { name: 'Transferir' }).click()
    await v.page.locator('.tabla tbody tr', { hasText: '1 × Espejos universales' }).waitFor()
    v.ok('manda mercadería a la otra sucursal', true)
    await v.ir('/stock/ajustes')
    await v.page.locator('.tabla tbody tr').first().waitFor()
    await v.captura('ajustes')
    await v.cerrar()
  },

  async precios(browser) {
    const v = await abrir(browser, 'precios', 'marta')
    await v.ir('/productos/precios')
    await v.campo('Aumentar un %').fill('10')
    await v.lista('Categoría').selectOption({ label: 'Accesorios' })
    await v.boton('Ver cómo quedan').click()
    await v.page.locator('.tabla tbody tr').first().waitFor()
    await v.captura('aumento')
    const filas = await v.page.locator('.tabla tbody tr').count()
    await v.page.locator('.tabla tbody input[type=checkbox]').first().uncheck()
    await v.boton(/^(Aplicar|Cambiar|Aumentar)/, false).last().click()
    await v.page.getByText(new RegExp(`${filas - 1} precios`)).first().waitFor()
    v.ok('aplica el aumento a los elegidos', true)
    await v.captura('aumento-hecho')
    await v.ir('/productos/precios')
    await v.page.getByLabel('Por la ganancia que quiero en cada uno').check()
    await v.campo('Ganancia sobre el precio, en %').fill('45')
    await v.boton('Ver cómo quedan').click()
    await v.page.locator('.tabla tbody tr').first().waitFor()
    await v.captura('precios-por-margen')
    await v.cerrar()
  },

  async importar(browser) {
    const v = await abrir(browser, 'importar', 'marta')
    await v.ir('/productos/importar')
    const cabeza = 'categoria,producto,descripcion,unidad,atributo1,valor1,atributo2,valor2,sku,codigo_barras,precio,costo,cantidad'
    const subir = (csv) => v.campo('Tu planilla').setInputFiles({ name: 'productos.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) })
    await subir(`${cabeza}\nCascos,Casco con error,,unidad,Talle,M,,,,,abc,1000,2\n`)
    await v.page.locator('.tabla tbody tr').first().waitFor()
    v.ok('una planilla con errores los muestra por fila y no deja importar', (await v.boton('Importar').count()) === 0)
    await v.captura('importar-errores')
    const sello = Date.now().toString().slice(-6)
    await subir(`${cabeza}\nCascos,Casco cross ${sello},,unidad,Talle,M,,,X${sello}M,,120000,70000,2\nCascos,Casco cross ${sello},,unidad,Talle,L,,,X${sello}L,,120000,70000,3\n`)
    await v.boton('Importar').waitFor()
    await v.captura('importar-revisada')
    await v.boton('Importar').click()
    await v.page.getByRole('link', { name: 'Ver los productos' }).click()
    await v.campo('Buscar').fill(sello)
    await v.page.getByRole('link', { name: `Casco cross ${sello}` }).click()
    await v.titulo(`Casco cross ${sello}`)
    v.ok('importa el producto con sus dos talles', (await v.page.locator('.tabla tbody tr').count()) === 2)
    await v.captura('producto')
    await v.cerrar()
  },

  async equipo(browser) {
    const v = await abrir(browser, 'equipo', 'marta')
    await v.ir('/equipo')
    await v.boton('Invitar a alguien').click()
    await v.captura('invitar')
    await v.boton('Crear el link').click()
    const enlace = await v.campo('Link de invitación').inputValue()
    v.ok('el código va después del #, que no llega a ningún servidor', enlace.includes('/invitacion#'), enlace)
    const nueva = [`invitada-${Date.now()}@lacurva.test`, 'Ana Sosa']
    const w = await abrir(browser, 'equipo', nueva)
    await w.page.goto(enlace)
    await w.captura('invitacion')
    await w.boton('Aceptar la invitación').click()
    await w.page.waitForURL(/\/vender$/)
    w.ok('la invitada acepta y queda en el mostrador', true)
    await v.page.reload()
    await v.page.getByText('Ana Sosa').waitFor()
    await v.page.locator('tr', { hasText: 'Ana Sosa' }).getByRole('button', { name: 'Dar de baja' }).click()
    await v.page.getByRole('dialog').getByRole('button', { name: 'Dar de baja' }).click()
    await v.page.getByRole('dialog').waitFor({ state: 'detached' })
    v.ok('la dada de baja sale de la lista', (await v.page.locator('tr', { hasText: 'Ana Sosa' }).count()) === 0)
    await w.page.reload()
    await w.page.getByText('Creá tu negocio').or(w.page.getByLabel('Nombre del negocio')).first().waitFor()
    v.ok('dada de baja, deja de entrar en el momento', true)
    await w.cerrar()
    await v.cerrar()
  },

  async cuenta(browser) {
    const v = await abrir(browser, 'cuenta', 'marta')
    await v.ir('/negocio')
    const bajar = async (boton, archivo) => {
      const [descarga] = await Promise.all([v.page.waitForEvent('download'), v.boton(boton).click()])
      v.ok(`${boton}: baja ${archivo}`, descarga.suggestedFilename().endsWith(archivo), descarga.suggestedFilename())
    }
    await bajar('Descargar todo', '.zip')
    await bajar('Descargar el Excel', '.xlsx')
    await v.boton('Cambiar de plan').click()
    await v.captura('planes')
    await v.page.keyboard.press('Escape')
    await v.ir('/gastos')
    await v.boton('Cargar un gasto').click()
    const dialogo = v.page.getByRole('dialog')
    await dialogo.getByLabel('Categoría').selectOption({ index: 1 })
    await dialogo.getByLabel('Monto en pesos').fill('12.345,50')
    await dialogo.getByLabel('Detalle').fill('Prueba de gasto')
    await v.captura('gasto-nuevo')
    await dialogo.getByRole('button', { name: 'Cargar', exact: true }).click()
    const fila = v.page.locator('tr', { hasText: 'Prueba de gasto' }).first()
    await fila.waitFor()
    v.ok('el gasto queda con sus centavos', (await fila.innerText()).includes('$12.345,50'), await fila.innerText())
    await v.cerrar()
  },

  async celular(browser) {
    const v = await abrir(browser, 'celular', 'marta', { ancho: 390, alto: 844, oscuro: true })
    for (const ruta of ['/', '/vender', '/ventas', '/productos', '/productos/nuevo', '/productos/precios', '/productos/importar', '/stock', '/stock/ajustes', '/stock/transferencias', '/compras', '/compras/nueva', '/promociones', '/gastos', '/equipo', '/negocio']) {
      await v.ir(ruta)
      await v.page.locator('h1').first().waitFor()
      await v.page.waitForLoadState('networkidle')
      await v.entra(ruta)
      await v.captura('celular' + (ruta === '/' ? '-inicio' : ruta.replaceAll('/', '-')))
    }
    for (const lista of ['/ventas', '/compras', '/productos', '/stock']) {
      await v.ir(lista)
      await v.page.locator('tbody th a').first().click()
      await v.page.waitForLoadState('networkidle')
      await v.entra(`el detalle de ${lista}`)
      await v.captura(`celular${lista.replaceAll('/', '-')}-detalle`)
    }
    await v.ir('/vender')
    await v.boton('Menú').click()
    await v.captura('celular-menu')
    await v.page.getByRole('link', { name: 'Ventas', exact: true }).click()
    await v.page.waitForURL(/\/ventas$/)
    await v.page.locator('#navegacion').waitFor({ state: 'hidden' })
    await v.page.goBack()
    await v.titulo('Vender')
    v.ok('el menú se cierra al navegar, y no se abre al volver', !(await v.page.locator('#navegacion').isVisible()))
    await v.cerrar()
  },
}

async function servidor() {
  if (process.env.APP) return null
  const vite = spawn(join(RAIZ, 'node_modules', '.bin', 'vite'), ['preview', '--port', String(PUERTO), '--strictPort'], { cwd: RAIZ, stdio: ['ignore', 'ignore', 'inherit'], env: { ...process.env, API_LOCAL: API } })
  for (let i = 0; i < 50; i++) {
    if (await fetch(BASE).then((r) => r.ok, () => false)) return vite
    await espera(200)
  }
  vite.kill()
  throw new Error(`La app no respondió en ${BASE}. ¿Corriste npm run build?`)
}

if (!(await fetch(API + '/healthz').then((r) => r.ok, () => false))) {
  console.error(`La API no responde en ${API}. Levantala y cargá la demo: docs/guias/desarrollo-local.md`)
  process.exit(1)
}
const pedidas = process.argv.slice(2)
const elegidas = Object.entries(pruebas).filter(([nombre]) => pedidas.length === 0 || pedidas.includes(nombre))
const vite = await servidor()
const browser = await chromium.launch()
// Four at a time: each one has its own browser context.
const cola = [...elegidas]
await Promise.all(
  Array.from({ length: 4 }, async () => {
    for (let p = cola.shift(); p; p = cola.shift()) {
      const [nombre, prueba] = p
      try {
        await prueba(browser)
      } catch (e) {
        resultados.push({ prueba: nombre, nombre: 'terminó con un error', cumple: false, detalle: String(e).split('\n').slice(0, 4).join(' ') })
        for (const c of browser.contexts()) for (const pg of c.pages()) if (pg.__prueba === nombre) await pg.screenshot({ path: join(CAPTURAS, `falla-${nombre}.png`) }).catch(() => {})
      }
    }
  }),
)
await browser.close()
vite?.kill()

for (const r of resultados) console.log(`${r.cumple ? 'OK   ' : 'FALLA'} ${r.prueba}: ${r.nombre}${r.cumple || !r.detalle ? '' : ' — ' + r.detalle}`)
const fallas = resultados.filter((r) => !r.cumple).length
console.log(`\n${resultados.length - fallas} de ${resultados.length} verificaciones bien. Capturas en client/pruebas/capturas/.`)
process.exit(fallas ? 1 : 0)
