// Signing in with Auth0, checked without an Auth0 account: this script stands in for its two addresses (the sign-in page
// and the one that gives tokens). What it proves is our side: that the build for production, under the same security
// policy (CSP) that Amplify sends, signs in, renews its token, and says so when the session expired.
//
//   npm run verificar:auth0       it needs the local API with the demo business, as npm run verificar does

import { spawn, spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright'

const RAIZ = join(dirname(fileURLToPath(import.meta.url)), '..')
const API = process.env.API_LOCAL ?? 'http://localhost:8080'
const PUERTO = 4318
const BASE = `http://localhost:${PUERTO}`
const DOMINIO = 'ingreso.grizz.test'
const vite = join(RAIZ, 'node_modules', '.bin', 'vite')
const env = { ...process.env, API_LOCAL: API, VITE_API_URL: '', VITE_AUTH0_DOMAIN: DOMINIO, VITE_AUTH0_CLIENT_ID: 'cliente', VITE_AUTH0_AUDIENCE: 'https://api.grizz.test' }

const salida = mkdtempSync(join(tmpdir(), 'grizz-auth0-'))
const compilado = spawnSync(vite, ['build', '--outDir', salida, '--emptyOutDir', '--logLevel', 'warn'], { cwd: RAIZ, env, stdio: 'inherit' })
if (compilado.status !== 0) process.exit(1)
const web = spawn(vite, ['preview', '--outDir', salida, '--port', String(PUERTO), '--strictPort'], { cwd: RAIZ, env, stdio: ['ignore', 'ignore', 'inherit'] })
for (let i = 0; i < 50 && !(await fetch(BASE).then(() => true, () => false)); i++) await new Promise((r) => setTimeout(r, 200))

let fallas = 0
const ok = (nombre, cumple, detalle = '') => {
  if (!cumple) fallas++
  console.log(`${cumple ? 'OK   ' : 'FALLA'} auth0: ${nombre}${cumple || !detalle ? '' : ' — ' + detalle}`)
}

const browser = await chromium.launch()
try {
  // The access token is one that the local API accepts: what is being tested is how the app gets it and renews it.
  const { token } = await (await fetch(API + '/local/token', { method: 'POST', body: JSON.stringify({ email: 'luz@lacurva.test', nombre: 'Luz Vega' }) })).json()
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 900 } })
  const page = await ctx.newPage()
  page.setDefaultTimeout(10_000)
  const errores = []
  page.on('console', (m) => m.type() === 'error' && !m.text().startsWith('Failed to load resource') && errores.push(m.text()))

  let nonce = ''
  let vencida = false
  let rechaza = false
  let renovaciones = 0
  const b64 = (o) => Buffer.from(JSON.stringify(o)).toString('base64url')
  const cors = { 'access-control-allow-origin': '*', 'access-control-allow-headers': '*' }
  await ctx.route(`https://${DOMINIO}/**`, async (r) => {
    const u = new URL(r.request().url())
    if (r.request().method() === 'OPTIONS') return r.fulfill({ status: 204, headers: cors })
    if (u.pathname === '/authorize') {
      nonce = u.searchParams.get('nonce')
      const state = u.searchParams.get('state')
      // The silent attempt, in a hidden frame: this browser has no session at Auth0.
      if (u.searchParams.get('response_mode') === 'web_message')
        return r.fulfill({ contentType: 'text/html', body: `<script>parent.postMessage(${JSON.stringify({ type: 'authorization_response', response: { error: 'login_required', error_description: 'Login required', state } })}, '${BASE}')</script>` })
      vencida = false
      const vuelta = rechaza ? `error=access_denied&error_description=${encodeURIComponent('Verificá tu email antes de entrar.')}` : 'code=abc'
      return r.fulfill({ status: 302, headers: { location: `${BASE}/?${vuelta}&state=${encodeURIComponent(state)}` } })
    }
    if (u.pathname === '/oauth/token') {
      if (vencida) return r.fulfill({ status: 403, headers: cors, contentType: 'application/json', body: JSON.stringify({ error: 'invalid_grant', error_description: 'Unknown or invalid refresh token.' }) })
      if (r.request().postData()?.includes('refresh_token')) renovaciones++
      const ahora = Math.floor(Date.now() / 1000)
      const id = `${b64({ alg: 'RS256', kid: 'k' })}.${b64({ iss: `https://${DOMINIO}/`, aud: 'cliente', sub: 'auth0|1', nonce, iat: ahora, exp: ahora + 36_000 })}.eA`
      // It renews a minute before it expires, so this one lasts five seconds.
      return r.fulfill({ headers: cors, contentType: 'application/json', body: JSON.stringify({ access_token: token, id_token: id, refresh_token: 'r', token_type: 'Bearer', expires_in: 65, scope: 'openid profile email offline_access' }) })
    }
    return r.fulfill({ status: 404 })
  })
  const entrar = page.getByRole('button', { name: 'Entrar o crear una cuenta' })
  const cobrar = page.locator('.btn-cobrar[aria-disabled="false"]')

  rechaza = true
  await page.goto(BASE + '/')
  await entrar.click()
  await page.getByText('Verificá tu email antes de entrar.').waitFor()
  ok('si Auth0 no la deja entrar, dice por qué', true)
  rechaza = false

  await page.goto(BASE + '/vender')
  await entrar.click()
  const buscar = page.getByRole('searchbox', { name: 'Producto' })
  await buscar.waitFor()
  ok('entra, y vuelve a la pantalla que había pedido', page.url() === BASE + '/vender', page.url())
  const guardado = await page.evaluate(() => JSON.stringify([{ ...localStorage }, { ...sessionStorage }]))
  ok('los tokens no quedan guardados en el navegador', !guardado.includes(token) && !guardado.includes('refresh_token'))

  await page.waitForTimeout(6000)
  await buscar.fill('LAM-H4')
  await buscar.press('Enter')
  await page.locator('.linea').waitFor()
  await page.getByRole('button', { name: 'Efectivo', exact: true }).click()
  await cobrar.waitFor()
  ok('cuando el token está por vencer, lo renueva sin molestar', renovaciones > 0)

  vencida = true
  await page.waitForTimeout(6000)
  await cobrar.click()
  await page.getByText(/Tu sesión venció: entrá de nuevo/).first().waitFor()
  ok('si la sesión venció lo dice, y la venta sigue en pantalla', (await page.locator('.linea').count()) === 1)
  await page.getByRole('button', { name: 'Entrar de nuevo' }).click()
  await cobrar.click()
  await page.getByRole('heading', { name: /Cobraste/ }).waitFor()
  ok('al entrar de nuevo la venta sigue ahí, y se cobra', true)
  ok('la política de seguridad no bloquea nada de esto', errores.length === 0, errores.join(' | '))
} catch (e) {
  ok('terminó con un error', false, String(e).split('\n').slice(0, 4).join(' '))
} finally {
  await browser.close()
  web.kill()
  rmSync(salida, { recursive: true, force: true })
}
process.exit(fallas ? 1 : 0)
