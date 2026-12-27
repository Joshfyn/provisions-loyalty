import { useCallback, useEffect, useState } from 'react'

import { describeCount } from '../lib/receiving'
import { ownerFetch, OwnerAPIError } from '../owner/api'
import CountStock from './CountStock'
import NoOrderDelivery from './NoOrderDelivery'
import ReceiveOrder from './ReceiveOrder'
import StaffLogin from './StaffLogin'
import type { Me, OpenOrder, Receipt } from './types'
import './receive.css'

type View = { kind: 'orders' } | { kind: 'order'; order: OpenOrder } | { kind: 'no-order' } | { kind: 'count' } | { kind: 'done'; receipt: Receipt }

/** ReceiveApp is the receiving screen at /receive, for staff with a PIN and for the owner. */
export default function ReceiveApp() {
  const [me, setMe] = useState<Me | null>(null)
  const [state, setState] = useState<'loading' | 'login' | 'ready' | 'error'>('loading')
  const [orders, setOrders] = useState<OpenOrder[]>([])
  const [view, setView] = useState<View>({ kind: 'orders' })
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    try {
      const who = await ownerFetch<Me>('/api/v1/receiving/me')
      const body = await ownerFetch<{ orders: OpenOrder[] }>('/api/v1/receiving/orders')
      setMe(who)
      setOrders(body.orders)
      setState('ready')
    } catch (err) {
      if (err instanceof OwnerAPIError && err.status === 401) {
        setState('login')
      } else {
        setError(err instanceof Error ? err.message : 'Could not load deliveries.')
        setState('error')
      }
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  async function logout() {
    const path = me?.is_owner ? '/api/v1/owner/logout' : '/api/v1/receiving/logout'
    await ownerFetch(path, { method: 'POST' }).catch(() => undefined)
    setMe(null)
    setView({ kind: 'orders' })
    setState('login')
  }

  function backToOrders() {
    setView({ kind: 'orders' })
    void load()
  }

  return (
    <div className="receive">
      <header className="header">
        <div className="brand">Receiving</div>
        {state === 'ready' && me && (
          <div className="status">
            <span>{me.name}</span>
            {me.is_owner && <a className="settings-link" href="/owner">Dashboard</a>}
            <button type="button" className="settings-link" onClick={logout}>Sign out</button>
          </div>
        )}
      </header>
      {state === 'loading' && <div className="loading">Loading…</div>}
      {state === 'login' && <StaffLogin onDone={() => void load()} />}
      {state === 'error' && <p className="error receive-pad" role="alert">{error}</p>}

      {state === 'ready' && view.kind === 'orders' && (
        <main className="receive-pad stack">
          <h1>Deliveries to receive</h1>
          {orders.length === 0 && <p className="muted">No orders are waiting. If a delivery came anyway, record it below.</p>}
          <ul className="order-list">
            {orders.map((o) => (
              <li key={o.id}>
                <button type="button" className="order-button" onClick={() => setView({ kind: 'order', order: o })}>
                  <strong>{o.supplier}{o.is_trip && ' · from the market'}</strong>
                  <span className="muted">
                    {o.lines.length} {o.lines.length === 1 ? 'item' : 'items'}
                    {o.reference && ` · Ref ${o.reference}`}
                    {o.status === 'part_received' && ' · part received'}
                  </span>
                </button>
              </li>
            ))}
          </ul>
          <button type="button" onClick={() => setView({ kind: 'no-order' })}>Delivery with no order</button>
          <button type="button" onClick={() => setView({ kind: 'count' })}>Count stock on the shelf</button>
        </main>
      )}
      {state === 'ready' && view.kind === 'order' && <ReceiveOrder order={view.order} onBack={backToOrders} onDone={(receipt) => setView({ kind: 'done', receipt })} />}
      {state === 'ready' && view.kind === 'count' && <CountStock onBack={backToOrders} />}
      {state === 'ready' && view.kind === 'no-order' && <NoOrderDelivery onBack={backToOrders} onDone={(receipt) => setView({ kind: 'done', receipt })} />}
      {state === 'ready' && view.kind === 'done' && (
        <main className="receive-pad stack">
          <section className="card stack">
            <h1>Delivery saved</h1>
            <p>{view.receipt.supplier ? `From ${view.receipt.supplier}. ` : ''}The stock is in.</p>
            {view.receipt.needs_review && <p className="notice">The owner will check this delivery: it had no order, more than ordered, or items not in the system.</p>}
            <ul className="rows">
              {view.receipt.lines
                .filter((l) => l.quantity_received > 0)
                .map((l) => (
                  <li key={l.id}>
                    <span>{l.name}</span>
                    <span>{describeCount(l.quantity_received, l.unit_type, l.pack_name)}</span>
                  </li>
                ))}
            </ul>
          </section>
          <button type="button" className="primary big" onClick={backToOrders}>Back to deliveries</button>
        </main>
      )}
    </div>
  )
}
