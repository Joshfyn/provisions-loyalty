import { useCallback, useEffect, useState } from 'react'

import '../receive/receive.css'
import { ownerFetch, OwnerAPIError, type Dashboard } from './api'
import DashboardView from './DashboardView'
import DeliveriesView from './DeliveriesView'
import LoginForm from './LoginForm'
import OrdersView from './OrdersView'
import './owner.css'
import ProductsView from './ProductsView'
import StaffView from './StaffView'

type Tab = 'dashboard' | 'orders' | 'deliveries' | 'products' | 'staff'

/** OwnerApp is the owner's login, dashboard and admin pages, on its own page at /owner. */
export default function OwnerApp() {
  const [data, setData] = useState<Dashboard | null>(null)
  const [state, setState] = useState<'loading' | 'login' | 'ready' | 'error'>('loading')
  const [error, setError] = useState('')
  const [tab, setTab] = useState<Tab>('dashboard')
  const [toCheck, setToCheck] = useState(0)

  const countToCheck = useCallback(async () => {
    const body = await ownerFetch<{ deliveries: unknown[] }>('/api/v1/deliveries/to-check').catch(() => ({ deliveries: [] }))
    setToCheck(body.deliveries.length)
  }, [])

  const load = useCallback(async () => {
    try {
      setData(await ownerFetch<Dashboard>('/api/v1/dashboard'))
      void countToCheck()
      setState('ready')
    } catch (err) {
      if (err instanceof OwnerAPIError && err.status === 401) {
        setState('login')
      } else {
        setError(err instanceof Error ? err.message : 'Could not load the dashboard.')
        setState('error')
      }
    }
  }, [countToCheck])

  useEffect(() => {
    void load()
  }, [load])

  async function logout() {
    await ownerFetch('/api/v1/owner/logout', { method: 'POST' }).catch(() => undefined)
    setData(null)
    setState('login')
  }

  return (
    <div className="owner">
      <header className="header">
        <div className="brand">Provisions Owner</div>
        {state === 'ready' && (
          <button type="button" className="settings-link" onClick={logout}>Log out</button>
        )}
      </header>
      {state === 'loading' && <div className="loading">Loading the dashboard…</div>}
      {state === 'login' && <LoginForm onDone={load} />}
      {state === 'error' && <p className="error owner-pad" role="alert">{error}</p>}
      {state === 'ready' && (
        <nav className="tabs" aria-label="Owner pages">
          {(['dashboard', 'orders', 'deliveries', 'products', 'staff'] as Tab[]).map((t) => (
            <button key={t} type="button" className={tab === t ? 'active' : ''} aria-current={tab === t ? 'page' : undefined} onClick={() => setTab(t)}>
              {t === 'dashboard' ? 'Dashboard' : t === 'orders' ? 'Inbound' : t === 'deliveries' ? `Deliveries${toCheck ? ` (${toCheck})` : ''}` : t === 'products' ? 'Products' : 'Staff'}
            </button>
          ))}
          <a className="button-link" href="/receive">Receive a delivery</a>
        </nav>
      )}
      {state === 'ready' && tab === 'dashboard' && data && <DashboardView data={data} onReload={load} />}
      {state === 'ready' && tab === 'orders' && <OrdersView />}
      {state === 'ready' && tab === 'deliveries' && <DeliveriesView onChanged={() => void countToCheck()} />}
      {state === 'ready' && tab === 'products' && <ProductsView />}
      {state === 'ready' && tab === 'staff' && <StaffView />}
    </div>
  )
}
