import { useMemo, useState } from 'react'

import { countsInGrams, describeCount, outstanding, parseCount } from '../lib/receiving'
import { ownerFetch } from '../owner/api'
import { searchProducts } from './search'
import type { OpenOrder, Receipt, UnknownItem } from './types'
import UnknownItemForm from './UnknownItemForm'
import UnknownList from './UnknownList'
import { useScanner } from './useScanner'

interface Props {
  order: OpenOrder
  onDone: (receipt: Receipt) => void
  onBack: () => void
}

/** ReceiveOrder counts a delivery against its order. More than ordered is allowed and flagged for the owner. */
export default function ReceiveOrder({ order, onDone, onBack }: Props) {
  // one key per delivery, so a resend after a dropped connection is not counted twice
  const key = useMemo(() => crypto.randomUUID(), [])
  const [counts, setCounts] = useState<Record<number, string>>({})
  const [expiry, setExpiry] = useState<Record<number, string>>({})
  const [unknown, setUnknown] = useState<UnknownItem[]>([])
  const [unknownForm, setUnknownForm] = useState<{ barcode?: string } | null>(null)
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [flash, setFlash] = useState<number | null>(null)

  useScanner(async (code) => {
    setMessage('')
    try {
      const found = await searchProducts(code)
      const product = found[0]
      if (!product) {
        setUnknownForm({ barcode: code })
        return
      }
      const line =
        order.lines.find((l) => l.sku === product.sku && l.pack_name === product.matched_pack) ??
        order.lines.find((l) => l.sku === product.sku)
      if (!line) {
        setMessage(`${product.name} is not on this order. Count it as a delivery with no order instead.`)
        return
      }
      setFlash(line.id)
      if (countsInGrams(line.unit_type, line.pack_name)) {
        document.getElementById(`count-${line.id}`)?.focus()
        return
      }
      setCounts((c) => ({ ...c, [line.id]: String((Number(c[line.id]) || 0) + 1) }))
    } catch (err) {
      setMessage(err instanceof Error ? err.message : 'Could not look up that barcode.')
    }
  })

  const parsed = order.lines.map((l) => ({ line: l, text: counts[l.id] ?? '', quantity: parseCount(counts[l.id] ?? '', l.unit_type, l.pack_name) }))
  const bad = parsed.filter((p) => p.text.trim() !== '' && p.quantity === null)
  const counted = parsed.filter((p) => p.quantity !== null)

  async function submit() {
    setError('')
    if (bad.length > 0) {
      setError(`Check the count for ${bad[0].line.name}.`)
      return
    }
    if (counted.length === 0 && unknown.length === 0) {
      setError('Count at least one item.')
      return
    }
    setBusy(true)
    try {
      const receipt = await ownerFetch<Receipt>(`/api/v1/receiving/orders/${order.id}`, {
        method: 'POST',
        body: JSON.stringify({
          idempotency_key: key,
          lines: counted.map((p) => ({ line_id: p.line.id, quantity: p.quantity, ...(expiry[p.line.id] ? { expiry_date: expiry[p.line.id] } : {}) })),
          unknown_items: unknown,
        }),
      })
      onDone(receipt)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save. Try again; nothing is counted twice.')
    } finally {
      setBusy(false)
    }
  }

  if (unknownForm) {
    return (
      <main className="receive-pad">
        <UnknownItemForm
          barcode={unknownForm.barcode}
          onCancel={() => setUnknownForm(null)}
          onAdd={(item) => {
            setUnknown((u) => [...u, item])
            setUnknownForm(null)
          }}
        />
      </main>
    )
  }

  return (
    <main className="receive-pad stack">
      <div className="title-row">
        <button type="button" className="link" onClick={onBack}>← Orders</button>
        <h1>{order.supplier}</h1>
        {order.reference && <span className="muted">Ref {order.reference}</span>}
      </div>
      <p className="hint">Count what arrived. Scan a barcode to add one, or type the count. Leave a line empty if none came.</p>
      {message && <p className="notice" role="status">{message}</p>}

      <ul className="receive-lines">
        {order.lines.map((l) => {
          const left = outstanding(l)
          const p = parsed.find((x) => x.line.id === l.id)!
          const over = p.quantity !== null && p.quantity > left
          const grams = countsInGrams(l.unit_type, l.pack_name)
          return (
            <li key={l.id} className={`card receive-line${flash === l.id ? ' flash' : ''}`} onAnimationEnd={() => setFlash(null)}>
              <div className="line-head">
                <strong>{l.name}</strong>
                <span className="muted">
                  Expected {describeCount(left, l.unit_type, l.pack_name)}
                  {l.quantity_received > 0 && ` · ${describeCount(l.quantity_received, l.unit_type, l.pack_name)} already in`}
                </span>
              </div>
              <div className="line-inputs">
                <label>
                  {grams ? 'Weight (kg)' : l.pack_name ? `Number of ${l.pack_name}` : 'Number of items'}
                  <input
                    id={`count-${l.id}`}
                    inputMode={grams ? 'decimal' : 'numeric'}
                    value={counts[l.id] ?? ''}
                    onChange={(e) => setCounts((c) => ({ ...c, [l.id]: e.target.value }))}
                    aria-invalid={p.text.trim() !== '' && p.quantity === null}
                  />
                </label>
                <label>
                  Expiry date
                  <input id={`expiry-${l.id}`} type="date" value={expiry[l.id] ?? ''} onChange={(e) => setExpiry((x) => ({ ...x, [l.id]: e.target.value }))} />
                </label>
              </div>
              {over && <p className="warn-text">More than ordered. That's fine: the owner will check it.</p>}
            </li>
          )
        })}
      </ul>

      <UnknownList items={unknown} onRemove={(i) => setUnknown((u) => u.filter((_, j) => j !== i))} />
      <button type="button" onClick={() => setUnknownForm({})}>+ Item not in the system</button>

      {error && <p className="error" role="alert">{error}</p>}
      <button type="button" className="primary big" onClick={submit} disabled={busy}>{busy ? 'Saving…' : 'Save delivery'}</button>
    </main>
  )
}
