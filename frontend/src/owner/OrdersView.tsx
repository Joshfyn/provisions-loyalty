import { useCallback, useEffect, useMemo, useState } from 'react'

import { formatNaira, whenAt } from '../lib/money'
import { costUnit, countsInGrams, describeCount, parseCount, parseNaira, unitCostFromTotal, type UnitType } from '../lib/receiving'
import ProductSearch from '../receive/ProductSearch'
import type { FoundProduct } from '../receive/types'
import { ownerFetch } from './api'
import { FeedbackForm, NotesCard, TripSellers, VendorCard, type Feedback, type TripSeller, type Vendor } from './InboundExtras'
import TripView, { TripNew } from './TripView'

type Group = 'draft' | 'open' | 'done' | 'cancelled'

interface OrderSummary {
  id: string
  supplier: string
  reference: string | null
  status: string
  created_at: string
  ordered_at: string | null
  received_at: string | null
  received_by: string | null
  is_trip: boolean
  line_count: number
  total_cost_kobo: number
}

interface OrderLine {
  id: number
  sku: string
  name: string
  unit_type: UnitType
  pack_name: string | null
  quantity_ordered: number
  quantity_received: number
  unit_cost_kobo: number | null
  seller: string | null
  paid_kobo: number | null
}

interface Order {
  id: string
  supplier_id: number | null
  supplier: string
  reference: string | null
  status: string
  created_at: string
  lines: OrderLine[]
  receipts: { by: string; at: string }[]
  notes: string | null
  vendor: Vendor | null
  feedback: Feedback | null
  is_trip: boolean
  sellers?: TripSeller[]
}

interface Supplier {
  id: number
  name: string
  phone_number: string | null
  email: string | null
}

/** Row is one line of the inbound being written. Quantity is packs, items, or kg for a weighed item bought loose; paid is the naira paid for the whole line. */
interface Row {
  sku: string
  name: string
  unitType: UnitType
  packs: string[]
  packName: string | null
  quantity: string
  paid: string
}

const GROUPS: { key: Group; label: string }[] = [
  { key: 'open', label: 'Waiting for delivery' },
  { key: 'draft', label: 'Drafts and shopping lists' },
  { key: 'done', label: 'Received' },
  { key: 'cancelled', label: 'Cancelled' },
]

const STATUS: Record<string, string> = { draft: 'Draft', ordered: 'Sent', part_received: 'Part received', received: 'Received', cancelled: 'Cancelled' }

// TRIP_STATUS names a shopping trip's stages
const TRIP_STATUS: Record<string, string> = { draft: 'Shopping', ordered: 'Ready to receive', received: 'Received', cancelled: 'Cancelled' }

/** linePaid is what a line cost in all: what was paid for a trip line, otherwise the amount times the cost. */
function linePaid(l: OrderLine): number | null {
  if (l.paid_kobo !== null) return l.paid_kobo
  return l.unit_cost_kobo === null ? null : lineCost(l.unit_type, l.pack_name, l.quantity_ordered, l.unit_cost_kobo)
}

function day(iso: string): string {
  return new Date(iso).toLocaleDateString('en-NG', { day: 'numeric', month: 'short', year: 'numeric' })
}

/** lineCost is what a line costs: a loose weighed line counts grams at a cost per kg, like the server. */
function lineCost(unitType: UnitType, packName: string | null, quantity: number, costKobo: number): number {
  return countsInGrams(unitType, packName) ? Math.floor((quantity * costKobo + 500) / 1000) : quantity * costKobo
}

