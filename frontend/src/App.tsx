import { useCallback, useEffect, useMemo, useState } from 'react'

import Header from './components/Header'
import RejectedScreen from './components/RejectedScreen'
import SaleScreen from './components/SaleScreen'
import SettingsScreen from './components/SettingsScreen'
import SetupScreen from './components/SetupScreen'
import { CatalogueError, refreshCatalogue } from './lib/catalogue'
import { sendHolds } from './lib/holds'
import { availableStock, heldStock, refreshStock } from './lib/stock'
import {
  countPending,
  getSettings,
  getSyncState,
  listAllProducts,
  listProducts,
  listRejected,
  openTillDB,
  saveSyncState,
  type PaperWidth,
  type Product,
  type Sale,
  type SyncState,
  type TillDatabase,
} from './lib/db'
import type { ReceiptInput } from './lib/receipt'
import { indexCatalogue, type ScaleLayout } from './lib/scan'
import { useOnline } from './lib/useOnline'
import { useSync } from './lib/useSync'

const PRICE_REFRESH_MS = 60 * 60 * 1000

export default function App() {
  const [db, setDb] = useState<TillDatabase | null>(null)
  const [hasKey, setHasKey] = useState<boolean | null>(null)
  const [products, setProducts] = useState<Product[]>([])
  const [allProducts, setAllProducts] = useState<Product[]>([])
  const [scaleLayout, setScaleLayout] = useState<ScaleLayout | null>(null)
  const [paper, setPaper] = useState<PaperWidth>(80)
  const [storeName, setStoreName] = useState('Provisions Store')
  const [receipt, setReceipt] = useState<ReceiptInput | null>(null)
  const [pending, setPending] = useState(0)
  const [rejected, setRejected] = useState<Sale[]>([])
  const [sync, setSync] = useState<SyncState>({ failures: 0 })
  const [view, setView] = useState<'sale' | 'rejected' | 'settings'>('sale')
  const [available, setAvailable] = useState<Record<string, number> | null>(null)
  const [held, setHeld] = useState<Record<string, number>>({})
  const online = useOnline()

  const refreshCounts = useCallback(async () => {
    if (!db) {
      return
    }
    setPending(await countPending(db))
    setRejected(await listRejected(db))
    setSync(await getSyncState(db))
    // after each sale, hold and sync: tell the server what this till holds, take fresh stock levels, and count
    // this till's unsent and held sales off them
    if (navigator.onLine) {
      await sendHolds(db)
      await refreshStock(db)
    }
    setAvailable(await availableStock(db))
    setHeld(await heldStock(db))
  }, [db])

  const syncNow = useSync(hasKey ? db : null, online, refreshCounts)
  const index = useMemo(() => indexCatalogue(allProducts), [allProducts])

  const loadCatalogue = useCallback(async (database: TillDatabase) => {
    setProducts(await listProducts(database))
    setAllProducts(await listAllProducts(database))
    const settings = await getSettings(database)
    setScaleLayout(settings?.scaleLayout ?? null)
    setPaper(settings?.paperWidth ?? 80)
    setStoreName(settings?.storeName ?? 'Provisions Store')
  }, [])

  useEffect(() => {
    void openTillDB().then(async (database) => {
      setDb(database)
      setHasKey(Boolean(await getSettings(database)))
      await loadCatalogue(database)
    })
  }, [loadCatalogue])

  useEffect(() => {
    void refreshCounts()
  }, [refreshCounts])

  // pull price and product changes at start, when the till comes online, and every hour
  useEffect(() => {
    if (!db || !hasKey || !online) {
      return
    }
    const pull = () =>
      refreshCatalogue(db)
        .then(() => loadCatalogue(db))
        .then(() => refreshCounts())
        .catch(async (err) => {
          if (err instanceof CatalogueError && err.status === 401) {
            await saveSyncState(db, { ...(await getSyncState(db)), needsPairing: true })
            await refreshCounts()
          }
        })
    void pull()
    const timer = window.setInterval(() => void pull(), PRICE_REFRESH_MS)
    return () => window.clearInterval(timer)
  }, [db, hasKey, online, loadCatalogue, refreshCounts])

  if (!db || hasKey === null) {
    return <div className="loading">Opening the till…</div>
  }
  return (
    <div className="app">
      <Header
        online={online}
        pending={pending}
        rejected={rejected.length}
        sync={sync}
        onShowRejected={() => setView('rejected')}
        onShowSettings={hasKey ? () => setView('settings') : undefined}
      />
      {!hasKey || sync.needsPairing ? (
        <SetupScreen
          db={db}
          waiting={hasKey ? pending : undefined}
          onReady={async () => {
            setHasKey(true)
            await saveSyncState(db, { ...(await getSyncState(db)), needsPairing: false, nextAttemptAt: undefined })
            await loadCatalogue(db)
            await refreshCounts()
            syncNow(true)
          }}
        />
      ) : view === 'rejected' ? (
        <RejectedScreen sales={rejected} onBack={() => setView('sale')} />
      ) : view === 'settings' ? (
        <SettingsScreen db={db} onBack={() => setView('sale')} onSaved={() => loadCatalogue(db)} />
      ) : (
        <SaleScreen
          db={db}
          products={products}
          available={available}
          held={held}
          index={index}
          scaleLayout={scaleLayout}
          paper={paper}
          storeName={storeName}
          receipt={receipt}
          onReceipt={setReceipt}
          onSaleFinished={async () => {
            await refreshCounts()
            syncNow(true)
          }}
        />
      )}
    </div>
  )
}
