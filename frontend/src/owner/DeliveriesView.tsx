import { useCallback, useEffect, useState } from 'react'

import { formatNaira, whenAt } from '../lib/money'
import { costUnit, describeCount, parseNaira, unitCostFromTotal, type UnitType } from '../lib/receiving'
import ProductSearch from '../receive/ProductSearch'
import AddProductForm from './AddProductForm'
import { ownerFetch } from './api'

interface DeliveryLine {
  id: number
  sku: string
  name: string
  unit_type: UnitType
  pack_name: string | null
  quantity_ordered: number
  quantity_received: number
  unit_cost_kobo: number | null
}

interface UnknownItem {
  id: number
  name: string
  barcode: string | null
  unit_type: UnitType
  quantity: number
  expiry_date: string | null
  note: string | null
  status: 'pending' | 'added' | 'dismissed'
}

interface Delivery {
  id: string
  supplier: string
  reference: string | null
  unplanned: boolean
  created_at: string
  received_by: string
  receipts: { by: string; at: string }[]
  short_line_ids: number[]
  is_trip: boolean
  over_received_line_ids: number[]
  lines: DeliveryLine[]
  unknown_items: UnknownItem[]
}

interface Props {
  onChanged: () => void
}

// costEach is the cost per kg, pack or item worked out from what was paid for everything received on the line
function costEach(l: DeliveryLine, paidText: string): number | null {
  const paid = parseNaira(paidText)
  return paid === null ? null : unitCostFromTotal(paid, l.quantity_received, l.unit_type, l.pack_name)
}

