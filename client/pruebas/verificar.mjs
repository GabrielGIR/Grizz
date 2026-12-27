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

/** A UUID v7, as the app makes them. */
const uuidv7 = () => {
  const b = crypto.getRandomValues(new Uint8Array(16))
  const t = BigInt(Date.now())
  for (let i = 0; i < 6; i++) b[i] = Number((t >> BigInt(40 - 8 * i)) & 0xffn)
  b[6] = (b[6] & 0x0f) | 0x70
  b[8] = (b[8] & 0x3f) | 0x80
  const h = Buffer.from(b).toString('hex')
  return [h.slice(0, 8), h.slice(8, 12), h.slice(12, 16), h.slice(16, 20), h.slice(20)].join('-')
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

/** The API as one of those people, for what someone else does meanwhile. */
async function comoOtra(persona, sucursal = 'Centro') {
  const [email, nombre] = PERSONAS[persona]
  const { token } = await (await fetch(API + '/local/token', { method: 'POST', body: JSON.stringify({ email, nombre }) })).json()
  let negocio
  const pedir = async (metodo, ruta, body) => {
    const r = await fetch(API + ruta, { method: metodo, headers: { Authorization: 'Bearer ' + token, ...(negocio && { 'X-Negocio-Id': negocio }), 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) })
    if (!r.ok) throw new Error(`${r.status} ${metodo} ${ruta}: ${await r.text()}`)
    return r.json()
  }
  negocio = (await pedir('GET', '/v1/me')).membresias[0].negocio.id
  const donde = (await pedir('GET', '/v1/sucursales')).find((s) => s.nombre === sucursal).id
  const buscar = async (codigo) => (await pedir('GET', `/v1/variantes?sucursal_id=${donde}&buscar=${codigo}`))[0]
  /** A product of its own, with stock in that branch: the cases run at once, and another one could be moving a shared one. */
  const producto = async (nombre) => {
    const sku = `${nombre.slice(0, 3).toUpperCase()}-${Date.now()}`
    const categoria = (await pedir('GET', '/v1/categorias')).find((c) => c.nombre !== 'Accesorios') // "precios" raises those
    const { variantes } = await pedir('POST', '/v1/productos', { nombre, categoria_id: categoria.id, unidad: 'unidad', atributos: [], variantes: [{ valores: [], sku, precio: '1500' }] })
    await pedir('POST', '/v1/compras', { id: uuidv7(), sucursal_id: donde, lineas: [{ variante_id: variantes[0].id, cantidad: '20', costo_unitario: '900' }] })
    return sku
  }
  return { pedir, donde, buscar, producto, stock: async (codigo) => Number((await buscar(codigo)).stock) }
}

/** The browser stops hearing the API's answers to this, though the API does receive and do it. */
const perderRespuestas = (v, ruta, cuantas) => {
  let quedan = cuantas
  return v.page.route('**' + ruta, async (r) => {
    if (r.request().method() !== 'POST' || quedan-- <= 0) return r.fallback()
    await r.fetch()
    await r.abort('connectionreset')
  })
}

const activo = (v) => v.page.evaluate(() => document.activeElement?.getAttribute('aria-label') || document.activeElement?.id || document.activeElement?.textContent || '')
const listoParaCobrar = (v) => v.page.locator('.btn-cobrar[aria-disabled="false"]').waitFor()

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
    await v.page.locator('.cuenta-boton').click()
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
    v.ok('el negocio recién creado abre', (await v.page.locator('.cuenta').textContent()).includes('Ferretería Sur'))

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
    const [gastos, costo, ventas, devoluciones = 0] = (await v.page.locator('.kpi-valor').allInnerTexts()).map(numero)
    const ganancia = numero(await v.texto('.cifra'))
    v.ok('ventas − devoluciones − costo − gastos = ganancia (a $2, por el redondeo de cada una)', Math.abs(ventas - devoluciones - costo - gastos - ganancia) <= 2, `${ventas} − ${devoluciones} − ${costo} − ${gastos} ≠ ${ganancia}`)
    v.ok('los montos van en pesos enteros', !/\$[\d.]+,\d\d/.test(await v.texto('main')))
    await v.captura('dashboard')

    const meses = await v.page.locator('.camino strong').allInnerTexts()
    v.ok('cada mes dice su ganancia, y el último es el que se mira', meses.length > 1 && numero(meses.at(-1)) === ganancia, meses.join(' '))

    const cifras = () => v.page.locator('.cifra, .kpi-valor').allInnerTexts()
    const conDibujos = await cifras()
    await v.page.locator('.cuenta-boton').click()
    await v.boton('Vista simple').click()
    const enSimple = await v.page.locator('.meses .barras-valor').allInnerTexts()
    v.ok('la vista simple saca los dibujos y deja los mismos números', (await v.page.locator('.habitat-dibujo, .huellas').count()) === 0 && String(await cifras()) === String(conDibujos) && String(enSimple) === String(meses), enSimple.join(' '))
    await v.page.reload()
    await v.page.locator('.cifra').waitFor()
    v.ok('la vista elegida sigue al recargar', (await v.page.locator('.habitat-dibujo').count()) === 0)
    await v.captura('dashboard-simple')
    await v.page.locator('.cuenta-boton').click()
    await v.boton('Con dibujos').click()
    await v.page.locator('.habitat-dibujo').waitFor()
    v.ok('y se puede volver a los dibujos', true)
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
    v.ok('al imprimir se ve solo el comprobante', !(await v.page.locator('.cabecera').isVisible()))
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
    await v.page.locator('.totales', { hasText: 'Promoción por medio de pago' }).waitFor()
    await v.page.locator('.btn-cobrar[aria-disabled="false"]').waitFor()
    v.ok('10 % pagando todo en efectivo', numero(await v.texto('.totales .total dd')) === uno * 3 * 0.9, await v.texto('.totales'))
    v.ok('el pago que nadie tocó sigue al total', numero(await v.page.locator('.pagos-lista input').inputValue()) === uno * 3 * 0.9)

    await v.boton('Cambiar').click()
    const precio = v.page.locator('.precio-manual input')
    await precio.fill('abc')
    await v.page.getByText(/Revisá/).waitFor()
    await precio.fill('5000')
    await v.page.locator('.linea', { hasText: '$15.000' }).waitFor()
    v.ok('la dueña puede poner un precio a mano', true)
    v.ok('dice por qué la promoción elegida no descuenta', await v.page.getByText('No descuenta nada: lo que hay ya tiene').waitFor().then(() => true, () => false))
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

  /** What happens at a counter that is open all day, with a scanner and a connection that comes and goes. */
  async mostrador(browser) {
    const v = await abrir(browser, 'mostrador', 'luz')
    const otra = await comoOtra('marta')
    const codigo = await otra.producto('Grasa de litio')
    // The screen was opened eleven minutes ago: an id made then would be refused.
    await v.page.clock.install({ time: Date.now() - 11 * 60_000 })
    await v.ir('/vender')
    await v.page.locator('.resultados li').first().waitFor()
    await v.page.clock.fastForward(11 * 60_000)
    await escanear(v, codigo)
    await cobrar(v)
    v.ok('cobra con la pantalla abierta hace más de diez minutos', true)

    // The next scan comes before anyone presses "Nueva venta".
    await v.page.keyboard.type(codigo, { delay: 5 })
    await v.page.keyboard.press('Enter')
    await v.page.locator('.linea').first().waitFor()
    v.ok('un escaneo sobre «Cobraste» abre la venta que sigue, con ese producto', (await v.page.locator('.linea').count()) === 1)

    await v.page.keyboard.type('NO-EXISTE', { delay: 5 })
    await v.page.keyboard.press('Enter')
    await v.page.getByRole('alert').getByText('No se encontró «NO-EXISTE».').waitFor()
    await escanear(v, 'CAM-18')
    v.ok('un código desconocido se avisa, y el que sigue lo reemplaza', (await v.page.locator('.linea').count()) === 2)

    await v.boton('Efectivo').click()
    await listoParaCobrar(v)
    await v.page.keyboard.type(codigo, { delay: 5 })
    await v.page.keyboard.press('Enter')
    await v.page.locator('.linea').first().locator('.cantidad input').and(v.page.locator('[value="2"]')).waitFor()
    await listoParaCobrar(v)
    const total = async () => numero(await v.texto('.totales .total dd'))
    v.ok('después de elegir cómo paga se puede seguir escaneando, y el pago acompaña', numero(await v.page.locator('.pagos-lista input').inputValue()) === (await total()))

    await v.page.getByRole('button', { name: /^Quitar Cámara/ }).click()
    v.ok('al quitar un producto, el foco vuelve al buscador', (await activo(v)) === 'buscar', await activo(v))
    await v.page.reload()
    await listoParaCobrar(v)
    v.ok('recargar la página no pierde la venta a medio cargar', (await v.page.locator('.linea').count()) === 1 && (await v.page.locator('.pagos-lista li').count()) === 1)

    // Someone raises the price while the ticket is on screen.
    const antes = await total()
    const p = await otra.buscar(codigo)
    await otra.pedir('PUT', '/v1/precios', { precios: [{ variante_id: p.id, sucursal_id: otra.donde, precio: String(Number(p.precio) + 100) }] })
    await v.page.locator('.btn-cobrar').click()
    await v.page.locator('.totales .total dd', { hasNotText: antes.toLocaleString('es-AR') }).waitFor()
    await listoParaCobrar(v)
    v.ok('si cambió un precio muestra el total nuevo, y el pago lo acompaña', (await total()) === antes + 200, `${antes} → ${await total()}`)
    v.ok('y sigue diciendo por qué no se cobró', (await v.page.locator('.ticket [role=alert]').count()) === 1)
    await v.page.locator('.btn-cobrar').click()
    await v.titulo(/Cobraste/)
    v.ok('y se cobra sin volver a cargar nada', true)
    await v.cerrar('409 POST /v1/ventas')
  },

  async conexion(browser) {
    const v = await abrir(browser, 'conexion', 'nahuel')
    const otra = await comoOtra('marta', 'Norte')
    await v.page.clock.install({ time: Date.now() - 60_000 })
    const codigo = await otra.producto('Fusible 10 A')
    await v.ir('/vender')
    await escanear(v, codigo)
    await v.boton('Efectivo').click()
    await listoParaCobrar(v)

    const habia = await otra.stock(codigo)
    await v.ctx.setOffline(true)
    await v.page.locator('.btn-cobrar').click()
    await v.page.locator('.ticket [role=alert]').waitFor()
    // The app comes back to the front, and what it refreshes on its own fails too.
    await v.page.clock.fastForward(60_000)
    await v.page.evaluate(() => window.dispatchEvent(new Event('visibilitychange')))
    await v.page.getByText('No hay conexión con Grizz: lo que ves').waitFor()
    v.ok('un refresco que falla lo dice, y no se lleva la venta', (await v.page.locator('.linea').count()) === 1)

    await v.ctx.setOffline(false)
    await espera(1500)
    v.ok('lo que falló sin internet no sale solo cuando vuelve', (await otra.stock(codigo)) === habia, `${habia} → ${await otra.stock(codigo)}`)
    await v.page.getByText('No hay conexión con Grizz: lo que ves').waitFor({ state: 'detached' })
    await listoParaCobrar(v)
    await v.page.locator('.btn-cobrar').click()
    await v.titulo(/Cobraste/)
    v.ok('se cobra al volver a probar, una sola vez', (await otra.stock(codigo)) === habia - 1)

    await v.boton('Nueva venta').click()
    await perderRespuestas(v, '/v1/ventas', 1)
    await escanear(v, codigo)
    await cobrar(v)
    v.ok('si se pierde la respuesta, el reintento no cobra dos veces', (await otra.stock(codigo)) === habia - 2, `${habia} → ${await otra.stock(codigo)}`)

    await v.page.unrouteAll()
    await perderRespuestas(v, '/v1/ventas', 3)
    await v.boton('Nueva venta').click()
    await escanear(v, codigo)
    await v.boton('Efectivo').click()
    await listoParaCobrar(v)
    await v.page.locator('.btn-cobrar').click()
    await v.page.getByText(/puede haberse registrado igual/).waitFor()
    await escanear(v, 'CAM-18')
    await listoParaCobrar(v)
    await v.page.locator('.btn-cobrar').click()
    await v.page.getByText(/El intento anterior sí se había registrado: es la venta \d{4}-\d{8}, por/).waitFor()
    await v.captura('venta-ya-registrada')
    v.ok('si se cambió algo entre los dos intentos, dice cuál se registró', (await otra.stock(codigo)) === habia - 3)
    await v.boton('Es otra venta: seguir con esta').click()
    await listoParaCobrar(v)
    await v.page.locator('.btn-cobrar').click()
    await v.titulo(/Cobraste/)
    v.ok('y se puede cobrar como otra venta', (await otra.stock(codigo)) === habia - 4)

    // The API stops accepting the session.
    await v.boton('Nueva venta').click()
    await escanear(v, codigo)
    await v.page.route('**/v1/**', (r) => r.fulfill({ status: 401, contentType: 'application/problem+json', body: '{"codigo":"token_invalido","title":"Sin sesión"}' }))
    await v.boton('Uno más').click()
    await v.page.getByText(/Tu sesión venció/).waitFor()
    v.ok('la sesión vencida se dice, sin llevarse la venta', (await v.page.locator('.linea').count()) === 1)
    await v.captura('sesion-vencida')
    await v.page.unrouteAll()
    await v.boton('Entrar de nuevo').click()
    await v.campo('Email').fill(PERSONAS.nahuel[0])
    await v.campo('Nombre').fill(PERSONAS.nahuel[1])
    await v.boton('Entrar').click()
    await v.page.locator('.linea').first().waitFor()
    v.ok('al entrar de nuevo, la venta sigue ahí', (await v.page.locator('.linea').count()) === 1)

    const falla = { codigo: 'error_interno', title: 'Internal Server Error', status: 500, detail: 'algo falló de nuestro lado; probá de nuevo', request_id: '1a2b3c4d-0000-4000-8000-000000000000' }
    await v.page.route('**/v1/productos**', (r) => r.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify(falla) }))
    await v.ir('/productos')
    v.ok('un error nuestro da un código para pasarle a soporte', await v.page.getByText('(código 1a2b3c4d)').waitFor().then(() => true, () => false))
    await v.cerrar('422 POST /v1/ventas', '401 ', '500 GET /v1/productos')
  },

  async regalo(browser) {
    const v = await abrir(browser, 'regalo', 'marta', { ancho: 320, alto: 700 })
    await v.ir('/vender')
    await escanear(v, 'BUJ-C7')
    await v.boton('Cambiar').click()
    await v.entra('un precio a mano, en la pantalla más angosta')
    await v.page.locator('.precio-manual input').fill('0')
    await v.page.locator('.btn-cobrar', { hasText: 'Registrar sin cobrar' }).waitFor()
    await listoParaCobrar(v)
    await v.page.locator('.btn-cobrar').click()
    await v.titulo('Cobraste $0')
    v.ok('una venta de $0 se registra sin elegir cómo paga', true)
    await v.cerrar()
  },

  async conteo(browser) {
    const v = await abrir(browser, 'conteo', 'nahuel')
    const otra = await comoOtra('marta', 'Norte')
    const p = await otra.buscar('KIT-150')
    await v.ir(`/stock/movimientos/${p.id}?producto=${p.producto_id}`)
    const abre = v.boton('Ajustar el stock')
    await abre.click()
    const dialogo = v.page.getByRole('dialog')
    v.ok('un diálogo empieza en su primer campo', await dialogo.getByLabel('Qué pasó').evaluate((e) => e === document.activeElement), await activo(v))
    await v.page.keyboard.press('Escape')
    v.ok('y al cerrarlo el foco vuelve a donde estaba', await abre.evaluate((e) => e === document.activeElement), await activo(v))

    await abre.click()
    const hay = await otra.stock(p.sku)
    await dialogo.getByText(`hay ${hay}.`).waitFor()
    await dialogo.getByLabel('Cuántos contaste').fill(String(hay))
    await dialogo.getByText('Coincide: no hay').waitFor()
    // One goes out while they are counting.
    await otra.pedir('POST', '/v1/ajustes', { id: uuidv7(), sucursal_id: otra.donde, variante_id: p.id, cantidad: '-1', motivo: 'rotura', detalle: '' })
    await dialogo.getByLabel('Cuántos contaste').fill(String(hay + 3))
    await dialogo.getByRole('button', { name: 'Ajustar', exact: true }).click()
    await dialogo.getByRole('alert').getByText(/mientras contabas/i).waitFor()
    await dialogo.getByText(`hay ${hay - 1}.`).waitFor()
    v.ok('si se movió mientras contaban no ajusta, y muestra cuántos hay ahora', (await otra.stock(p.sku)) === hay - 1 && (await dialogo.getByLabel('Cuántos contaste').inputValue()) === '')
    await v.captura('ajuste-cambio')
    await dialogo.getByLabel('Cuántos contaste').fill(String(hay + 2))
    await dialogo.getByRole('button', { name: 'Ajustar', exact: true }).click()
    await dialogo.waitFor({ state: 'detached' })
    v.ok('contado de nuevo, queda lo que se contó', (await otra.stock(p.sku)) === hay + 2)
    await v.cerrar('409 POST /v1/ajustes')
  },

  async compra(browser) {
    const v = await abrir(browser, 'compra', 'nahuel')
    await v.ir('/compras')
    await v.page.getByRole('link', { name: 'Cargar una compra' }).click()
    const buscar = v.campo('Agregar un producto')
    // Two codes in a row, faster than the API answers, and the first one twice.
    for (const c of ['BUJ-C7', 'LAM-H4', 'BUJ-C7']) {
      await buscar.pressSequentially(c, { delay: 2 })
      await buscar.press('Enter')
      await v.page.waitForFunction(() => document.querySelector('.buscar-variante input').value === '')
    }
    const filas = v.page.locator('.renglones tbody tr')
    await filas.nth(1).waitFor()
    v.ok('un lector rápido no pierde renglones, y repetir suma uno', (await filas.count()) === 2 && (await filas.first().locator('input').first().inputValue()) === '2')
    await filas.first().locator('input').nth(1).fill('4.321')

    const menu = async (persona) => {
      await v.page.locator('.cuenta-boton').click()
      await v.boton('Salir').click()
      await v.campo('Email').fill(PERSONAS[persona][0])
      await v.campo('Nombre').fill(PERSONAS[persona][1])
      await v.boton('Entrar').click()
      await v.page.getByRole('link', { name: 'Compras', exact: true }).click()
      await v.page.getByRole('link', { name: 'Cargar una compra' }).click()
      await buscar.waitFor()
    }
    await menu('marta')
    v.ok('en la misma compu, otra persona no ve la compra a medio cargar', (await filas.count()) === 0)
    await menu('nahuel')
    v.ok('y al volver, quien la empezó la encuentra', (await filas.count()) === 2 && (await filas.first().locator('input').nth(1).inputValue()) === '4.321')

    await filas.nth(1).locator('input').nth(1).fill('2.000')
    await perderRespuestas(v, '/v1/compras', 3)
    await v.boton('Registrar la compra').click()
    await v.page.getByText(/puede haberse registrado igual/).waitFor()
    await v.page.unrouteAll()
    await v.page.reload()
    await filas.nth(1).waitFor()
    await v.boton('Registrar la compra').click()
    await v.titulo(/^Compra /)
    const compra = await v.texto('h1')
    await v.ir('/compras')
    await v.page.locator('tbody tr').first().waitFor()
    const numeros = await v.page.locator('tbody th a').allInnerTexts()
    v.ok('sin respuesta, recargar y volver a mandar registra una sola', numeros[0] === compra.replace('Compra ', '') && new Set(numeros).size === numeros.length, `${numeros.slice(0, 3)} / ${compra}`)
    await v.page.getByRole('link', { name: 'Cargar una compra' }).click()
    await buscar.waitFor()
    v.ok('y el borrador queda vacío', (await filas.count()) === 0)
    v.ok('la pestaña dice en qué sección está', (await v.page.title()) === 'Compras · Grizz', await v.page.title())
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
// NAVEGADOR=msedge (or chrome) uses the one already installed, with nothing to download.
const browser = await chromium.launch({ channel: process.env.NAVEGADOR })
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
