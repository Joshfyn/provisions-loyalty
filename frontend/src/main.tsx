import { lazy, StrictMode, Suspense } from 'react'
import { createRoot } from 'react-dom/client'
import { registerSW } from 'virtual:pwa-register'

import './styles.css'

// each page loads as its own chunk, so the till never downloads the owner's or the receiving pages
const path = window.location.pathname
const isOwner = path.startsWith('/owner')
const isReceive = path.startsWith('/receive')
const Root = isOwner ? lazy(() => import('./owner/OwnerApp')) : isReceive ? lazy(() => import('./receive/ReceiveApp')) : lazy(() => import('./App'))

registerSW({ immediate: true })
if (!isOwner && !isReceive) {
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
