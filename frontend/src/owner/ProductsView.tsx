import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'

import { formatNaira } from '../lib/money'
import type { UnitType } from '../lib/receiving'
import { formatGrams, parseWeight } from '../lib/weight'
import AddProductForm from './AddProductForm'
import { ownerFetch } from './api'

type Filter = 'all' | 'low' | 'out' | 'expiring'

interface StockItem {
  sku: string
  name: string
  category: string
  unit_type: UnitType
  unit_price_kobo: number
  quantity_on_hand: number
  average_cost_kobo: number | null
  stock_value_kobo: number
  reorder_point: number | null
  status: 'ok' | 'low' | 'out'
  next_expiry: string | null
  sold_30d: number
}

interface StockList {
  items: StockItem[]
  total_value_kobo: number
  low: number
  out: number
}

interface StockDetail {
  product: {
    sku: string
    name: string
    category: string
    unit_type: UnitType
    unit_price_kobo: number
    plu: string | null
    barcodes: { gtin: string; pack_name: string | null }[]
    pack_sizes: { name: string; quantity_or_grams: number }[]
  }
  stock: StockItem
  reorder_supplier: string | null
  batches: { batch_number: string | null; expiry_date: string | null; quantity: number; received_at: string }[]
  recent_movements: { at: string; movement_type: string; quantity_delta: number; reason: string | null }[]
}

const FILTERS: { key: Filter; label: string }[] = [
  { key: 'all', label: 'All' },
  { key: 'low', label: 'Low or out' },
  { key: 'out', label: 'Out of stock' },
  { key: 'expiring', label: 'Expiring in 7 days' },
]

const MOVEMENTS: Record<string, string> = {
  sale: 'Sold',
  received: 'Received',
  returned: 'Returned to supplier',
  wasted: 'Wasted',
  counted: 'Stock count',
  adjusted: 'Adjusted',
}

/** amount writes a quantity in kg for weighed items and as a count otherwise. */
function amount(unitType: UnitType, q: number): string {
  return unitType === 'weight_grams' ? formatGrams(q) : `${q}`
}

function perUnit(unitType: UnitType): string {
  return unitType === 'weight_grams' ? '/kg' : ''
}

function day(iso: string): string {
  return new Date(iso.length === 10 ? `${iso}T12:00:00` : iso).toLocaleDateString('en-NG', { day: 'numeric', month: 'short', year: 'numeric' })
}

const STATUS_LABEL = { ok: 'In stock', low: 'Low', out: 'Out' }

