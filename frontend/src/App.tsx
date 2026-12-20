import { useCallback, useEffect, useState } from 'react'

import Header from './components/Header'
import RejectedScreen from './components/RejectedScreen'
import SaleScreen from './components/SaleScreen'
import SetupScreen from './components/SetupScreen'
import { refreshCatalogue } from './lib/catalogue'
import {
  countPending,
  getSettings,
  getSyncState,
  listProducts,
  listRejected,
  openTillDB,
  type Product,
  type Sale,
  type SyncState,
  type TillDatabase,
} from './lib/db'
import { useOnline } from './lib/useOnline'
import { useSync } from './lib/useSync'

export default function App() {
  const [db, setDb] = useState<TillDatabase | null>(null)
  const [hasKey, setHasKey] = useState<boolean | null>(null)
  const [products, setProducts] = useState<Product[]>([])
  const [pending, setPending] = useState(0)
  const [rejected, setRejected] = useState<Sale[]>([])
  const [sync, setSync] = useState<SyncState>({ failures: 0 })
  const [view, setView] = useState<'sale' | 'rejected'>('sale')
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

  useEffect(() => {
    void openTillDB().then(async (database) => {
      setDb(database)
      setHasKey(Boolean(await getSettings(database)))
      setProducts(await listProducts(database))
    })
  }, [])

  useEffect(() => {
    void refreshCounts()
  }, [refreshCounts])

  // pull price and product changes whenever the till is online
  useEffect(() => {
    if (!db || !hasKey || !online) {
      return
    }
    refreshCatalogue(db)
      .then(async () => setProducts(await listProducts(db)))
      .catch(() => undefined)
  }, [db, hasKey, online])

  if (!db || hasKey === null) {
    return <div className="loading">Opening the till…</div>
  }
  return (
    <div className="app">
      <Header online={online} pending={pending} rejected={rejected.length} sync={sync} onShowRejected={() => setView('rejected')} />
      {!hasKey ? (
        <SetupScreen
          db={db}
          onReady={async () => {
            setHasKey(true)
            setProducts(await listProducts(db))
          }}
        />
      ) : view === 'rejected' ? (
        <RejectedScreen sales={rejected} onBack={() => setView('sale')} />
      ) : (
        <SaleScreen
          db={db}
          products={products}
          onSaleFinished={async () => {
            await refreshCounts()
            syncNow(true)
          }}
        />
      )}
    </div>
  )
}
