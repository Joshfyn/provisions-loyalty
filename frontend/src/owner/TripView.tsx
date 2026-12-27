import { useCallback, useEffect, useState } from 'react'

import { formatNaira } from '../lib/money'
import { costUnit, countsInGrams, describeCount, parseCount, parseNaira, unitCostFromTotal, type UnitType } from '../lib/receiving'
import ProductSearch from '../receive/ProductSearch'
import { searchProducts } from '../receive/search'
import type { FoundProduct } from '../receive/types'
import { OwnerAPIError, ownerFetch } from './api'
import { NotesCard } from './InboundExtras'

/** TripLine is one item on a shopping list: planned, bought, or not found. Quantities are packs, items, or grams when weighed loose. */
export interface TripLine {
  id: number
  sku: string
  name: string
  unit_type: UnitType
  pack_name: string | null
  quantity_ordered: number
  quantity_received: number
  unit_cost_kobo: number | null
  supplier_id: number | null
  seller: string | null
  planned_quantity: number | null
  paid_kobo: number | null
  bought_at: string | null
  not_found: boolean
  // pending is set on a line added on this phone that hasn't reached the server yet
  pending?: boolean
}

/** Trip is a shopping list as the owner works through it. */
export interface Trip {
  id: string
  status: string
  created_at: string
  notes: string | null
  lines: TripLine[]
}

interface Seller {
  id: number
  name: string
}

/** QueuedCall is a change made on the phone, kept until the server has it. */
interface QueuedCall {
  method: string
  path: string
  body?: unknown
}

const cacheKey = (id: string) => `trip:${id}`
const queueKey = (id: string) => `trip-queue:${id}`

function readJSON<T>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(key)
    return raw ? (JSON.parse(raw) as T) : fallback
  } catch {
    return fallback
  }
}

function writeJSON(key: string, value: unknown) {
  try {
    localStorage.setItem(key, JSON.stringify(value))
  } catch {
    // storage full or blocked: the change still goes to the server when it can
  }
}

interface FeedProduct {
  sku: string
  name: string
  unit_type: UnitType
  is_active: boolean
  pack_sizes: { id: number; name: string; quantity_or_grams: number }[]
  barcodes: { gtin: string; pack_name: string | null }[]
}

const productsKey = 'trip-products'

/** saveProductsForOffline keeps the product list on the phone, so items can be found at the market with no signal. */
async function saveProductsForOffline() {
  try {
    const body = await ownerFetch<{ products: FeedProduct[] }>('/api/v1/products?limit=500')
    writeJSON(productsKey, body.products.filter((p) => p.is_active))
  } catch {
    // keep the last copy
  }
}

/** tripSearch searches the server, and the copy on the phone when there is no connection. */
async function tripSearch(query: string): Promise<FoundProduct[]> {
  try {
    return await searchProducts(query)
  } catch (err) {
    if (err instanceof OwnerAPIError) throw err
    const text = query.trim().toLowerCase()
    return readJSON<FeedProduct[]>(productsKey, [])
      .filter((p) => p.name.toLowerCase().includes(text) || p.sku.toLowerCase().includes(text) || p.barcodes.some((b) => b.gtin === query.trim()))
      .slice(0, 20)
      .map((p) => ({
        sku: p.sku,
        name: p.name,
        unit_type: p.unit_type,
        pack_sizes: p.pack_sizes,
        matched_pack: p.barcodes.find((b) => b.gtin === query.trim())?.pack_name ?? null,
      }))
  }
}

/** lineState is where an item is on the list. */
function lineState(l: TripLine): 'bought' | 'not_found' | 'to_buy' {
  if (l.not_found) return 'not_found'
  return l.bought_at ? 'bought' : 'to_buy'
}

/** amountText turns a line quantity into what the owner types: kg for weighed loose, otherwise a count. */
function amountText(l: { unit_type: UnitType; pack_name: string | null }, q: number): string {
  return countsInGrams(l.unit_type, l.pack_name) ? String(q / 1000) : String(q)
}

function amountLabel(unitType: UnitType, packName: string | null): string {
  if (countsInGrams(unitType, packName)) return 'Amount (kg)'
  return packName ? `Number of ${packName}` : 'Number of items'
}

