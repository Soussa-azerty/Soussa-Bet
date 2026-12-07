import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './app/App'
import './i18n'
import './index.css'

// Dev talks to the Go API through Vite's /api proxy (user decision 2026-11-03). VITE_API_MOCKS=on runs the fake API
// (src/mocks) in the browser instead, e.g. to review screens the backend doesn't serve yet.
async function startMockApi() {
  if (!import.meta.env.DEV || import.meta.env.VITE_API_MOCKS !== 'on') return
  const { worker } = await import('./mocks/browser')
  await worker.start({ onUnhandledFrame: 'bypass', quiet: true })
}

startMockApi()
  .catch((error: unknown) => console.error('Mock API did not start', error))
  .finally(() => {
    createRoot(document.getElementById('root')!).render(
      <StrictMode>
        <App />
      </StrictMode>,
    )
  })
