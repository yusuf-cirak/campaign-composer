import './index.css'
import { RouterProvider } from '@tanstack/react-router'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { createAppRouter } from './router'

// `vite --mode api` talks to the real backend instead.
if (import.meta.env.DEV && import.meta.env.MODE !== 'api') {
  const { startMocks } = await import('./mocks/start')
  await startMocks()
}

const root = document.getElementById('root')
if (!root) throw new Error('#root is missing')
createRoot(root).render(
  <StrictMode>
    <RouterProvider router={createAppRouter()} />
  </StrictMode>,
)
