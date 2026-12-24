import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { RouterProvider } from 'react-router'
import { reintentar } from './api/cliente'
import { rutas } from './rutas'
import { SesionProvider } from './sesion'
import './estilos.css'

const cliente = new QueryClient({
  defaultOptions: {
    // By default, what is sent without a connection waits in silence and goes out on its own when it comes back:
    // a sale the person gave up on would be charged twice. Better that it fails, and says so.
    queries: {
      staleTime: 30_000,
      retry: reintentar,
      networkMode: 'always',
      refetchOnReconnect: true,
    },
    mutations: { networkMode: 'always' },
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={cliente}>
      <SesionProvider>
        <RouterProvider router={rutas} />
      </SesionProvider>
    </QueryClientProvider>
  </StrictMode>,
)