/** OrderForm writes a new inbound, or changes a draft, and saves it as a draft or sends it to the vendor. */
function OrderForm({ draft, onDone, onCancel }: { draft?: Order; onDone: (id: string) => void; onCancel: () => void }) {
  const [suppliers, setSuppliers] = useState<Supplier[]>([])
  const [supplierID, setSupplierID] = useState(draft ? String(draft.supplier_id) : '')
  const [newSupplier, setNewSupplier] = useState<{ name: string; phone: string; email: string } | null>(null)
  const [reference, setReference] = useState(draft?.reference ?? '')
  const [notes, setNotes] = useState('')
  const [rows, setRows] = useState<Row[]>(
    () =>
      draft?.lines.map((l) => ({
        sku: l.sku,
        name: l.name,
        unitType: l.unit_type,
        packs: l.pack_name ? [l.pack_name] : [],
        packName: l.pack_name,
        quantity: countsInGrams(l.unit_type, l.pack_name) ? String(l.quantity_ordered / 1000) : String(l.quantity_ordered),
        paid: l.unit_cost_kobo === null ? '' : String(lineCost(l.unit_type, l.pack_name, l.quantity_ordered, l.unit_cost_kobo) / 100),
      })) ?? [],
  )
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const loadSuppliers = useCallback(async () => {
    const body = await ownerFetch<{ suppliers: Supplier[] }>('/api/v1/suppliers')
    setSuppliers(body.suppliers)
    return body.suppliers
  }, [])

  useEffect(() => {
    void loadSuppliers().catch(() => setSuppliers([]))
  }, [loadSuppliers])

  function add(p: FoundProduct) {
    if (rows.some((r) => r.sku === p.sku)) {
      setError(`${p.name} is already on this inbound.`)
      return
    }
    setError('')
    const packs = p.pack_sizes.map((s) => s.name)
    setRows((r) => [...r, { sku: p.sku, name: p.name, unitType: p.unit_type, packs, packName: packs[0] ?? null, quantity: '', paid: '' }])
  }

  function update(i: number, patch: Partial<Row>) {
    setRows((r) => r.map((x, j) => (j === i ? { ...x, ...patch } : x)))
  }

  // the owner types what was paid for each line; the cost per kg, pack or item is worked out from it
  const parsed = rows.map((r) => {
    const quantity = parseCount(r.quantity, r.unitType, r.packName)
    const paid = parseNaira(r.paid)
    const cost = quantity !== null && paid !== null ? unitCostFromTotal(paid, quantity, r.unitType, r.packName) : null
    return { row: r, quantity, cost, total: paid }
  })
  const total = parsed.reduce((sum, p) => sum + (p.total ?? 0), 0)

  async function addSupplier() {
    if (!newSupplier?.name.trim()) {
      setError('Give the vendor a name.')
      return
    }
    try {
      const created = await ownerFetch<Supplier>('/api/v1/suppliers', {
        method: 'POST',
        body: JSON.stringify({
          name: newSupplier.name.trim(),
          ...(newSupplier.phone.trim() ? { phone_number: newSupplier.phone.trim() } : {}),
          ...(newSupplier.email.trim() ? { email: newSupplier.email.trim() } : {}),
        }),
      })
      await loadSuppliers()
      setSupplierID(String(created.id))
      setNewSupplier(null)
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not add the vendor.')
    }
  }

  async function save(send: boolean) {
    setError('')
    if (!supplierID) {
      setError('Pick the vendor for this inbound.')
      return
    }
    if (parsed.length === 0) {
      setError('Add at least one item.')
      return
    }
    const bad = parsed.find((p) => p.quantity === null || p.cost === null)
    if (bad) {
      setError(`Check the amount bought and what you paid for ${bad.row.name}.`)
      return
    }
    const lines = parsed.map((p) => ({
      sku: p.row.sku,
      quantity_ordered: p.quantity,
      unit_cost_kobo: p.cost,
      ...(p.row.packName ? { pack_name: p.row.packName } : {}),
    }))
    setBusy(true)
    try {
      let id = draft?.id
      if (id) {
        await ownerFetch(`/api/v1/purchase-orders/${id}/lines`, { method: 'PUT', body: JSON.stringify({ lines }) })
      } else {
        const created = await ownerFetch<Order>('/api/v1/purchase-orders', {
          method: 'POST',
          body: JSON.stringify({
            supplier_id: Number(supplierID),
            ...(reference.trim() ? { reference: reference.trim() } : {}),
            ...(notes.trim() ? { notes: notes.trim() } : {}),
            lines,
          }),
        })
        id = created.id
      }
      if (send) {
        await ownerFetch(`/api/v1/purchase-orders/${id}/order`, { method: 'POST' })
      }
      onDone(id)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save the inbound.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="card stack">
      <div className="title-row">
        <button type="button" className="link" onClick={onCancel}>← Inbound</button>
        <h2>{draft ? 'Change draft inbound' : 'New inbound'}</h2>
      </div>

      <div className="form-row">
        <label>
          Vendor
          <select id="order-supplier" value={supplierID} disabled={!!draft} onChange={(e) => setSupplierID(e.target.value)}>
            <option value="">Pick a vendor</option>
            {suppliers.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </select>
        </label>
        <label>
          Reference (optional)
          <input id="order-reference" value={reference} maxLength={60} disabled={!!draft} onChange={(e) => setReference(e.target.value)} />
        </label>
      </div>
      {(() => {
        const picked = suppliers.find((s) => String(s.id) === supplierID)
        return picked && (picked.phone_number || picked.email) ? (
          <p className="muted">Contact: {[picked.phone_number, picked.email].filter(Boolean).join(' · ')}</p>
        ) : null
      })()}
      {!draft && !newSupplier && <button type="button" className="link left" onClick={() => setNewSupplier({ name: '', phone: '', email: '' })}>+ New vendor</button>}
      {newSupplier && (
        <div className="link-box stack">
          <div className="form-row">
            <label>
              Vendor name
              <input id="supplier-name" value={newSupplier.name} maxLength={120} onChange={(e) => setNewSupplier({ ...newSupplier, name: e.target.value })} />
            </label>
            <label>
              Phone
              <input id="supplier-phone" inputMode="tel" value={newSupplier.phone} onChange={(e) => setNewSupplier({ ...newSupplier, phone: e.target.value })} />
            </label>
            <label>
              Email
              <input id="supplier-email" type="email" value={newSupplier.email} onChange={(e) => setNewSupplier({ ...newSupplier, email: e.target.value })} />
            </label>
          </div>
          <p className="hint">Give a phone number or an email, so you can reach the vendor.</p>
          <div className="actions">
            <button type="button" onClick={() => setNewSupplier(null)}>Cancel</button>
            <button type="button" className="primary" onClick={() => void addSupplier()}>Add vendor</button>
          </div>
        </div>
      )}

      <h3>Items</h3>
      <ProductSearch label="Add an item" onPick={add} />
      <ul className="receive-lines">
        {parsed.map((p, i) => {
          const r = p.row
          const grams = countsInGrams(r.unitType, r.packName)
          return (
            <li key={r.sku} className="receive-line">
              <div className="line-head">
                <strong>{r.name}</strong>
                <span className="row-end">
                  {p.total !== null && <span>{formatNaira(p.total)}</span>}
                  <button type="button" className="link" onClick={() => setRows((x) => x.filter((_, j) => j !== i))}>Remove</button>
                </span>
              </div>
              <div className="line-inputs">
                <label>
                  Bought as
                  <select value={r.packName ?? ''} onChange={(e) => update(i, { packName: e.target.value || null })}>
                    {r.packs.map((name) => <option key={name} value={name}>{name}</option>)}
                    <option value="">{r.unitType === 'weight_grams' ? 'Loose, by weight' : 'Single items'}</option>
                  </select>
                </label>
                <label>
                  {grams ? 'Weight (kg)' : r.packName ? `Number of ${r.packName}` : 'Number of items'}
                  <input inputMode={grams ? 'decimal' : 'numeric'} value={r.quantity} onChange={(e) => update(i, { quantity: e.target.value })} />
                </label>
                <label>
                  Total paid (₦)
                  <input inputMode="decimal" value={r.paid} onChange={(e) => update(i, { paid: e.target.value })} />
                  {p.cost !== null && (
                    <span className="muted cost-each">= {formatNaira(p.cost)} per {costUnit(r.unitType, r.packName)}</span>
                  )}
                </label>
              </div>
            </li>
          )
        })}
      </ul>
      {rows.length > 0 && (
        <p className="order-total">
          Total <strong>{formatNaira(total)}</strong>
        </p>
      )}

      {!draft && (
        <label>
          Notes (optional)
          <textarea id="new-inbound-notes" rows={2} maxLength={1000} value={notes} onChange={(e) => setNotes(e.target.value)} placeholder="Such as: pay on delivery" />
        </label>
      )}

      {error && <p className="error" role="alert">{error}</p>}
      <div className="actions">
        <button type="button" disabled={busy} onClick={() => void save(false)}>Save as draft</button>
        <button type="button" className="primary" disabled={busy} onClick={() => void save(true)}>Send to vendor</button>
      </div>
      <p className="hint">Enter what you paid for each item; the cost per kg, pack or item is worked out for you. A sent inbound shows on the receiving screen, so staff can count the delivery against it. Its costs are already known, so it only comes back to you if more arrives than you ordered.</p>
    </section>
  )
}

interface Suggestion {
  id: number
  sku: string
  name: string
  unit_type: UnitType
  supplier: string
  pack_name: string | null
  pack_quantity: number
  sold_28d: number
  on_hand: number
  packs: number
}

/** Suggestions shows what the system thinks should be ordered, from sales, lead time and low levels, and turns one into a draft. */
function Suggestions({ onDraft }: { onDraft: (id: string) => void }) {
  const [list, setList] = useState<Suggestion[] | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    try {
      setList((await ownerFetch<{ suggestions: Suggestion[] }>('/api/v1/reorder-suggestions')).suggestions)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load suggestions.')
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  async function build() {
    setBusy(true)
    setError('')
    try {
      await ownerFetch('/api/v1/reorder-suggestions/build', { method: 'POST' })
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not work out suggestions.')
    } finally {
      setBusy(false)
    }
  }

  async function accept(s: Suggestion) {
    setBusy(true)
    setError('')
    try {
      const body = await ownerFetch<{ purchase_order: { id: string } }>(`/api/v1/reorder-suggestions/${s.id}/accept`, { method: 'POST' })
      onDraft(body.purchase_order.id)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not make the inbound.')
      setBusy(false)
    }
  }

  const amount = (u: UnitType, q: number) => (u === 'weight_grams' ? `${q / 1000} kg` : `${q}`)

  return (
    <section className="card stack">
      <div className="line-head">
        <h3>Suggested inbound</h3>
        <button type="button" disabled={busy} onClick={() => void build()}>{busy ? 'Working…' : 'Work out suggestions'}</button>
      </div>
      <p className="hint">Worked out from the last 28 days of sales, each vendor's delivery time and the low levels you set. Only items with a low level and a vendor get suggestions.</p>
      {error && <p className="error" role="alert">{error}</p>}
      {list && list.length === 0 && <p className="muted">Nothing to suggest right now.</p>}
      {list && list.length > 0 && (
        <ul className="rows">
          {list.map((s) => (
            <li key={s.id}>
              <span>
                <strong>{s.name}</strong>
                <span className="muted">
                  {' · '}
                  {s.pack_name ? `${s.packs} × ${s.pack_name}` : amount(s.unit_type, s.packs * s.pack_quantity)} from {s.supplier} · {amount(s.unit_type, s.on_hand)} on hand · {amount(s.unit_type, s.sold_28d)} sold in 28 days
                </span>
              </span>
              <button type="button" className="link" disabled={busy} onClick={() => void accept(s)}>Make draft inbound</button>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

/** OrderDetail shows one order with what has arrived, and lets the owner change or send a draft. */
function OrderDetail({ id, onBack, onEdit }: { id: string; onBack: () => void; onEdit: (order: Order) => void }) {
  const [order, setOrder] = useState<Order | null>(null)
  const [error, setError] = useState('')
  const [confirmCancel, setConfirmCancel] = useState(false)

  const load = useCallback(() => {
    ownerFetch<Order>(`/api/v1/purchase-orders/${id}`)
      .then(setOrder)
      .catch((err) => setError(err instanceof Error ? err.message : 'Could not load the inbound.'))
  }, [id])

  useEffect(() => load(), [load])

  const total = useMemo(
    () => order?.lines.reduce((sum, l) => sum + (linePaid(l) ?? 0), 0) ?? 0,
    [order],
  )

  async function cancel() {
    try {
      await ownerFetch(`/api/v1/purchase-orders/${id}/cancel`, { method: 'POST' })
      setConfirmCancel(false)
      load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not cancel the inbound.')
    }
  }

  async function send() {
    try {
      await ownerFetch(`/api/v1/purchase-orders/${id}/order`, { method: 'POST' })
      load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not send the inbound.')
    }
  }

  if (error) return <p className="error" role="alert">{error}</p>
  if (!order) return <p className="muted">Loading…</p>

  return (
    <section className="card stack">
      <div className="title-row">
        <button type="button" className="link" onClick={onBack}>← Inbound</button>
        <h2>{order.is_trip ? 'Shopping trip' : order.supplier}</h2>
        <span className={`status-pill ${order.status === 'received' ? 'ok' : order.status === 'cancelled' ? 'out' : 'low'}`}>{(order.is_trip ? TRIP_STATUS : STATUS)[order.status] ?? order.status}</span>
      </div>
      <p className="muted">
        Made {day(order.created_at)}
        {order.reference && ` · Ref ${order.reference}`}
      </p>
      {order.receipts.length > 0 && (
        <ul className="receipts">
          {order.receipts.map((r, i) => (
            <li key={i}>Received by <strong>{r.by}</strong>, {whenAt(r.at)}</li>
          ))}
        </ul>
      )}
      {order.supplier_id !== null && order.vendor && <VendorCard supplierID={order.supplier_id} name={order.supplier} vendor={order.vendor} onChanged={load} />}
      <table className="inbound-lines">
        <thead>
          <tr>
            <th>Item</th>
            {order.is_trip && <th>Seller</th>}
            <th>Amount</th>
            {order.status !== 'draft' && <th>Received</th>}
            <th>Cost price</th>
            <th>Total</th>
          </tr>
        </thead>
        <tbody>
          {order.lines.map((l) => (
            <tr key={l.id}>
              <td>{l.name}</td>
              {order.is_trip && <td>{l.seller ?? <span className="muted">Not named</span>}</td>}
              <td>{describeCount(l.quantity_ordered, l.unit_type, l.pack_name)}</td>
              {order.status !== 'draft' && <td>{describeCount(l.quantity_received, l.unit_type, l.pack_name)}</td>}
              <td>{l.unit_cost_kobo === null ? '' : `${formatNaira(l.unit_cost_kobo)} per ${costUnit(l.unit_type, l.pack_name)}`}</td>
              <td>{linePaid(l) === null ? <span className="muted">Not priced yet</span> : formatNaira(linePaid(l) ?? 0)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="order-total">
        Total <strong>{formatNaira(total)}</strong>
      </p>
      {order.status === 'draft' && order.lines.some((l) => !l.unit_cost_kobo) && (
        <p className="notice">Some costs are ₦0, because this vendor has no earlier price for them. Tap Change to enter what you paid before sending.</p>
      )}
      {order.status === 'draft' && (
        <div className="actions">
          <button type="button" onClick={() => onEdit(order)}>Change</button>
          <button type="button" className="primary" onClick={() => void send()}>Send to vendor</button>
        </div>
      )}
      {(order.status === 'ordered' || order.status === 'part_received') && <p className="hint">Staff receive this inbound on the receiving screen when it arrives.</p>}
      <NotesCard orderID={order.id} notes={order.notes} onChanged={load} />
      {order.is_trip && <TripSellers orderID={order.id} sellers={order.sellers ?? []} canRate={order.status !== 'draft'} onChanged={load} />}
      {order.status !== 'draft' && order.supplier_id !== null && (
        <FeedbackForm key={`fb-${order.feedback?.updated_at ?? ''}`} orderID={order.id} feedback={order.feedback} onChanged={load} />
      )}
      {(order.status === 'draft' || order.status === 'ordered') && !confirmCancel && (
        <div className="actions">
          <button type="button" className="danger-link" onClick={() => setConfirmCancel(true)}>Cancel inbound</button>
        </div>
      )}
      {confirmCancel && (
        <div className="link-box stack">
          <p>Cancel this inbound? It leaves the receiving screen, and nothing can be received against it.</p>
          <div className="actions">
            <button type="button" onClick={() => setConfirmCancel(false)}>Keep it</button>
            <button type="button" className="danger" onClick={() => void cancel()}>Yes, cancel</button>
          </div>
        </div>
      )}
    </section>
  )
}

/** OrdersView is the Inbound page: it lists what is coming in from vendors and lets the owner write, change and send it. */
export default function OrdersView() {
  const [group, setGroup] = useState<Group>('open')
  const [orders, setOrders] = useState<OrderSummary[] | null>(null)
  const [view, setView] = useState<
    { kind: 'list' } | { kind: 'new' } | { kind: 'trip-new' } | { kind: 'trip'; id: string } | { kind: 'edit'; order: Order } | { kind: 'detail'; id: string }
  >({ kind: 'list' })
  const [error, setError] = useState('')

  const load = useCallback(async (g: Group) => {
    try {
      setOrders((await ownerFetch<{ orders: OrderSummary[] }>(`/api/v1/purchase-orders?status=${g}`)).orders)
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load inbound.')
    }
  }, [])

  useEffect(() => {
    if (view.kind === 'list') void load(group)
  }, [group, view, load])

  if (view.kind === 'new' || view.kind === 'edit') {
    return (
      <main className="owner-pad dashboard">
        <OrderForm draft={view.kind === 'edit' ? view.order : undefined} onCancel={() => setView({ kind: 'list' })} onDone={(id) => setView({ kind: 'detail', id })} />
      </main>
    )
  }
  if (view.kind === 'trip-new') {
    return (
      <main className="owner-pad dashboard">
        <TripNew onCancel={() => setView({ kind: 'list' })} onCreated={(id) => setView({ kind: 'trip', id })} />
      </main>
    )
  }
  if (view.kind === 'trip') {
    return (
      <main className="owner-pad dashboard">
        <TripView id={view.id} onBack={() => setView({ kind: 'list' })} onSent={() => setView({ kind: 'detail', id: view.id })} />
      </main>
    )
  }
  if (view.kind === 'detail') {
    return (
      <main className="owner-pad dashboard">
        <OrderDetail id={view.id} onBack={() => setView({ kind: 'list' })} onEdit={(order) => setView({ kind: 'edit', order })} />
      </main>
    )
  }

  return (
    <main className="owner-pad dashboard">
      <div className="actions">
        <button type="button" className="primary" onClick={() => setView({ kind: 'trip-new' })}>+ New shopping list</button>
        <button type="button" onClick={() => setView({ kind: 'new' })}>+ Order from a vendor</button>
      </div>
      <section className="card stack">
        <div className="choice" role="group" aria-label="Show">
          {GROUPS.map((g) => (
            <button key={g.key} type="button" className={group === g.key ? 'active' : ''} aria-pressed={group === g.key} onClick={() => setGroup(g.key)}>{g.label}</button>
          ))}
        </div>
        {error && <p className="error" role="alert">{error}</p>}
        {orders && orders.length === 0 && <p className="muted">Nothing here.</p>}
        {orders && orders.length > 0 && (
          <ul className="stock-list" aria-label="Inbound">
            {orders.map((o) => (
              <li key={o.id}>
                <button type="button" onClick={() => setView(o.is_trip && o.status === 'draft' ? { kind: 'trip', id: o.id } : { kind: 'detail', id: o.id })}>
                  <span className="stock-name">
                    <strong>{o.supplier}</strong>
                    <span className="muted">
                      {day(o.created_at)} · {o.line_count} {o.line_count === 1 ? 'item' : 'items'}
                      {o.reference && ` · Ref ${o.reference}`}
                      {o.received_by && ` · received by ${o.received_by}`}
                    </span>
                  </span>
                  <span className="stock-qty"><span className={`status-pill ${o.status === 'received' ? 'ok' : o.status === 'cancelled' ? 'out' : 'low'}`}>{(o.is_trip ? TRIP_STATUS : STATUS)[o.status] ?? o.status}</span></span>
                  <span className="stock-value">{formatNaira(o.total_cost_kobo)}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>
      <Suggestions onDraft={(id) => setView({ kind: 'detail', id })} />
    </main>
  )
}
