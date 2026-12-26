import { useState, type FormEvent } from 'react'

import { ownerFetch } from '../owner/api'
import { formatGrams, parseWeight } from '../lib/weight'
import ProductSearch from './ProductSearch'
import type { FoundProduct } from './types'

interface Props {
  onBack: () => void
}

function amount(p: FoundProduct, q: number): string {
  return p.unit_type === 'weight_grams' ? formatGrams(q) : `${q}`
}

/** CountStock lets staff set an item's stock to what is on the shelf. The owner sees who counted it. */
export default function CountStock({ onBack }: Props) {
  const [product, setProduct] = useState<FoundProduct | null>(null)
  const [counted, setCounted] = useState('')
  const [note, setNote] = useState('')
  const [error, setError] = useState('')
  const [done, setDone] = useState('')
  const [busy, setBusy] = useState(false)
  const weighed = product?.unit_type === 'weight_grams'

  function pick(p: FoundProduct) {
    setProduct(p)
    setCounted('')
    setNote('')
    setError('')
    setDone('')
  }

  async function save(e: FormEvent) {
    e.preventDefault()
    if (!product) return
    const text = counted.trim()
    const q = text === '0' ? 0 : weighed ? parseWeight(text, 'kg') : /^\d{1,7}$/.test(text) ? Number(text) : null
    if (q === null) {
      setError(weighed ? 'Enter the weight in kg, such as 12.5.' : 'Enter a whole number of items.')
      return
    }
    setBusy(true)
    setError('')
    try {
      const res = await ownerFetch<{ change: number }>(`/api/v1/receiving/stock/${encodeURIComponent(product.sku)}/count`, {
        method: 'POST',
        body: JSON.stringify({ counted_quantity: q, note }),
      })
      const change = res.change === 0 ? 'no change' : `${res.change > 0 ? '+' : '−'}${amount(product, Math.abs(res.change))}`
      setDone(`${product.name} is now ${amount(product, q)} (${change}).`)
      setProduct(null)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save the count.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="receive-pad stack">
      <button type="button" className="link" onClick={onBack}>← Deliveries</button>
      <h1>Count stock</h1>
      <p className="muted">Count what is on the shelf and save it. The stock changes to your count, and the owner sees that you counted it.</p>
      {done && <p className="done" role="status">{done}</p>}
      <ProductSearch onPick={pick} label="Find the item you counted" />
      {product && (
        <form className="card stack" onSubmit={save}>
          <h2>{product.name}</h2>
          {product.quantity_on_hand !== undefined && <p className="muted">The system shows {amount(product, product.quantity_on_hand)}.</p>}
          <label>
            On the shelf ({weighed ? 'kg' : 'items'})
            <input id="count-quantity" inputMode={weighed ? 'decimal' : 'numeric'} value={counted} onChange={(e) => setCounted(e.target.value)} autoFocus required />
          </label>
          <label>
            Note (optional)
            <input id="count-note" maxLength={200} value={note} onChange={(e) => setNote(e.target.value)} placeholder="Such as: back freezer" />
          </label>
          {error && <p className="error" role="alert">{error}</p>}
          <button type="submit" className="primary big" disabled={busy}>Save count</button>
        </form>
      )}
    </main>
  )
}