/** DeliveryCard is one flagged delivery: enter missing costs, deal with unknown items, then confirm. */
function DeliveryCard({ delivery, onChanged }: { delivery: Delivery; onChanged: () => Promise<void> }) {
  const [costs, setCosts] = useState<Record<number, string>>({})
  const [linking, setLinking] = useState<{ item: UnknownItem; adding: boolean } | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const base = `/api/v1/deliveries/${delivery.id}`
  // a line nothing arrived for needs no cost
  const missing = delivery.lines.filter((l) => l.unit_cost_kobo === null && l.quantity_received > 0)
  const pending = delivery.unknown_items.filter((i) => i.status === 'pending')

  async function run(action: () => Promise<unknown>) {
    setBusy(true)
    setError('')
    try {
      await action()
      await onChanged()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save.')
    } finally {
      setBusy(false)
    }
  }

  function saveCosts() {
    const lines: { line_id: number; unit_cost_kobo: number }[] = []
    for (const l of missing) {
      const text = costs[l.id] ?? ''
      if (!text.trim()) continue
      const kobo = costEach(l, text)
      if (kobo === null) {
        setError(`Check what you paid for ${l.name}.`)
        return
      }
      lines.push({ line_id: l.id, unit_cost_kobo: kobo })
    }
    if (lines.length === 0) {
      setError('Enter at least one cost.')
      return
    }
    void run(() => ownerFetch(`${base}/costs`, { method: 'POST', body: JSON.stringify({ lines }) }))
  }

  function link(item: UnknownItem, sku: string) {
    setLinking(null)
    void run(() => ownerFetch(`${base}/unknown-items/${item.id}`, { method: 'POST', body: JSON.stringify({ sku }) }))
  }

  return (
    <section className="card stack">
      <div className="line-head">
        <h2>{delivery.is_trip ? 'Shopping trip' : delivery.supplier || 'No supplier: bought by the owner'}</h2>
        <span className="muted">
          Received by {delivery.received_by}, {whenAt(delivery.receipts.at(-1)?.at ?? delivery.created_at)}
          {delivery.reference && ` · Ref ${delivery.reference}`}
        </span>
      </div>
      <div className="badges">
        {delivery.unplanned && <span className="badge">No order</span>}
        {delivery.over_received_line_ids.length > 0 && <span className="badge">More than expected</span>}
        {delivery.short_line_ids.length > 0 && <span className="badge">Less than expected</span>}
        {pending.length > 0 && <span className="badge">{pending.length} not in the system</span>}
        {missing.length > 0 && <span className="badge">{missing.length} without cost</span>}
      </div>

      <ul className="rows">
        {delivery.lines.map((l) => (
          <li key={l.id} className="delivery-line">
            <span>
              {l.name}
              <span className="muted">
                {' · '}received {describeCount(l.quantity_received, l.unit_type, l.pack_name)}
                {!delivery.unplanned && ` of ${describeCount(l.quantity_ordered, l.unit_type, l.pack_name)} ${delivery.is_trip ? 'bought' : 'ordered'}`}
              </span>
              {delivery.over_received_line_ids.includes(l.id) && (
                <span className="warn-text"> · over by {describeCount(l.quantity_received - l.quantity_ordered, l.unit_type, l.pack_name)}</span>
              )}
              {delivery.short_line_ids.includes(l.id) && (
                <span className="warn-text"> · short by {describeCount(l.quantity_ordered - l.quantity_received, l.unit_type, l.pack_name)}</span>
              )}
            </span>
            {l.unit_cost_kobo === null && l.quantity_received === 0 ? (
              <span className="muted">None came</span>
            ) : l.unit_cost_kobo === null ? (
              <label className="cost-input">
                <span className="muted">Total paid (₦)</span>
                <input inputMode="decimal" aria-label={`Total paid for ${l.name}`} value={costs[l.id] ?? ''} onChange={(e) => setCosts((c) => ({ ...c, [l.id]: e.target.value }))} />
                {costEach(l, costs[l.id] ?? '') !== null && (
                  <span className="muted cost-each">= {formatNaira(costEach(l, costs[l.id] ?? '') ?? 0)} per {costUnit(l.unit_type, l.pack_name)}</span>
                )}
              </label>
            ) : (
              <span>{formatNaira(l.unit_cost_kobo)} per {costUnit(l.unit_type, l.pack_name)}</span>
            )}
          </li>
        ))}
      </ul>
      {missing.length > 0 && (
        <div className="actions">
          <button type="button" onClick={saveCosts} disabled={busy}>Save costs</button>
        </div>
      )}

      {delivery.unknown_items.length > 0 && (
        <>
          <h3>Not in the system</h3>
          <ul className="rows">
            {delivery.unknown_items.map((it) => (
              <li key={it.id} className="unknown-item">
                <span>
                  {it.name} <span className="muted">· {describeCount(it.quantity, it.unit_type, null)}{it.barcode && ` · ${it.barcode}`}{it.expiry_date && ` · expires ${it.expiry_date}`}</span>
                  {it.note && <span className="muted"> · “{it.note}”</span>}
                </span>
                {it.status === 'pending' ? (
                  <span className="row-end">
                    <button type="button" className="link" onClick={() => setLinking({ item: it, adding: false })}>Link to a product</button>
                    <button type="button" className="link" onClick={() => setLinking({ item: it, adding: true })}>Add as new product</button>
                    <button type="button" className="link" onClick={() => void run(() => ownerFetch(`${base}/unknown-items/${it.id}`, { method: 'POST', body: JSON.stringify({ dismiss: true }) }))}>Dismiss</button>
                  </span>
                ) : (
                  <span className="muted">{it.status === 'added' ? 'Added to stock' : 'Dismissed'}</span>
                )}
              </li>
            ))}
          </ul>
        </>
      )}

      {linking && !linking.adding && (
        <div className="stack link-box">
          <p>Which product is <strong>{linking.item.name}</strong>? Its stock goes in when you pick it.</p>
          <ProductSearch label="Find the product" onPick={(p) => link(linking.item, p.sku)} />
          <div className="actions"><button type="button" onClick={() => setLinking(null)}>Cancel</button></div>
        </div>
      )}
      {linking && linking.adding && (
        <AddProductForm
          draft={{ name: linking.item.name, barcode: linking.item.barcode ?? undefined, unitType: linking.item.unit_type }}
          onCancel={() => setLinking(null)}
          onCreated={(sku) => link(linking.item, sku)}
        />
      )}

      {error && <p className="error" role="alert">{error}</p>}
      <div className="actions">
        <button
          type="button"
          className="primary"
          disabled={busy || missing.length > 0 || pending.length > 0}
          onClick={() => void run(() => ownerFetch(`${base}/confirm`, { method: 'POST' }))}
        >
          Confirm delivery
        </button>
      </div>
      {(missing.length > 0 || pending.length > 0) && <p className="hint">Enter every cost and deal with every unknown item to confirm.</p>}
      {(delivery.short_line_ids.length > 0 || delivery.over_received_line_ids.length > 0) && (
        <p className="hint">The staff count is already in stock. Confirming accepts it. If a count looks wrong, ask {delivery.received_by}, then count the shelf on the product page.</p>
      )}
    </section>
  )
}

/** DeliveriesView lists deliveries flagged for the owner: no order, more than ordered, or unknown items. */
export default function DeliveriesView({ onChanged }: Props) {
  const [deliveries, setDeliveries] = useState<Delivery[] | null>(null)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    try {
      setDeliveries((await ownerFetch<{ deliveries: Delivery[] }>('/api/v1/deliveries/to-check')).deliveries)
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load deliveries.')
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const reload = useCallback(async () => {
    await load()
    onChanged()
  }, [load, onChanged])

  return (
    <main className="owner-pad dashboard">
      <p className="hint">
        Staff receive deliveries at <a href="/receive">/receive</a>. Deliveries show here when they had no order, more than was ordered, or items not in the system. Their stock is already in.
      </p>
      {error && <p className="error" role="alert">{error}</p>}
      {deliveries && deliveries.length === 0 && <p className="card muted">Nothing to check.</p>}
      {deliveries?.map((d) => <DeliveryCard key={d.id} delivery={d} onChanged={reload} />)}
    </main>
  )
}
