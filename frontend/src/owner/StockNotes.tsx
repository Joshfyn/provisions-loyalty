import { useState, type FormEvent } from 'react'

import { whenAt } from '../lib/money'
import type { UnitType } from '../lib/receiving'
import { formatGrams, parseWeight } from '../lib/weight'
import { ownerFetch } from './api'

/** StockNote is a sale made while the system showed none of the item. */
export interface StockNote {
  id: number
  quantity: number
  sold_at: string
  till: string | null
}

interface Props {
  sku: string
  unitType: UnitType
  notes: StockNote[]
  onFixed: () => void
}

function amount(unitType: UnitType, q: number): string {
  return unitType === 'weight_grams' ? formatGrams(q) : `${q}`
}

/**
 * StockNotes shows sales made with none in stock and the three ways to fix them: count the shelf, take the amount
 * sold off a delivery received after the sale, or mark it as already sorted.
 */
export default function StockNotes({ sku, unitType, notes, onFixed }: Props) {
  const [counted, setCounted] = useState('')
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)
  const base = `/api/v1/stock/${encodeURIComponent(sku)}`
  const total = notes.reduce((sum, n) => sum + n.quantity, 0)

  async function run(call: () => Promise<unknown>) {
    setBusy(true)
    setMessage('')
    try {
      await call()
      onFixed()
    } catch (err) {
      setMessage(err instanceof Error ? err.message : 'Could not save.')
    } finally {
      setBusy(false)
    }
  }

  function count(e: FormEvent) {
    e.preventDefault()
    const q = unitType === 'weight_grams' ? parseWeight(counted, 'kg') : /^\d{1,7}$/.test(counted.trim()) ? Number(counted) : null
    if (q === null && counted.trim() !== '0') {
      setMessage(unitType === 'weight_grams' ? 'Enter the weight in kg, such as 12.5.' : 'Enter a whole number of items.')
      return
    }
    void run(() => ownerFetch(`${base}/count`, { method: 'POST', body: JSON.stringify({ counted_quantity: q ?? 0, note: 'after selling with none in stock' }) }))
  }

  function resolve(id: number, resolution: 'received_later' | 'dismissed') {
    void run(() => ownerFetch(`${base}/notes/${id}`, { method: 'POST', body: JSON.stringify({ resolution }) }))
  }

  return (
    <section className="card stack stock-notes" aria-label="To check">
      <h3>To check: sold with none in stock</h3>
      <p>
        The till sold <strong>{amount(unitType, total)}</strong> while the system showed none, so stock was set to 0. The
        goods were probably in the shop but not received yet.
      </p>
      <ul className="rows">
        {notes.map((n) => (
          <li key={n.id}>
            <span>
              <strong>{amount(unitType, n.quantity)}</strong> sold {whenAt(n.sold_at)}
              {n.till && <span className="muted"> · {n.till}</span>}
            </span>
            <span className="note-actions">
              <button type="button" disabled={busy} onClick={() => resolve(n.id, 'received_later')}>Delivery received since: take {amount(unitType, n.quantity)} off</button>
              <button type="button" className="link" disabled={busy} onClick={() => resolve(n.id, 'dismissed')}>Already sorted</button>
            </span>
          </li>
        ))}
      </ul>
      <p className="hint">
        <strong>Best fix:</strong> count what is on the shelf now. Or, once the delivery with these goods has been
        received, tap “take off”: the delivery counted the goods already sold, so this removes them.
      </p>
      <form className="form-row" onSubmit={count}>
        <label>
          On the shelf now ({unitType === 'weight_grams' ? 'kg' : 'items'})
          <input id="note-count" inputMode={unitType === 'weight_grams' ? 'decimal' : 'numeric'} value={counted} onChange={(e) => setCounted(e.target.value)} required />
        </label>
        <button type="submit" className="primary" disabled={busy}>Save count</button>
      </form>
      {message && <p className="error" role="alert">{message}</p>}
    </section>
  )
}
