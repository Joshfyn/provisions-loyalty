import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'

import { formatNaira, whenAt } from '../lib/money'
import type { Promotion } from '../lib/pricing'
import { parseNaira, type UnitType } from '../lib/receiving'
import { formatGrams, parseWeight } from '../lib/weight'
import AddProductForm from './AddProductForm'
import SalePrices from './SalePrices'
import StockNotes, { type StockNote } from './StockNotes'
import { ownerFetch } from './api'

type Filter = 'all' | 'low' | 'out' | 'expiring' | 'check'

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
  expiring_quantity: number
  notes_to_check: number
}

interface StockList {
  expiring_by: string
  to_check: number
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
    promotions: Promotion[]
  }
  stock: StockItem
  reorder_supplier: string | null
  batches: { id: number; batch_number: string | null; expiry_date: string | null; quantity: number; received_at: string }[]
  unbatched_quantity: number
  recent_movements: { at: string; movement_type: string; quantity_delta: number; reason: string | null; by: string | null }[]
  notes_to_check: StockNote[]
}

const FILTERS: { key: Filter; label: string }[] = [
  { key: 'all', label: 'All' },
  { key: 'low', label: 'Low or out' },
  { key: 'out', label: 'Out of stock' },
  { key: 'expiring', label: 'Expiring by a date' },
  { key: 'check', label: 'To check' },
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

/** todayISO is the local date as YYYY-MM-DD. */
function todayISO(offsetDays = 0): string {
  const d = new Date()
  d.setDate(d.getDate() + offsetDays)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

/** ExpiryBreakdown splits the stock on hand by when it expires, and shows how much expires by a picked date. */
function ExpiryBreakdown({ detail }: { detail: StockDetail }) {
  const u = detail.product.unit_type
  const [by, setBy] = useState(todayISO(7))
  const today = todayISO()
  const in7 = todayISO(7)
  const in30 = todayISO(30)
  const sum = (test: (date: string) => boolean) => detail.batches.filter((b) => b.expiry_date && test(b.expiry_date)).reduce((s, b) => s + b.quantity, 0)
  const noDate = detail.batches.filter((b) => !b.expiry_date).reduce((s, b) => s + b.quantity, 0) + detail.unbatched_quantity
  const rows = [
    { label: 'Already expired', q: sum((d) => d < today), tone: 'out' },
    { label: 'Expires within 7 days', q: sum((d) => d >= today && d <= in7), tone: 'low' },
    { label: 'Expires in 8 to 30 days', q: sum((d) => d > in7 && d <= in30), tone: 'ok' },
    { label: 'Expires after 30 days', q: sum((d) => d > in30), tone: 'ok' },
    { label: 'No expiry date', q: noDate, tone: '' },
  ]
  const total = detail.stock.quantity_on_hand
  const byQty = by ? sum((d) => d <= by) : 0

  return (
    <section className="card stack">
      <h3>Stock by expiry</h3>
      <p className="expiry-total">
        <strong>{amount(u, total)}</strong> on hand in total
      </p>
      <ul className="rows">
        {rows.map((r) => (
          <li key={r.label}>
            <span>{r.label}</span>
            <span className="row-end">
              <span className="expiry-bar" aria-hidden><i className={r.tone} style={{ width: `${total > 0 ? (r.q / total) * 100 : 0}%` }} /></span>
              <strong>{amount(u, r.q)}</strong>
            </span>
          </li>
        ))}
      </ul>
      <div className="form-row">
        <label>
          Expiring on or before
          <input id="expiry-by" type="date" value={by} onChange={(e) => setBy(e.target.value)} />
        </label>
      </div>
      {by && (
        <p className="notice">
          <strong>{amount(u, byQty)}</strong> of {detail.product.name} expires on or before {day(by)}
          {total > 0 && ` (${Math.round((byQty / total) * 100)}% of the stock)`}.
        </p>
      )}
    </section>
  )
}

const REASONS = [
  { value: 'recount', label: 'Recount: the count was wrong' },
  { value: 'thawed', label: 'Thawed: write off as waste' },
  { value: 'expired', label: 'Expired: write off as waste' },
  { value: 'damaged', label: 'Damaged: write off as waste' },
]

/** BatchCorrectForm corrects one batch: a new count with its reason, a new expiry date, or both. */
function BatchCorrectForm({ sku, unitType, batch, onDone, onCancel }: { sku: string; unitType: UnitType; batch: StockDetail['batches'][number]; onDone: (d: StockDetail) => void; onCancel: () => void }) {
  const [count, setCount] = useState(unitType === 'weight_grams' ? String(batch.quantity / 1000) : String(batch.quantity))
  const [reason, setReason] = useState('recount')
  const [expiry, setExpiry] = useState(batch.expiry_date ?? '')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function save(e: FormEvent) {
    e.preventDefault()
    const counted = unitType === 'weight_grams' ? (count.trim() === '0' ? 0 : parseWeight(count, 'kg')) : /^\d{1,7}$/.test(count.trim()) ? Number(count) : null
    if (counted === null) {
      setError(unitType === 'weight_grams' ? 'Enter the weight in kg, such as 7.5, or 0.' : 'Enter a whole number of items, or 0.')
      return
    }
    const body: Record<string, unknown> = {}
    if (counted !== batch.quantity) {
      body.counted_quantity = counted
      body.reason = reason
    }
    if (expiry !== (batch.expiry_date ?? '')) {
      if (expiry) body.expiry_date = expiry
      else body.clear_expiry = true
    }
    if (Object.keys(body).length === 0) {
      setError('Change the count or the expiry date first.')
      return
    }
    setBusy(true)
    setError('')
    try {
      onDone(await ownerFetch<StockDetail>(`/api/v1/stock/${encodeURIComponent(sku)}/batches/${batch.id}`, { method: 'POST', body: JSON.stringify(body) }))
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="link-box stack" onSubmit={save}>
      <div className="form-row">
        <label>
          Counted now ({unitType === 'weight_grams' ? 'kg' : 'items'})
          <input id={`batch-count-${batch.id}`} inputMode="decimal" value={count} onChange={(e) => setCount(e.target.value)} />
        </label>
        <label>
          Why it changed
          <select id={`batch-reason-${batch.id}`} value={reason} onChange={(e) => setReason(e.target.value)}>
            {REASONS.map((r) => <option key={r.value} value={r.value}>{r.label}</option>)}
          </select>
        </label>
        <label>
          Expiry date
          <input id={`batch-expiry-${batch.id}`} type="date" value={expiry} onChange={(e) => setExpiry(e.target.value)} />
        </label>
      </div>
      {error && <p className="error" role="alert">{error}</p>}
      <div className="actions">
        <button type="button" onClick={onCancel}>Cancel</button>
        <button type="submit" className="primary" disabled={busy}>Save batch</button>
      </div>
    </form>
  )
}

/** AddExpiryForm gives stock with no batch, such as opening stock, an expiry date. */
function AddExpiryForm({ sku, unitType, max, onDone, onCancel }: { sku: string; unitType: UnitType; max: number; onDone: (d: StockDetail) => void; onCancel: () => void }) {
  const [quantity, setQuantity] = useState(unitType === 'weight_grams' ? String(max / 1000) : String(max))
  const [expiry, setExpiry] = useState('')
  const [batchNumber, setBatchNumber] = useState('')
  const [error, setError] = useState('')

  async function save(e: FormEvent) {
    e.preventDefault()
    const q = unitType === 'weight_grams' ? parseWeight(quantity, 'kg') : /^\d{1,7}$/.test(quantity.trim()) ? Number(quantity) : null
    if (!q || !expiry) {
      setError('Enter how much and its expiry date.')
      return
    }
    try {
      onDone(
        await ownerFetch<StockDetail>(`/api/v1/stock/${encodeURIComponent(sku)}/batches`, {
          method: 'POST',
          body: JSON.stringify({ quantity: q, expiry_date: expiry, ...(batchNumber.trim() ? { batch_number: batchNumber.trim() } : {}) }),
        }),
      )
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save.')
    }
  }

  return (
    <form className="link-box stack" onSubmit={save}>
      <div className="form-row">
        <label>
          How much ({unitType === 'weight_grams' ? 'kg' : 'items'})
          <input id="add-expiry-quantity" inputMode="decimal" value={quantity} onChange={(e) => setQuantity(e.target.value)} />
        </label>
        <label>
          Expiry date
          <input id="add-expiry-date" type="date" value={expiry} onChange={(e) => setExpiry(e.target.value)} required />
        </label>
        <label>
          Batch number (optional)
          <input id="add-expiry-batch" value={batchNumber} maxLength={60} onChange={(e) => setBatchNumber(e.target.value)} />
        </label>
      </div>
      {error && <p className="error" role="alert">{error}</p>}
      <div className="actions">
        <button type="button" onClick={onCancel}>Cancel</button>
        <button type="submit" className="primary">Save expiry date</button>
      </div>
    </form>
  )
}

/** EditProductForm changes a product's name, category, price, PLU, packs and barcodes, or stops selling it. */
function EditProductForm({ detail, onSaved, onCancel }: { detail: StockDetail; onSaved: (delisted: boolean) => void; onCancel: () => void }) {
  const p = detail.product
  const u = p.unit_type
  const [name, setName] = useState(p.name)
  const [category, setCategory] = useState(p.category)
  const [price, setPrice] = useState(String(p.unit_price_kobo / 100))
  const [plu, setPlu] = useState(p.plu ?? '')
  const [packs, setPacks] = useState(p.pack_sizes.map((s) => ({ name: s.name, size: u === 'weight_grams' ? String(s.quantity_or_grams / 1000) : String(s.quantity_or_grams) })))
  const [barcodes, setBarcodes] = useState(p.barcodes.map((b) => ({ code: b.gtin.replace(/^0+(?=\d{8})/, ''), pack: b.pack_name ?? '' })))
  const [confirmStop, setConfirmStop] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function patch(body: Record<string, unknown>, delisted: boolean) {
    setBusy(true)
    setError('')
    try {
      await ownerFetch(`/api/v1/products/${encodeURIComponent(p.sku)}`, { method: 'PATCH', body: JSON.stringify(body) })
      onSaved(delisted)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save.')
    } finally {
      setBusy(false)
    }
  }

  function save(e: FormEvent) {
    e.preventDefault()
    const priceKobo = parseNaira(price)
    if (priceKobo === null) {
      setError('Enter the selling price in naira, such as 8,500.')
      return
    }
    const packSizes: { name: string; quantity_or_grams: number }[] = []
    for (const pk of packs.filter((x) => x.name.trim())) {
      const size = u === 'weight_grams' ? parseWeight(pk.size, 'kg') : /^\d{1,6}$/.test(pk.size.trim()) ? Number(pk.size) : null
      if (!size) {
        setError(`Check the size of the pack "${pk.name}".`)
        return
      }
      packSizes.push({ name: pk.name.trim(), quantity_or_grams: size })
    }
    const codes = barcodes.filter((b) => b.code.trim())
    if (codes.some((b) => b.pack && !packSizes.some((pk) => pk.name === b.pack))) {
      setError('A barcode points to a pack that is no longer listed.')
      return
    }
    void patch(
      {
        name: name.trim(),
        category: category.trim(),
        unit_price_kobo: priceKobo,
        ...(u === 'weight_grams' ? (plu.trim() ? { plu: plu.trim() } : { clear_plu: true }) : {}),
        pack_sizes: packSizes,
        barcodes: codes.map((b) => ({ code: b.code.trim(), ...(b.pack ? { pack_name: b.pack } : {}) })),
      },
      false,
    )
  }

  return (
    <form className="card stack" onSubmit={save}>
      <h3>Edit product</h3>
      <div className="form-row">
        <label>
          Name
          <input id="edit-name" value={name} maxLength={120} onChange={(e) => setName(e.target.value)} required />
        </label>
        <label>
          Category
          <input id="edit-category" value={category} maxLength={60} onChange={(e) => setCategory(e.target.value)} required />
        </label>
        <label>
          {u === 'weight_grams' ? 'Selling price per kg (₦)' : 'Selling price per item (₦)'}
          <input id="edit-price" inputMode="decimal" value={price} onChange={(e) => setPrice(e.target.value)} required />
        </label>
        {u === 'weight_grams' && (
          <label>
            Scale PLU
            <input id="edit-plu" inputMode="numeric" maxLength={5} value={plu} onChange={(e) => setPlu(e.target.value.replace(/\D/g, ''))} />
          </label>
        )}
      </div>
      <p className="hint">The SKU ({p.sku}) and whether it is sold by weight can't change. A new price reaches the tills within an hour, or when they reload.</p>

      <h3>Packs</h3>
      {packs.map((pk, i) => (
        <div key={i} className="form-row edit-row">
          <label>
            Pack name
            <input aria-label={`Pack ${i + 1} name`} value={pk.name} maxLength={60} onChange={(e) => setPacks(packs.map((x, j) => (j === i ? { ...x, name: e.target.value } : x)))} />
          </label>
          <label>
            {u === 'weight_grams' ? 'Weight (kg)' : 'Items in it'}
            <input aria-label={`Pack ${i + 1} size`} inputMode="decimal" value={pk.size} onChange={(e) => setPacks(packs.map((x, j) => (j === i ? { ...x, size: e.target.value } : x)))} />
          </label>
          <button type="button" className="link" onClick={() => setPacks(packs.filter((_, j) => j !== i))}>Remove</button>
        </div>
      ))}
      <button type="button" className="link left" onClick={() => setPacks([...packs, { name: '', size: '' }])}>+ Add a pack</button>

      <h3>Barcodes</h3>
      {barcodes.map((b, i) => (
        <div key={i} className="form-row edit-row">
          <label>
            Barcode
            <input aria-label={`Barcode ${i + 1}`} inputMode="numeric" value={b.code} onChange={(e) => setBarcodes(barcodes.map((x, j) => (j === i ? { ...x, code: e.target.value.replace(/\D/g, '') } : x)))} />
          </label>
          <label>
            Scans as
            <select aria-label={`Barcode ${i + 1} pack`} value={b.pack} onChange={(e) => setBarcodes(barcodes.map((x, j) => (j === i ? { ...x, pack: e.target.value } : x)))}>
              <option value="">A single item</option>
              {packs.filter((pk) => pk.name.trim()).map((pk) => <option key={pk.name} value={pk.name.trim()}>{pk.name.trim()}</option>)}
            </select>
          </label>
          <button type="button" className="link" onClick={() => setBarcodes(barcodes.filter((_, j) => j !== i))}>Remove</button>
        </div>
      ))}
      <button type="button" className="link left" onClick={() => setBarcodes([...barcodes, { code: '', pack: '' }])}>+ Add a barcode</button>

      {error && <p className="error" role="alert">{error}</p>}
      <div className="actions">
        <button type="button" onClick={onCancel}>Cancel</button>
        <button type="submit" className="primary" disabled={busy}>Save changes</button>
      </div>

      {!confirmStop ? (
        <button type="button" className="danger-link left" onClick={() => setConfirmStop(true)}>Stop selling this product</button>
      ) : (
        <div className="link-box stack">
          <p>Stop selling {p.name}? It disappears from the tills and from this list. Its sales history and stock records stay.</p>
          <div className="actions">
            <button type="button" onClick={() => setConfirmStop(false)}>Keep selling</button>
            <button type="button" className="danger" disabled={busy} onClick={() => void patch({ is_active: false }, true)}>Yes, stop selling</button>
          </div>
        </div>
      )}
    </form>
  )
}

/** ProductDetail shows one product's stock, prices, batches by expiry and its recent stock changes. */
function ProductDetail({ sku, onBack }: { sku: string; onBack: () => void }) {
  const [d, setD] = useState<StockDetail | null>(null)
  const [error, setError] = useState('')
  const [editing, setEditing] = useState(false)
  const [saved, setSaved] = useState('')
  const [correcting, setCorrecting] = useState<number | null>(null)
  const [addingExpiry, setAddingExpiry] = useState(false)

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
      {saved && <p className="done" role="status">{saved}</p>}
      {editing ? (
        <EditProductForm
          detail={d}
          onCancel={() => setEditing(false)}
          onSaved={(delisted) => {
            if (delisted) {
              onBack()
              return
            }
            setEditing(false)
            setSaved('Saved.')
            load()
          }}
        />
      ) : (
        <div className="actions">
          <button type="button" onClick={() => { setSaved(''); setEditing(true) }}>Edit product</button>
        </div>
      )}

      {d.notes_to_check.length > 0 && <StockNotes sku={d.product.sku} unitType={u} notes={d.notes_to_check} onFixed={() => { setSaved('Fixed. Stock is up to date.'); load() }} />}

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

      <ExpiryBreakdown detail={d} />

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

      <SalePrices sku={d.product.sku} unitType={u} priceKobo={s.unit_price_kobo} promotions={d.product.promotions ?? []} onChanged={load} />

      <section className="card">
        <h3>Batches on hand</h3>
        <p className="hint">Stock is counted as sold from the batch that expires first. Correct a batch after a recount, or to write off thawed, expired or damaged stock.</p>
        {d.batches.length === 0 && d.unbatched_quantity === 0 ? (
          <p className="muted">No batches with stock left.</p>
        ) : (
          <ul className="rows batch-list">
            {d.batches.map((b) => (
              <li key={b.id}>
                <div className="batch-row">
                  <span>{b.expiry_date ? `Expires ${day(b.expiry_date)}` : 'No expiry date'}{b.batch_number && <span className="muted"> · {b.batch_number}</span>}</span>
                  <span className="row-end">
                    {amount(u, b.quantity)} <span className="muted">· in {day(b.received_at)}</span>
                    {correcting !== b.id && <button type="button" className="link" onClick={() => { setCorrecting(b.id); setAddingExpiry(false) }}>Correct</button>}
                  </span>
                </div>
                {correcting === b.id && (
                  <BatchCorrectForm
                    sku={d.product.sku}
                    unitType={u}
                    batch={b}
                    onCancel={() => setCorrecting(null)}
                    onDone={(next) => { setD(next); setCorrecting(null); setSaved('Batch corrected.') }}
                  />
                )}
              </li>
            ))}
            {d.unbatched_quantity > 0 && (
              <li>
                <div className="batch-row">
                  <span>No batch or expiry date <span className="muted">· such as opening stock</span></span>
                  <span className="row-end">
                    {amount(u, d.unbatched_quantity)}
                    {!addingExpiry && <button type="button" className="link" onClick={() => { setAddingExpiry(true); setCorrecting(null) }}>Add expiry date</button>}
                  </span>
                </div>
                {addingExpiry && (
                  <AddExpiryForm
                    sku={d.product.sku}
                    unitType={u}
                    max={d.unbatched_quantity}
                    onCancel={() => setAddingExpiry(false)}
                    onDone={(next) => { setD(next); setAddingExpiry(false); setSaved('Expiry date saved.') }}
                  />
                )}
              </li>
            )}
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
                <span>{MOVEMENTS[m.movement_type] ?? m.movement_type}{m.reason && <span className="muted"> · {m.reason}</span>} <span className="muted">· {m.by ? `by ${m.by}, ` : ''}{whenAt(m.at)}</span></span>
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
  const [by, setBy] = useState(todayISO(7))
  const [list, setList] = useState<StockList | null>(null)
  const [error, setError] = useState('')
  const [open, setOpen] = useState<string | null>(null)
  const [adding, setAdding] = useState(false)
  const [added, setAdded] = useState('')
  const latest = useRef(0)

  const load = useCallback(async (q: string, f: Filter, date: string) => {
    const id = ++latest.current
    try {
      const body = await ownerFetch<StockList>(`/api/v1/stock?filter=${f}&q=${encodeURIComponent(q)}${date ? `&by=${date}` : ''}`)
      if (id === latest.current) {
        setList(body)
        setError('')
      }
    } catch (err) {
      if (id === latest.current) setError(err instanceof Error ? err.message : 'Could not load stock.')
    }
  }, [])

  useEffect(() => {
    const timer = setTimeout(() => void load(query.trim(), filter, by), 250)
    return () => clearTimeout(timer)
  }, [query, filter, by, load])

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
            void load(query.trim(), filter, by)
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
          {list.to_check > 0 && (
            <button type="button" className="stat stat-alert" onClick={() => setFilter('check')}>
              <span className="stat-label">To check</span><strong>{list.to_check}</strong><span className="muted">sold with none in stock</span>
            </button>
          )}
        </section>
      )}

      <section className="card stack">
        <input type="search" aria-label="Search products" placeholder="Search by name, SKU or category" value={query} onChange={(e) => setQuery(e.target.value)} />
        <div className="choice" role="group" aria-label="Show">
          {FILTERS.map((f) => (
            <button key={f.key} type="button" className={filter === f.key ? 'active' : ''} aria-pressed={filter === f.key} onClick={() => setFilter(f.key)}>{f.label}</button>
          ))}
        </div>
        {filter === 'expiring' && (
          <label className="inline-date">
            Expiring on or before
            <input id="list-expiring-by" type="date" value={by} onChange={(e) => setBy(e.target.value)} />
          </label>
        )}
        {error && <p className="error" role="alert">{error}</p>}
        {list && list.items.length === 0 && <p className="muted">No products match.</p>}
        {list && list.items.length > 0 && (
          <ul className="stock-list">
            {list.items.map((it) => (
              <li key={it.sku}>
                <button type="button" onClick={() => setOpen(it.sku)}>
                  <span className="stock-name">
                    <strong>{it.name}</strong>
                    <span className="muted">
                      {it.category}
                      {filter === 'expiring' ? ` · ${amount(it.unit_type, it.expiring_quantity)} expires by ${day(list.expiring_by)}` : it.next_expiry && ` · next expiry ${day(it.next_expiry)}`}
                    </span>
                  </span>
                  <span className="stock-qty">
                    <strong>{amount(it.unit_type, it.quantity_on_hand)}</strong>
                    <span className={`status-pill ${it.status}`}>{STATUS_LABEL[it.status]}</span>
                    {it.notes_to_check > 0 && <span className="status-pill check">To check</span>}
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
