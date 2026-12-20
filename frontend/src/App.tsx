import { useCallback, useEffect, useState } from 'react'

import Header from './components/Header'
import SaleScreen from './components/SaleScreen'
import SetupScreen from './components/SetupScreen'
import { refreshCatalogue } from './lib/catalogue'
import { countPending, getSettings, listProducts, openTillDB, type Product, type TillDatabase } from './lib/db'
import { useOnline } from './lib/useOnline'

export default function App() {
  const [db, setDb] = useState<TillDatabase | null>(null)
  const [hasKey, setHasKey] = useState<boolean | null>(null)
  const [products, setProducts] = useState<Product[]>([])
  const [pending, setPending] = useState(0)
  const online = useOnline()

  const reload = useCallback(async (database: TillDatabase) => {
    setProducts(await listProducts(database))
    setPending(await countPending(database))
  }, [])

  useEffect(() => {
    void openTillDB().then(async (database) => {
      setDb(database)
      setHasKey(Boolean(await getSettings(database)))
      await reload(database)
    })
  }, [reload])

  // pull price and product changes whenever the till is online
  useEffect(() => {
    if (!db || !hasKey || !online) {
      return
    }
    refreshCatalogue(db)
      .then(() => reload(db))
      .catch(() => undefined)
  }, [db, hasKey, online, reload])

  if (!db || hasKey === null) {
    return <div className="loading">Opening the till…</div>
  }
  return (
    <div className="app">
      <Header online={online} pending={pending} />
      {hasKey ? (
        <SaleScreen db={db} products={products} onSaleFinished={() => reload(db)} />
      ) : (
        <SetupScreen db={db} onReady={async () => {
          setHasKey(true)
          await reload(db)
        }} />
      )}
    </div>
  )
}