/** LowLevelForm sets the level below which a product counts as low, with an optional supplier for reordering. */
function LowLevelForm({ detail, onSaved }: { detail: StockDetail; onSaved: () => void }) {
  const u = detail.product.unit_type
  const current = detail.stock.reorder_point
  const [level, setLevel] = useState(current === null ? '' : u === 'weight_grams' ? String(current / 1000) : String(current))
  const [suppliers, setSuppliers] = useState<{ id: number; name: string }[]>([])
  const [supplierID, setSupplierID] = useState('')
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    ownerFetch<{ suppliers: { id: number; name: string }[] }>('/api/v1/suppliers')
      .then((b) => {
        setSuppliers(b.suppliers)
        const match = b.suppliers.find((s) => s.name === detail.reorder_supplier)
        if (match) setSupplierID(String(match.id))
      })
      .catch(() => setSuppliers([]))
  }, [detail.reorder_supplier])

  async function save(e: FormEvent) {
    e.preventDefault()
    const point = u === 'weight_grams' ? parseWeight(level, 'kg') : /^\d{1,7}$/.test(level.trim()) ? Number(level) : null
    if (point === null) {
      setMessage({ ok: false, text: u === 'weight_grams' ? 'Enter the level in kg, such as 20.' : 'Enter a whole number of items.' })
      return
    }
    setBusy(true)
    try {
      await ownerFetch(`/api/v1/products/${encodeURIComponent(detail.product.sku)}/reorder`, {
        method: 'PUT',
        body: JSON.stringify({ reorder_point: point, ...(supplierID ? { supplier_id: Number(supplierID) } : {}) }),
      })
      setMessage({ ok: true, text: 'Saved.' })
      onSaved()
    } catch (err) {
      setMessage({ ok: false, text: err instanceof Error ? err.message : 'Could not save.' })
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="card stack" onSubmit={save}>
      <h3>Low stock level</h3>
      <p className="hint">The product shows as low, and you get a low-stock alert, when stock falls below this.</p>
      <div className="form-row">
        <label>
          Low below ({u === 'weight_grams' ? 'kg' : 'items'})
          <input id="low-level" inputMode={u === 'weight_grams' ? 'decimal' : 'numeric'} value={level} onChange={(e) => setLevel(e.target.value)} required />
        </label>
        <label>
          Reorder from (optional)
          <select id="low-supplier" value={supplierID} onChange={(e) => setSupplierID(e.target.value)}>
            <option value="">No supplier</option>
            {suppliers.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </select>
        </label>
      </div>
      {message && <p className={message.ok ? 'done' : 'error'} role="status">{message.text}</p>}
      <div className="actions">
        <button type="submit" className="primary" disabled={busy}>Save low level</button>
      </div>
    </form>
  )
}

/** ProductDetail shows one product's stock, prices, batches by expiry and its recent stock changes. */
function ProductDetail({ sku, onBack }: { sku: string; onBack: () => void }) {
  const [d, setD] = useState<StockDetail | null>(null)
  const [error, setError] = useState('')

  const load = useCallback(() => {
    ownerFetch<StockDetail>(`/api/v1/stock/${encodeURIComponent(sku)}`)
      .then(setD)
      .catch((err) => setError(err instanceof Error ? err.message : 'Could not load the product.'))
  }, [sku])

  useEffect(() => load(), [load])

  if (error) return <p className="error" role="alert">{error}</p>
  if (!d) return <p className="muted">Loading…</p>
  const s = d.stock
  const u = d.product.unit_type

  return (
    <div className="stack">
      <div className="title-row">
        <button type="button" className="link" onClick={onBack}>← All products</button>
        <h2>{d.product.name}</h2>
        <span className={`status-pill ${s.status}`}>{STATUS_LABEL[s.status]}</span>
      </div>
      <p className="muted">{d.product.sku} · {d.product.category}{d.product.plu && ` · PLU ${d.product.plu}`}</p>

      <section className="stats">
        <div className="stat"><span className="stat-label">On hand</span><strong>{amount(u, s.quantity_on_hand)}</strong><span className="muted">{u === 'weight_grams' ? 'by weight' : 'items'}</span></div>
        <div className="stat"><span className="stat-label">Stock value</span><strong>{formatNaira(s.stock_value_kobo)}</strong><span className="muted">at average cost</span></div>
        <div className="stat"><span className="stat-label">Sold, last 30 days</span><strong>{amount(u, s.sold_30d)}</strong></div>
        <div className="stat">
          <span className="stat-label">Low below</span>
          <strong>{s.reorder_point === null ? 'Not set' : amount(u, s.reorder_point)}</strong>
          {d.reorder_supplier && <span className="muted">from {d.reorder_supplier}</span>}
        </div>
      </section>

      <LowLevelForm key={`${s.reorder_point}-${d.reorder_supplier}`} detail={d} onSaved={load} />

      <section className="card">
        <h3>Prices</h3>
        <ul className="rows">
          <li><span>Selling price</span><span>{formatNaira(s.unit_price_kobo)}{perUnit(u)}</span></li>
          <li><span>Average cost</span><span>{s.average_cost_kobo === null ? 'No cost yet' : `${formatNaira(s.average_cost_kobo)}${perUnit(u)}`}</span></li>
          {s.average_cost_kobo !== null && s.unit_price_kobo > 0 && (
            <li><span>Margin</span><span>{Math.round(((s.unit_price_kobo - s.average_cost_kobo) / s.unit_price_kobo) * 100)}%</span></li>
          )}
        </ul>
      </section>

      <section className="card">
        <h3>Batches on hand</h3>
        {d.batches.length === 0 ? (
          <p className="muted">No batches with stock left.</p>
        ) : (
          <ul className="rows">
            {d.batches.map((b, i) => (
              <li key={i}>
                <span>{b.expiry_date ? `Expires ${day(b.expiry_date)}` : 'No expiry date'}{b.batch_number && <span className="muted"> · {b.batch_number}</span>}</span>
                <span>{amount(u, b.quantity)} <span className="muted">· in {day(b.received_at)}</span></span>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="card">
        <h3>Recent stock changes</h3>
        {d.recent_movements.length === 0 ? (
          <p className="muted">No stock changes yet.</p>
        ) : (
          <ul className="rows">
            {d.recent_movements.map((m, i) => (
              <li key={i}>
                <span>{MOVEMENTS[m.movement_type] ?? m.movement_type}{m.reason && <span className="muted"> · {m.reason}</span>} <span className="muted">· {new Date(m.at).toLocaleString('en-NG', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}</span></span>
                <span className={m.quantity_delta < 0 ? 'neg' : 'pos'}>{m.quantity_delta > 0 ? '+' : '−'}{amount(u, Math.abs(m.quantity_delta))}</span>
              </li>
            ))}
          </ul>
        )}
      </section>

      {(d.product.barcodes.length > 0 || d.product.pack_sizes.length > 0) && (
        <section className="card">
          <h3>Barcodes and packs</h3>
          <ul className="rows">
            {d.product.pack_sizes.map((p) => <li key={p.name}><span>Pack: {p.name}</span><span>{amount(u, p.quantity_or_grams)}</span></li>)}
            {d.product.barcodes.map((b) => <li key={b.gtin}><span>Barcode {b.gtin.replace(/^0+(?=\d{8})/, '')}</span><span className="muted">{b.pack_name ?? 'single item'}</span></li>)}
          </ul>
        </section>
      )}
    </div>
  )
}

/** ProductsView is the owner's stock: every product with what is on hand, searchable, with details and adding. */
export default function ProductsView() {
  const [query, setQuery] = useState('')
  const [filter, setFilter] = useState<Filter>('all')
  const [list, setList] = useState<StockList | null>(null)
  const [error, setError] = useState('')
  const [open, setOpen] = useState<string | null>(null)
  const [adding, setAdding] = useState(false)
  const [added, setAdded] = useState('')
  const latest = useRef(0)

  const load = useCallback(async (q: string, f: Filter) => {
    const id = ++latest.current
    try {
      const body = await ownerFetch<StockList>(`/api/v1/stock?filter=${f}&q=${encodeURIComponent(q)}`)
      if (id === latest.current) {
        setList(body)
        setError('')
      }
    } catch (err) {
      if (id === latest.current) setError(err instanceof Error ? err.message : 'Could not load stock.')
    }
  }, [])

  useEffect(() => {
    const timer = setTimeout(() => void load(query.trim(), filter), 250)
    return () => clearTimeout(timer)
  }, [query, filter, load])

  if (open) {
    return (
      <main className="owner-pad dashboard">
        <ProductDetail sku={open} onBack={() => setOpen(null)} />
      </main>
    )
  }

  return (
    <main className="owner-pad dashboard">
      {adding ? (
        <AddProductForm
          onCancel={() => setAdding(false)}
          onCreated={(sku) => {
            setAdding(false)
            setAdded(`Added ${sku}. Tills pick it up when they next refresh.`)
            void load(query.trim(), filter)
          }}
        />
      ) : (
        <div className="actions">
          <button type="button" className="primary" onClick={() => setAdding(true)}>+ Add a product</button>
        </div>
      )}
      {added && <p className="done" role="status">{added}</p>}

      {list && (
        <section className="stats">
          <div className="stat"><span className="stat-label">Stock value</span><strong>{formatNaira(list.total_value_kobo)}</strong><span className="muted">{list.items.length} products shown</span></div>
          <div className="stat"><span className="stat-label">Low</span><strong>{list.low}</strong><span className="muted">below their low level</span></div>
          <div className="stat"><span className="stat-label">Out of stock</span><strong>{list.out}</strong><span className="muted">none on hand</span></div>
        </section>
      )}

      <section className="card stack">
        <input type="search" aria-label="Search products" placeholder="Search by name, SKU or category" value={query} onChange={(e) => setQuery(e.target.value)} />
        <div className="choice" role="group" aria-label="Show">
          {FILTERS.map((f) => (
            <button key={f.key} type="button" className={filter === f.key ? 'active' : ''} aria-pressed={filter === f.key} onClick={() => setFilter(f.key)}>{f.label}</button>
          ))}
        </div>
        {error && <p className="error" role="alert">{error}</p>}
        {list && list.items.length === 0 && <p className="muted">No products match.</p>}
        {list && list.items.length > 0 && (
          <ul className="stock-list">
            {list.items.map((it) => (
              <li key={it.sku}>
                <button type="button" onClick={() => setOpen(it.sku)}>
                  <span className="stock-name">
                    <strong>{it.name}</strong>
                    <span className="muted">{it.category}{it.next_expiry && ` · next expiry ${day(it.next_expiry)}`}</span>
                  </span>
                  <span className="stock-qty">
                    <strong>{amount(it.unit_type, it.quantity_on_hand)}</strong>
                    <span className={`status-pill ${it.status}`}>{STATUS_LABEL[it.status]}</span>
                  </span>
                  <span className="stock-value muted">{formatNaira(it.stock_value_kobo)}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>
    </main>
  )
}
