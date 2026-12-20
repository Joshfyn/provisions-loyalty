import { useCallback, useEffect, useMemo, useState } from 'react'

import Header from './components/Header'
import RejectedScreen from './components/RejectedScreen'
import SaleScreen from './components/SaleScreen'
import SettingsScreen from './components/SettingsScreen'
import SetupScreen from './components/SetupScreen'
import { refreshCatalogue } from './lib/catalogue'
import {
  countPending,
  getSettings,
  getSyncState,
  listAllProducts,
  listProducts,
  listRejected,
  openTillDB,
  type Product,
  type Sale,
  type SyncState,
  type TillDatabase,
} from './lib/db'
import { indexCatalogue, type ScaleLayout } from './lib/scan'
import { useOnline } from './lib/useOnline'
import { useSync } from './lib/useSync'

export default function App() {
  const [db, setDb] = useState<TillDatabase | null>(null)
  const [hasKey, setHasKey] = useState<boolean | null>(null)
  const [products, setProducts] = useState<Product[]>([])
  const [allProducts, setAllProducts] = useState<Product[]>([])
  const [scaleLayout, setScaleLayout] = useState<ScaleLayout | null>(null)
  const [pending, setPending] = useState(0)
  const [rejected, setRejected] = useState<Sale[]>([])
  const [sync, setSync] = useState<SyncState>({ failures: 0 })
  const [view, setView] = useState<'sale' | 'rejected' | 'settings'>('sale')
  const online = useOnline()

  const refreshCounts = useCallback(async () => {
    if (!db) {
      return
    }
    setPending(await countPending(db))
    setRejected(await listRejected(db))
    setSync(await getSyncState(db))
  }, [db])

  const syncNow = useSync(hasKey ? db : null, online, refreshCounts)
  const index = useMemo(() => indexCatalogue(allProducts), [allProducts])

  const loadCatalogue = useCallback(async (database: TillDatabase) => {
    setProducts(await listProducts(database))
    setAllProducts(await listAllProducts(database))
    setScaleLayout((await getSettings(database))?.scaleLayout ?? null)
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

  // pull price and product changes whenever the till is online
  useEffect(() => {
    if (!db || !hasKey || !online) {
      return
    }
    refreshCatalogue(db)
      .then(() => loadCatalogue(db))
      .catch(() => undefined)
  }, [db, hasKey, online, loadCatalogue])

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
      {!hasKey ? (
        <SetupScreen
          db={db}
          onReady={async () => {
            setHasKey(true)
            await loadCatalogue(db)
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
          index={index}
          scaleLayout={scaleLayout}
          onSaleFinished={async () => {
            await refreshCounts()
            syncNow(true)
          }}
        />
      )}
    </div>
  )
}