/** BuyForm takes what was bought for one item: the amount, the total paid, and the seller. */
function BuyForm({
  unitType,
  packName,
  initialAmount,
  initialPaid,
  initialSeller,
  sellers,
  onSave,
  onCancel,
  onNewSeller,
}: {
  unitType: UnitType
  packName: string | null
  initialAmount: string
  initialPaid: string
  initialSeller: number | null
  sellers: Seller[]
  onSave: (quantity: number, paidKobo: number, sellerID: number | null) => void
  onCancel: () => void
  onNewSeller: () => void
}) {
  const [amount, setAmount] = useState(initialAmount)
  const [paid, setPaid] = useState(initialPaid)
  const [seller, setSeller] = useState(initialSeller ? String(initialSeller) : '')
  const [error, setError] = useState('')
  const quantity = parseCount(amount, unitType, packName)
  const paidKobo = parseNaira(paid)
  const each = quantity !== null && paidKobo !== null ? unitCostFromTotal(paidKobo, quantity, unitType, packName) : null

  function save() {
    if (quantity === null) {
      setError('Enter the amount you bought.')
      return
    }
    if (paidKobo === null) {
      setError('Enter what you paid for all of it.')
      return
    }
    onSave(quantity, paidKobo, seller ? Number(seller) : null)
  }

  return (
    <div className="buy-form stack">
      <div className="form-row">
        <label>
          {amountLabel(unitType, packName)}
          <input className="buy-amount" inputMode={countsInGrams(unitType, packName) ? 'decimal' : 'numeric'} value={amount} onChange={(e) => setAmount(e.target.value)} />
        </label>
        <label>
          Total paid (₦)
          <input className="buy-paid" inputMode="decimal" value={paid} onChange={(e) => setPaid(e.target.value)} autoFocus />
        </label>
      </div>
      {each !== null && <p className="muted cost-each">= {formatNaira(each)} per {costUnit(unitType, packName)}</p>}
      <label>
        Seller (optional)
        <select className="buy-seller" value={seller} onChange={(e) => setSeller(e.target.value)}>
          <option value="">Not named</option>
          {sellers.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
        </select>
      </label>
      <button type="button" className="link left" onClick={onNewSeller}>+ New seller</button>
      {error && <p className="error" role="alert">{error}</p>}
      <div className="actions">
        <button type="button" onClick={onCancel}>Cancel</button>
        <button type="button" className="primary" onClick={save}>Save</button>
      </div>
    </div>
  )
}

/** NewSellerForm adds a vendor met at the market, with a phone or email to reach them. */
function NewSellerForm({ onAdded, onCancel }: { onAdded: (s: Seller) => void; onCancel: () => void }) {
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  const [email, setEmail] = useState('')
  const [error, setError] = useState('')

  async function add() {
    setError('')
    try {
      const created = await ownerFetch<Seller>('/api/v1/suppliers', {
        method: 'POST',
        body: JSON.stringify({ name: name.trim(), ...(phone.trim() ? { phone_number: phone.trim() } : {}), ...(email.trim() ? { email: email.trim() } : {}) }),
      })
      onAdded(created)
    } catch (err) {
      setError(err instanceof OwnerAPIError ? err.message : 'No connection. Add the seller when you are back online.')
    }
  }

  return (
    <div className="link-box stack">
      <label>
        Seller name
        <input id="seller-name" value={name} maxLength={120} onChange={(e) => setName(e.target.value)} />
      </label>
      <div className="form-row">
        <label>
          Phone
          <input id="seller-phone" inputMode="tel" value={phone} onChange={(e) => setPhone(e.target.value)} />
        </label>
        <label>
          Email
          <input id="seller-email" type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
        </label>
      </div>
      {error && <p className="error" role="alert">{error}</p>}
      <div className="actions">
        <button type="button" onClick={onCancel}>Cancel</button>
        <button type="button" className="primary" onClick={() => void add()}>Add seller</button>
      </div>
    </div>
  )
}

/**
 * TripView is a shopping list on the owner's phone at the market. Each item is ticked off as bought (amount,
 * total paid, seller) or not found, and extras can be added. Changes made with no connection are kept on the
 * phone and sent when it is back online. Send to receiving hands it to staff to count.
 */
export default function TripView({ id, onBack, onSent }: { id: string; onBack: () => void; onSent: () => void }) {
  const [trip, setTrip] = useState<Trip | null>(() => readJSON<Trip | null>(cacheKey(id), null))
  const [queue, setQueue] = useState<QueuedCall[]>(() => readJSON<QueuedCall[]>(queueKey(id), []))
  const [sellers, setSellers] = useState<Seller[]>([])
  const [editing, setEditing] = useState<number | null>(null)
  const [adding, setAdding] = useState<{ product: FoundProduct; mode: 'plan' | 'bought'; packName: string | null; amount: string } | null>(null)
  const [newSeller, setNewSeller] = useState(false)
  const [confirmSend, setConfirmSend] = useState(false)
  const [confirmCancel, setConfirmCancel] = useState(false)
  const [error, setError] = useState('')
  const [offline, setOffline] = useState(false)

  const keep = useCallback(
    (t: Trip) => {
      setTrip(t)
      writeJSON(cacheKey(id), t)
    },
    [id],
  )

  // flush sends queued changes in order; it stops at the first one that can't reach the server
  const flush = useCallback(async () => {
    let pending = readJSON<QueuedCall[]>(queueKey(id), [])
    while (pending.length > 0) {
      const call = pending[0]
      try {
        const t = await ownerFetch<Trip>(call.path, { method: call.method, body: call.body === undefined ? undefined : JSON.stringify(call.body) })
        keep(t)
      } catch (err) {
        if (!(err instanceof OwnerAPIError)) {
          setOffline(true)
          return
        }
        setError(`A change could not be saved: ${err.message}`)
      }
      pending = pending.slice(1)
      writeJSON(queueKey(id), pending)
      setQueue(pending)
    }
    setOffline(false)
  }, [id, keep])

  const load = useCallback(async () => {
    await flush()
    if (readJSON<QueuedCall[]>(queueKey(id), []).length > 0) return
    try {
      keep(await ownerFetch<Trip>(`/api/v1/purchase-orders/${id}`))
    } catch (err) {
      if (!(err instanceof OwnerAPIError)) setOffline(true)
      else setError(err.message)
    }
  }, [flush, id, keep])

  useEffect(() => {
    void load()
    void saveProductsForOffline()
    ownerFetch<{ suppliers: Seller[] }>('/api/v1/suppliers')
      .then((b) => {
        setSellers(b.suppliers)
        writeJSON('trip-sellers', b.suppliers)
      })
      .catch(() => setSellers(readJSON<Seller[]>('trip-sellers', [])))
    const online = () => void flush()
    window.addEventListener('online', online)
    return () => window.removeEventListener('online', online)
  }, [load, flush])

  // change applies a change on the phone at once, queues it for the server, and tries to send it
  function change(call: QueuedCall, update: (t: Trip) => Trip) {
    if (!trip) return
    keep(update(trip))
    const next = [...readJSON<QueuedCall[]>(queueKey(id), []), call]
    writeJSON(queueKey(id), next)
    setQueue(next)
    void flush()
  }

  function setLine(l: TripLine, state: 'bought' | 'not_found' | 'to_buy', buy?: { quantity: number; paid: number; seller: number | null }) {
    setEditing(null)
    const body = state === 'bought' && buy ? { state, bought: { quantity: buy.quantity, paid_kobo: buy.paid, ...(buy.seller ? { supplier_id: buy.seller } : {}) } } : { state }
    change({ method: 'PUT', path: `/api/v1/purchase-orders/${id}/trip-lines/${l.id}`, body }, (t) => ({
      ...t,
      lines: t.lines.map((x) => {
        if (x.id !== l.id) return x
        if (state === 'bought' && buy) {
          return {
            ...x,
            quantity_ordered: buy.quantity,
            paid_kobo: buy.paid,
            unit_cost_kobo: unitCostFromTotal(buy.paid, buy.quantity, x.unit_type, x.pack_name),
            supplier_id: buy.seller,
            seller: sellers.find((s) => s.id === buy.seller)?.name ?? null,
            bought_at: new Date().toISOString(),
            not_found: false,
          }
        }
        return { ...x, quantity_ordered: x.planned_quantity ?? x.quantity_ordered, paid_kobo: null, unit_cost_kobo: null, bought_at: null, not_found: state === 'not_found' }
      }),
    }))
  }

  function remove(l: TripLine) {
    change({ method: 'DELETE', path: `/api/v1/purchase-orders/${id}/trip-lines/${l.id}` }, (t) => ({ ...t, lines: t.lines.filter((x) => x.id !== l.id) }))
  }

  function addLine(buy?: { quantity: number; paid: number; seller: number | null }) {
    if (!adding) return
    const { product, packName } = adding
    const planned = buy ? null : parseCount(adding.amount, product.unit_type, packName)
    if (!buy && planned === null) {
      setError('Enter how much you plan to buy.')
      return
    }
    setError('')
    const key = crypto.randomUUID()
    const body = {
      client_key: key,
      sku: product.sku,
      ...(packName ? { pack_name: packName } : {}),
      ...(buy ? { bought: { quantity: buy.quantity, paid_kobo: buy.paid, ...(buy.seller ? { supplier_id: buy.seller } : {}) } } : { planned_quantity: planned }),
    }
    const line: TripLine = {
      id: -Date.now(),
      sku: product.sku,
      name: product.name,
      unit_type: product.unit_type,
      pack_name: packName,
      quantity_ordered: buy ? buy.quantity : planned!,
      quantity_received: 0,
      unit_cost_kobo: buy ? unitCostFromTotal(buy.paid, buy.quantity, product.unit_type, packName) : null,
      supplier_id: buy?.seller ?? null,
      seller: sellers.find((s) => s.id === buy?.seller)?.name ?? null,
      planned_quantity: planned,
      paid_kobo: buy?.paid ?? null,
      bought_at: buy ? new Date().toISOString() : null,
      not_found: false,
      pending: true,
    }
    setAdding(null)
    change({ method: 'POST', path: `/api/v1/purchase-orders/${id}/trip-lines`, body }, (t) => ({ ...t, lines: [...t.lines, line] }))
  }

  async function send() {
    setError('')
    try {
      await flush()
      if (readJSON<QueuedCall[]>(queueKey(id), []).length > 0) {
        setError('Some changes are still on this phone. Send to receiving once you are back online.')
        return
      }
      await ownerFetch(`/api/v1/purchase-orders/${id}/order`, { method: 'POST' })
      localStorage.removeItem(cacheKey(id))
      onSent()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not send it to receiving.')
    }
  }

  async function cancelList() {
    try {
      await ownerFetch(`/api/v1/purchase-orders/${id}/cancel`, { method: 'POST' })
      localStorage.removeItem(cacheKey(id))
      localStorage.removeItem(queueKey(id))
      onBack()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not cancel the list.')
    }
  }

  if (!trip) return <p className="muted">{offline ? 'No connection, and this list has not been opened on this phone before.' : 'Loading…'}</p>

  const bought = trip.lines.filter((l) => lineState(l) === 'bought')
  const toBuy = trip.lines.filter((l) => lineState(l) === 'to_buy')
  const notFound = trip.lines.filter((l) => lineState(l) === 'not_found')
  const spent = bought.reduce((sum, l) => sum + (l.paid_kobo ?? 0), 0)

  return (
    <section className="card stack trip">
      <div className="title-row">
        <button type="button" className="link" onClick={onBack}>← Inbound</button>
        <h2>Shopping list</h2>
        <span className="status-pill low">{trip.status === 'draft' ? 'Shopping' : trip.status}</span>
      </div>
      {(offline || queue.length > 0) && (
        <p className="notice" role="status">
          {offline ? 'No connection. ' : ''}
          {queue.length > 0 ? `${queue.length} ${queue.length === 1 ? 'change is' : 'changes are'} saved on this phone and will be sent when you are back online.` : 'Showing the list as last loaded.'}
        </p>
      )}
      <p className="trip-summary">
        <strong>{bought.length}</strong> of {trip.lines.length - notFound.length} bought · <strong>{formatNaira(spent)}</strong> spent
        {notFound.length > 0 && ` · ${notFound.length} not found`}
      </p>

      <ul className="trip-lines">
        {[...toBuy, ...bought, ...notFound].map((l) => {
          const state = lineState(l)
          return (
            <li key={l.id} className={`trip-line ${state}`}>
              <div className="line-head">
                <strong>{l.name}</strong>
                <span className={`status-pill ${state === 'bought' ? 'ok' : state === 'not_found' ? 'out' : 'low'}`}>
                  {state === 'bought' ? 'Bought' : state === 'not_found' ? 'Not found' : 'To buy'}
                </span>
              </div>
              {l.planned_quantity !== null && <p className="muted">Plan: {describeCount(l.planned_quantity, l.unit_type, l.pack_name)}</p>}
              {state === 'bought' && (
                <p>
                  Bought {describeCount(l.quantity_ordered, l.unit_type, l.pack_name)} · paid {formatNaira(l.paid_kobo ?? 0)}
                  {l.unit_cost_kobo !== null && <span className="muted"> · {formatNaira(l.unit_cost_kobo)} per {costUnit(l.unit_type, l.pack_name)}</span>}
                  {l.seller && <span className="muted"> · from {l.seller}</span>}
                </p>
              )}
              {l.pending && <p className="muted">Waiting to send</p>}
              {editing === l.id ? (
                <BuyForm
                  unitType={l.unit_type}
                  packName={l.pack_name}
                  initialAmount={amountText(l, l.quantity_ordered)}
                  initialPaid={l.paid_kobo !== null ? String(l.paid_kobo / 100) : ''}
                  initialSeller={l.supplier_id}
                  sellers={sellers}
                  onCancel={() => setEditing(null)}
                  onNewSeller={() => setNewSeller(true)}
                  onSave={(quantity, paid, seller) => setLine(l, 'bought', { quantity, paid, seller })}
                />
              ) : (
                !l.pending && (
                  <div className="actions left">
                    {state === 'to_buy' && (
                      <>
                        <button type="button" className="primary" onClick={() => setEditing(l.id)}>Bought</button>
                        <button type="button" onClick={() => setLine(l, 'not_found')}>Not found</button>
                        <button type="button" className="link" onClick={() => remove(l)}>Remove</button>
                      </>
                    )}
                    {state === 'bought' && (
                      <>
                        <button type="button" onClick={() => setEditing(l.id)}>Change</button>
                        <button type="button" className="link" onClick={() => setLine(l, 'to_buy')}>Undo</button>
                      </>
                    )}
                    {state === 'not_found' && <button type="button" className="link" onClick={() => setLine(l, 'to_buy')}>Undo</button>}
                  </div>
                )
              )}
            </li>
          )
        })}
      </ul>

      {newSeller && (
        <NewSellerForm
          onCancel={() => setNewSeller(false)}
          onAdded={(s) => {
            setSellers((list) => [...list, s].sort((a, b) => a.name.localeCompare(b.name)))
            setNewSeller(false)
          }}
        />
      )}

      <h3>Add an item</h3>
      {!adding && <ProductSearch label="Add to the list" search={tripSearch} onPick={(p) => setAdding({ product: p, mode: 'bought', packName: p.pack_sizes[0]?.name ?? null, amount: '' })} />}
      {adding && (
        <div className="link-box stack">
          <strong>{adding.product.name}</strong>
          <div className="choice" role="group" aria-label="Add as">
            <button type="button" className={adding.mode === 'bought' ? 'active' : ''} onClick={() => setAdding({ ...adding, mode: 'bought' })}>Bought it now</button>
            <button type="button" className={adding.mode === 'plan' ? 'active' : ''} onClick={() => setAdding({ ...adding, mode: 'plan' })}>Plan to buy</button>
          </div>
          <label>
            Bought as
            <select value={adding.packName ?? ''} onChange={(e) => setAdding({ ...adding, packName: e.target.value || null })}>
              {adding.product.pack_sizes.map((s) => <option key={s.name} value={s.name}>{s.name}</option>)}
              <option value="">{adding.product.unit_type === 'weight_grams' ? 'Loose, by weight' : 'Single items'}</option>
            </select>
          </label>
          {adding.mode === 'plan' ? (
            <>
              <label>
                {amountLabel(adding.product.unit_type, adding.packName)}
                <input id="plan-amount" inputMode="decimal" value={adding.amount} onChange={(e) => setAdding({ ...adding, amount: e.target.value })} />
              </label>
              <div className="actions">
                <button type="button" onClick={() => setAdding(null)}>Cancel</button>
                <button type="button" className="primary" onClick={() => addLine()}>Add to list</button>
              </div>
            </>
          ) : (
            <BuyForm
              unitType={adding.product.unit_type}
              packName={adding.packName}
              initialAmount=""
              initialPaid=""
              initialSeller={null}
              sellers={sellers}
              onCancel={() => setAdding(null)}
              onNewSeller={() => setNewSeller(true)}
              onSave={(quantity, paid, seller) => addLine({ quantity, paid, seller })}
            />
          )}
        </div>
      )}

      {!offline && <NotesCard orderID={trip.id} notes={trip.notes} onChanged={() => void load()} />}

      {error && <p className="error" role="alert">{error}</p>}
      {confirmSend ? (
        <div className="link-box stack">
          <p>
            Send this list to receiving? Staff count what came back.
            {toBuy.length > 0 && ` ${toBuy.length} ${toBuy.length === 1 ? 'item is' : 'items are'} not ticked: ${toBuy.length === 1 ? 'it goes' : 'they go'} at the planned amount with no price, and you enter what you paid when you check the count.`}
            {notFound.length > 0 && ` Items not found are left out.`}
          </p>
          <div className="actions">
            <button type="button" onClick={() => setConfirmSend(false)}>Not yet</button>
            <button type="button" className="primary" onClick={() => void send()}>Send to receiving</button>
          </div>
        </div>
      ) : (
        <button type="button" className="primary big" onClick={() => setConfirmSend(true)}>I'm back: send to receiving</button>
      )}
      {confirmCancel ? (
        <div className="link-box stack">
          <p>Cancel this shopping list? Nothing on it goes to receiving.</p>
          <div className="actions">
            <button type="button" onClick={() => setConfirmCancel(false)}>Keep it</button>
            <button type="button" className="danger" onClick={() => void cancelList()}>Yes, cancel</button>
          </div>
        </div>
      ) : (
        <div className="actions">
          <button type="button" className="danger-link" onClick={() => setConfirmCancel(true)}>Cancel list</button>
        </div>
      )}
    </section>
  )
}

/** TripNew starts a shopping list: what to buy and roughly how much. Prices come later, at the market. */
export function TripNew({ onCreated, onCancel }: { onCreated: (id: string) => void; onCancel: () => void }) {
  const [rows, setRows] = useState<{ product: FoundProduct; packName: string | null; amount: string }[]>([])
  const [notes, setNotes] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function save() {
    setError('')
    if (rows.length === 0) {
      setError('Add at least one item.')
      return
    }
    const lines = []
    for (const r of rows) {
      const q = parseCount(r.amount, r.product.unit_type, r.packName)
      if (q === null) {
        setError(`Enter roughly how much ${r.product.name} to buy.`)
        return
      }
      lines.push({ sku: r.product.sku, quantity_ordered: q, ...(r.packName ? { pack_name: r.packName } : {}) })
    }
    setBusy(true)
    try {
      const created = await ownerFetch<{ id: string }>('/api/v1/purchase-orders', {
        method: 'POST',
        body: JSON.stringify({ is_trip: true, lines, ...(notes.trim() ? { notes: notes.trim() } : {}) }),
      })
      onCreated(created.id)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save the list.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="card stack">
      <div className="title-row">
        <button type="button" className="link" onClick={onCancel}>← Inbound</button>
        <h2>New shopping list</h2>
      </div>
      <p className="hint">List what you want to buy and roughly how much. At the market you tick items off with what you really bought and paid.</p>
      <ProductSearch
        label="Add an item"
        onPick={(p) => {
          if (rows.some((r) => r.product.sku === p.sku)) {
            setError(`${p.name} is already on the list.`)
            return
          }
          setError('')
          setRows((r) => [...r, { product: p, packName: p.pack_sizes[0]?.name ?? null, amount: '' }])
        }}
      />
      <ul className="receive-lines">
        {rows.map((r, i) => (
          <li key={r.product.sku} className="receive-line">
            <div className="line-head">
              <strong>{r.product.name}</strong>
              <button type="button" className="link" onClick={() => setRows((x) => x.filter((_, j) => j !== i))}>Remove</button>
            </div>
            <div className="line-inputs">
              <label>
                Bought as
                <select value={r.packName ?? ''} onChange={(e) => setRows((x) => x.map((y, j) => (j === i ? { ...y, packName: e.target.value || null } : y)))}>
                  {r.product.pack_sizes.map((s) => <option key={s.name} value={s.name}>{s.name}</option>)}
                  <option value="">{r.product.unit_type === 'weight_grams' ? 'Loose, by weight' : 'Single items'}</option>
                </select>
              </label>
              <label>
                {amountLabel(r.product.unit_type, r.packName)} (about)
                <input inputMode="decimal" value={r.amount} onChange={(e) => setRows((x) => x.map((y, j) => (j === i ? { ...y, amount: e.target.value } : y)))} />
              </label>
            </div>
          </li>
        ))}
      </ul>
      <label>
        Notes (optional)
        <textarea id="trip-notes" rows={2} maxLength={1000} value={notes} onChange={(e) => setNotes(e.target.value)} placeholder="Such as: go to Mile 12 market first" />
      </label>
      {error && <p className="error" role="alert">{error}</p>}
      <div className="actions">
        <button type="button" className="primary" disabled={busy} onClick={() => void save()}>Save list</button>
      </div>
    </section>
  )
}
