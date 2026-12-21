import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { RouterProvider } from 'react-router'
import { rutas } from './rutas'
import { SesionProvider } from './sesion'
import './estilos.css'

const cliente = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      // A 4xx is an answer, not a hiccup: only network failures retry.
      retry: (n, e) => n < 2 && 'status' in e && (e as { status: number }).status === 0,
    },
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
