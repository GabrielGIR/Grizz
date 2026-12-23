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
    queries: {
      staleTime: 30_000,
      retry: reintentar,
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
