import type { Auth0Client } from '@auth0/auth0-spa-js'
import { useQueryClient } from '@tanstack/react-query'
import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { ErrorApi, URL_API, usarToken } from './api/cliente'
import { Estado } from './componentes/Estado'

// Who is signed in. With VITE_AUTH0_DOMAIN set, Auth0 (ADR-0010). Without it, the local API's own tokens:
// a name and an email, no password. The API only offers that when it is started for development.

const AUTH0 = {
  domain: import.meta.env.VITE_AUTH0_DOMAIN,
  clientId: import.meta.env.VITE_AUTH0_CLIENT_ID,
  audience: import.meta.env.VITE_AUTH0_AUDIENCE,
}

type Sesion = {
  adentro: boolean
  /** Sends to Auth0's page. Not there when signing in locally. */
  entrar?: () => void
  /** Signs in with the local API's token. Not there with Auth0. */
  entrarLocal?: (email: string, nombre: string) => Promise<void>
  salir: () => void
}

const Contexto = createContext<Sesion | null>(null)

export function SesionProvider({ children }: { children: ReactNode }) {
  return AUTH0.domain ? <ConAuth0>{children}</ConAuth0> : <Local>{children}</Local>
}

const CLAVE = 'grizz-token-local'

function Local({ children }: { children: ReactNode }) {
  const cliente = useQueryClient()
  const [token, setToken] = useState(() => localStorage.getItem(CLAVE))
  usarToken(async () => token)

  const cambiar = useCallback(
    (t: string | null) => {
      if (t) localStorage.setItem(CLAVE, t)
      else localStorage.removeItem(CLAVE)
      // Another person sees other data: nothing cached may carry over.
      cliente.clear()
      setToken(t)
    },
    [cliente],
  )
  const valor = useMemo(
    () => ({
      adentro: !!token,
      entrarLocal: async (email: string, nombre: string) => {
        const r = await fetch(URL_API + '/local/token', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ email, nombre }),
        }).catch(() => null)
        if (!r) throw new ErrorApi(0)
        if (!r.ok) throw new ErrorApi(r.status, await r.json().catch(() => undefined))
        cambiar((await r.json()).token)
      },
      salir: () => cambiar(null),
    }),
    [token, cambiar],
  )
  return <Contexto.Provider value={valor}>{children}</Contexto.Provider>
}

function ConAuth0({ children }: { children: ReactNode }) {
  const cliente = useQueryClient()
  const [auth, setAuth] = useState<{ auth0: Auth0Client; adentro: boolean } | null>(null)
  const [error, setError] = useState<unknown>(null)

  useEffect(() => {
    let vigente = true
    abrirAuth0().then(
      (a) => vigente && setAuth(a),
      (e) => vigente && setError(e),
    )
    return () => {
      vigente = false
    }
  }, [])

  const valor = useMemo(() => {
    if (!auth) return null
    usarToken(async () => (await auth.auth0.getTokenSilently()) ?? null)
    return {
      adentro: auth.adentro,
      entrar: () => void auth.auth0.loginWithRedirect({ appState: { volver: window.location.pathname + window.location.search + window.location.hash } }),
      salir: () => {
        cliente.clear()
        void auth.auth0.logout({ logoutParams: { returnTo: window.location.origin } })
      },
    }
  }, [auth, cliente])

  if (error)
    return (
      <main className="pagina">
        <Estado tipo="error" error={error} reintentar={() => window.location.assign('/')} />
      </main>
    )
  if (!valor)
    return (
      <main className="pagina">
        <Estado tipo="cargando" texto="Entrando…" />
      </main>
    )
  return <Contexto.Provider value={valor}>{children}</Contexto.Provider>
}

/** Only once per page: React's development mode runs effects twice, and Auth0's code in the address works a single time. */
let abierto: Promise<{ auth0: Auth0Client; adentro: boolean }> | undefined
const abrirAuth0 = () => (abierto ??= iniciarAuth0())

async function iniciarAuth0() {
  const { createAuth0Client } = await import('@auth0/auth0-spa-js')
  const auth0 = await createAuth0Client({
    domain: AUTH0.domain!,
    clientId: AUTH0.clientId!,
    // The token lives in memory, out of reach of anything that reads the browser's storage.
    cacheLocation: 'memory',
    useRefreshTokens: true,
    useRefreshTokensFallback: true,
    authorizationParams: { audience: AUTH0.audience, redirect_uri: window.location.origin },
  })
  const q = new URLSearchParams(window.location.search)
  if (q.has('state') && (q.has('code') || q.has('error'))) {
    try {
      const { appState } = await auth0.handleRedirectCallback<{ volver?: string }>()
      window.history.replaceState({}, '', appState?.volver ?? '/')
    } catch (e) {
      window.history.replaceState({}, '', '/')
      // Auth0's rule rejected the sign-in (for instance, an email not verified yet): it says why.
      throw new Error(e instanceof Error && e.message ? e.message : 'No se pudo entrar. Probá de nuevo.')
    }
  }
  return { auth0, adentro: await auth0.isAuthenticated() }
}

export function useSesion() {
  const s = useContext(Contexto)
  if (!s) throw new Error('useSesion fuera de SesionProvider')
  return s
}
