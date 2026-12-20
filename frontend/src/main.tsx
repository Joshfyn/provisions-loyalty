import { lazy, StrictMode, Suspense } from 'react'
import { createRoot } from 'react-dom/client'
import { registerSW } from 'virtual:pwa-register'

import './styles.css'

// the owner's pages load as their own chunk, so the till never downloads them and the owner never downloads the till
const isOwner = window.location.pathname.startsWith('/owner')
const Root = isOwner ? lazy(() => import('./owner/OwnerApp')) : lazy(() => import('./App'))

registerSW({ immediate: true })
if (!isOwner) {
  // ask the browser not to clear the outbox when space runs low
  void navigator.storage?.persist?.()
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Suspense fallback={<div className="loading">Loading…</div>}>
      <Root />
    </Suspense>
  </StrictMode>,
)
