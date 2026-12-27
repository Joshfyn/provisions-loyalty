import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'

import { queueConsent, recordUnknownBarcode, type HeldCustomer, type HeldSale, type PaperWidth, type PaymentMethod, type Product, type TillDatabase } from '../lib/db'
import { holdSale, listHeld, takeHeld } from '../lib/holds'
import type { ReceiptInput } from '../lib/receipt'
import { formatNaira } from '../lib/money'
import { priceAt, promoLabel } from '../lib/pricing'
import { cartTotal, finishSale, lineTotal, SaleError, type CartLine } from '../lib/sales'
import { resolveScan, ScanBuffer, type CatalogueIndex, type ScaleLayout } from '../lib/scan'
import { formatGrams } from '../lib/weight'
import CameraScanner, { cameraScanSupported } from './CameraScanner'
import CustomerPhone, { type Customer } from './CustomerPhone'
import Receipt from './Receipt'
import WeightDialog from './WeightDialog'
import { stockProblem } from '../lib/stock'

interface Props {
  db: TillDatabase
  products: Product[]
  // available is what each item has left on this till, or null before stock has loaded
  available: Record<string, number> | null
  // held is what sales on hold keep back, here and at other tills, by SKU
  held: Record<string, number>
  index: CatalogueIndex
  scaleLayout: ScaleLayout | null
  paper: PaperWidth
  storeName: string
  // receipt is the last sale's receipt; it lives in the app so it survives a visit to another screen
  receipt: ReceiptInput | null
  onReceipt: (receipt: ReceiptInput | null) => void
  onSaleFinished: () => void
}

const PAYMENTS: { value: PaymentMethod; label: string }[] = [
  { value: 'cash', label: 'Cash' },
  { value: 'pos_card', label: 'POS card' },
  { value: 'bank_transfer', label: 'Transfer' },
]

/** SaleScreen rings up a sale from the products on the device and saves it to the outbox, online or not. */
export default function SaleScreen({ db, products, available, held, index, scaleLayout, paper, storeName, receipt, onReceipt, onSaleFinished }: Props) {
  const [lines, setLines] = useState<CartLine[]>([])
  const [search, setSearch] = useState('')
  const [weighing, setWeighing] = useState<Product | null>(null)
  const [customer, setCustomer] = useState<Customer>({ kind: 'none' })
  const [consent, setConsent] = useState(false)
  const [payment, setPayment] = useState<PaymentMethod | null>(null)
  const [message, setMessage] = useState<{ kind: 'error' | 'done'; text: string } | null>(null)
  const [saving, setSaving] = useState(false)
  const [pickFor, setPickFor] = useState<string | null>(null)
  const [camera, setCamera] = useState(false)
  // stockCheck is an item the till shows none of, waiting for the cashier to sell it anyway or not
  const [stockCheck, setStockCheck] = useState<{ product: Product; quantityOrGrams: number | null; text: string } | null>(null)
  // sellAnyway holds items the cashier chose to sell with none showing, so this sale doesn't ask again
  const [sellAnyway, setSellAnyway] = useState<Set<string>>(new Set())
  const [heldSales, setHeldSales] = useState<HeldSale[]>([])
  const [confirmCancel, setConfirmCancel] = useState<string | null>(null)
  // now ticks each minute so tiles show a sale price as it starts and ends
  const [now, setNow] = useState(() => new Date())

  useEffect(() => {
    const t = setInterval(() => setNow(new Date()), 60_000)
    return () => clearInterval(t)
  }, [])

  useEffect(() => {
    void listHeld(db).then(setHeldSales)
  }, [db])
  const searchBox = useRef<HTMLInputElement>(null)

  const shown = useMemo(() => {
    const q = search.trim().toLowerCase()
    return q ? products.filter((p) => p.name.toLowerCase().includes(q) || p.sku.toLowerCase().includes(q)) : products
  }, [products, search])

  const pushLine = useCallback((product: Product, quantityOrGrams: number) => {
    setMessage(null)
    setLines((current) => {
      // another of the same unit item adds to its line; weighed items are separate lines
      const i = product.unit_type === 'unit' ? current.findIndex((l) => l.sku === product.sku) : -1
      if (i >= 0) {
        return current.map((l, j) => (j === i ? { ...l, quantityOrGrams: l.quantityOrGrams + quantityOrGrams } : l))
      }
      return [...current, { sku: product.sku, name: product.name, unitType: product.unit_type, unitPriceKobo: priceAt(product, new Date()).priceKobo, quantityOrGrams }]
    })
  }, [])

  const addLine = useCallback((product: Product, quantityOrGrams: number) => {
    const problem = sellAnyway.has(product.sku) ? null : stockProblem(product, quantityOrGrams, available, lines, held)
    if (problem) {
      setStockCheck({ product, quantityOrGrams, text: problem })
      return
    }
    pushLine(product, quantityOrGrams)
  }, [available, held, lines, sellAnyway, pushLine])

  const handleScan = useCallback(
    (code: string) => {
      setCamera(false)
      const result = resolveScan(code, index, scaleLayout)
      if (result.kind === 'item') {
        addLine(result.product, result.quantityOrGrams)
        setPickFor(null)
      } else if (result.kind === 'scan_again') {
        setMessage({ kind: 'error', text: 'Scan again: that barcode was misread.' })
      } else {
        void recordUnknownBarcode(db, result.code)
        setPickFor(result.code)
        setMessage(null)
        searchBox.current?.focus()
      }
    },
    [addLine, db, index, scaleLayout],
  )

  // a scanner that types like a keyboard works without clicking a field first
  useEffect(() => {
    const buffer = new ScanBuffer()
    const onKey = (e: globalThis.KeyboardEvent) => {
      const target = e.target as HTMLElement
      if (target.closest('input, textarea, select, [role=dialog]')) {
        return
      }
      const code = buffer.push(e.key, e.timeStamp)
      if (code) {
        e.preventDefault()
        handleScan(code)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [handleScan])

  // a scan into the search box (digits and Enter) is a scan too
  function searchKey(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'Enter' && /^\d{8,14}$/.test(search.trim())) {
      handleScan(search.trim())
      setSearch('')
    }
  }

  function tap(product: Product) {
    onReceipt(null)
    if (pickFor) {
      void recordUnknownBarcode(db, pickFor, product.sku)
      setPickFor(null)
    }
    if (product.unit_type === 'weight_grams') {
      // don't ask for a weight when there is none left to sell
      const problem = sellAnyway.has(product.sku) ? null : stockProblem(product, 1, available, lines, held)
      if (problem) {
        setStockCheck({ product, quantityOrGrams: null, text: problem })
        return
      }
      setWeighing(product)
    } else {
      addLine(product, 1)
    }
  }

  function clearSale() {
    setLines([])
    setSellAnyway(new Set())
    setCustomer({ kind: 'none' })
    setConsent(false)
    setPayment(null)
  }

  // holdCurrent puts the sale being rung up on hold, keeping its items, customer and payment choice
  async function holdCurrent() {
    const heldCustomer: HeldCustomer = customer.kind === 'phone' || customer.kind === 'walk-in' ? customer : { kind: 'none' }
    await holdSale(db, { lines, customer: heldCustomer, consent, payment, sell_anyway: [...sellAnyway] })
    clearSale()
  }

  async function hold() {
    await holdCurrent()
    setHeldSales(await listHeld(db))
    setMessage({ kind: 'done', text: 'Sale on hold. Its items stay kept for it. Serve the next customer.' })
    onSaleFinished()
  }

  async function resume(id: string) {
    const holdingCurrent = lines.length > 0
    if (holdingCurrent) {
      await holdCurrent()
    }
    const sale = await takeHeld(db, id)
    if (sale) {
      setLines(sale.lines)
      setCustomer(sale.customer)
      setConsent(sale.consent)
      setPayment(sale.payment)
      setSellAnyway(new Set(sale.sell_anyway))
    }
    setHeldSales(await listHeld(db))
    setMessage(holdingCurrent ? { kind: 'done', text: 'The sale you were on is now on hold.' } : null)
    onSaleFinished()
  }

  async function cancelHeld(id: string) {
    await takeHeld(db, id)
    setConfirmCancel(null)
    setHeldSales(await listHeld(db))
    setMessage({ kind: 'done', text: 'Held sale cancelled. Its items are free to sell.' })
    onSaleFinished()
  }

  async function finish() {
    if (customer.kind === 'typed') {
      setMessage({ kind: 'error', text: 'Confirm the phone number, or tap Walk-in.' })
      return
    }
    setSaving(true)
    try {
      const sale = await finishSale(db, lines, customer.kind === 'phone' ? customer.e164 : null, payment)
      if (consent && customer.kind === 'phone') {
        await queueConsent(db, customer.e164, 'whatsapp')
      }
      onReceipt({ storeName, saleID: sale.idempotency_key, when: new Date(sale.occurred_at), lines, paymentMethod: sale.payment_method, customerPhone: sale.customer_phone })
      clearSale()
      setMessage({ kind: 'done', text: `Sale saved: ${formatNaira(sale.total_amount_kobo)}` })
      onSaleFinished()
    } catch (err) {
      setMessage({ kind: 'error', text: err instanceof SaleError ? err.message : 'Could not save the sale on this device.' })
    } finally {
      setSaving(false)
    }
  }

  const total = cartTotal(lines)

  return (
    <main className="sale">
      <section className="catalogue" aria-label="Products">
        <div className="search-row">
          <input
            ref={searchBox}
            className="search"
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            onKeyDown={searchKey}
            placeholder="Search or scan"
            aria-label="Search products"
          />
          {cameraScanSupported() && (
            <button type="button" onClick={() => setCamera(true)}>Camera</button>
          )}
        </div>
        {pickFor && (
          <div className="banner pick" role="status">
            Unknown barcode <span className="code">{pickFor}</span>. Search and tap the item it belongs to; the code is saved for the owner.
            <button type="button" className="link" onClick={() => setPickFor(null)}>Skip</button>
          </div>
        )}
        {products.length === 0 ? (
          <p className="muted">No products on this till yet. Connect to the network once to load them.</p>
        ) : (
          <div className="grid">
            {shown.map((p) => {
              const out = available !== null && p.sku in available && available[p.sku] <= 0
              const onHold = out && (held[p.sku] ?? 0) > 0
              const { priceKobo, promo } = priceAt(p, now)
              return (
                <button key={p.sku} type="button" className={`tile${out ? ' out' : ''}`} onClick={() => tap(p)}>
                  <span className="tile-name">{p.name}</span>
                  <span className="tile-price">
                    {onHold ? 'On hold' : out ? 'Out of stock' : `${formatNaira(priceKobo)}${p.unit_type === 'weight_grams' ? ' / kg' : ''}`}
                  </span>
                  {!out && promo && <span className="tile-promo">{promoLabel(promo)}</span>}
                </button>
              )
            })}
          </div>
        )}
      </section>

      <section className="cart" aria-label="Current sale">
        {heldSales.length > 0 && (
          <div className="held" aria-label="Sales on hold">
            <h3>On hold ({heldSales.length})</h3>
            <ul>
              {heldSales.map((s) => {
                const items = s.lines.reduce((n, l) => n + (l.unitType === 'unit' ? l.quantityOrGrams : 1), 0)
                const who = s.customer.kind === 'phone' ? ` · …${s.customer.e164.slice(-4)}` : ''
                return (
                  <li key={s.id}>
                    <span>
                      <strong>{formatNaira(cartTotal(s.lines))}</strong>
                      <span className="muted"> · {items} {items === 1 ? 'item' : 'items'}{who} · held {new Date(s.held_at).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })}</span>
                    </span>
                    {confirmCancel === s.id ? (
                      <span className="held-actions">
                        <button type="button" onClick={() => setConfirmCancel(null)}>Keep</button>
                        <button type="button" className="danger" onClick={() => void cancelHeld(s.id)}>Cancel sale</button>
                      </span>
                    ) : (
                      <span className="held-actions">
                        <button type="button" className="primary" onClick={() => void resume(s.id)}>Resume</button>
                        <button type="button" className="link" onClick={() => setConfirmCancel(s.id)}>Cancel</button>
                      </span>
                    )}
                  </li>
                )
              })}
            </ul>
          </div>
        )}
        <h2>Current sale</h2>
        {lines.length === 0 ? (
          <p className="muted">Tap a product to add it.</p>
        ) : (
          <ul className="lines">
            {lines.map((l, i) => (
              <li key={`${l.sku}-${i}`}>
                <div>
                  <div className="line-name">{l.name}</div>
                  <div className="muted">
                    {l.unitType === 'weight_grams' ? formatGrams(l.quantityOrGrams) : `${l.quantityOrGrams} × ${formatNaira(l.unitPriceKobo)}`}
                  </div>
                </div>
                <div className="line-right">
                  <span>{formatNaira(lineTotal(l))}</span>
                  <button type="button" className="link" aria-label={`Remove ${l.name}`} onClick={() => setLines(lines.filter((_, j) => j !== i))}>Remove</button>
                </div>
              </li>
            ))}
          </ul>
        )}

        <div className="total">
          <span>Total</span>
          <strong>{formatNaira(total)}</strong>
        </div>

        <CustomerPhone customer={customer} onChange={setCustomer} consent={consent} onConsent={setConsent} />

        <div className="payments" role="group" aria-label="Payment method">
          {PAYMENTS.map((p) => (
            <button key={p.value} type="button" className={payment === p.value ? 'active' : ''} aria-pressed={payment === p.value} onClick={() => { setPayment(p.value); setMessage(null) }}>
              {p.label}
            </button>
          ))}
        </div>

        {message && <p className={message.kind === 'error' ? 'error' : 'done'} role="status">{message.text}</p>}
        {receipt && lines.length === 0 && (
          <button type="button" onClick={() => window.print()}>Print receipt</button>
        )}

        <div className="finish-row">
          <button type="button" className="hold" disabled={saving || lines.length === 0} onClick={() => void hold()}>
            Hold sale
          </button>
          <button type="button" className="primary finish" disabled={saving || lines.length === 0} onClick={finish}>
            Finish sale
          </button>
        </div>
      </section>

      {receipt && <Receipt receipt={receipt} paper={paper} />}

      {stockCheck && (
        <div className="overlay" role="dialog" aria-modal aria-label="Not in stock">
          <div className="card dialog stack">
            <h2>{stockCheck.text}</h2>
            <p>
              {stockCheck.text.includes('held for a sale')
                ? 'Another customer’s sale on hold is keeping it. Only sell it if there is more on the shelf. If you sell it anyway, the owner gets a note to check the stock.'
                : 'If you have it in your hand, it may not have been received yet. You can still sell it, and the owner gets a note to check the stock.'}
            </p>
            <div className="actions">
              <button type="button" onClick={() => setStockCheck(null)}>Don’t sell</button>
              <button
                type="button"
                className="primary"
                onClick={() => {
                  const { product, quantityOrGrams } = stockCheck
                  setSellAnyway(new Set(sellAnyway).add(product.sku))
                  setStockCheck(null)
                  if (quantityOrGrams === null) {
                    setWeighing(product)
                  } else {
                    pushLine(product, quantityOrGrams)
                  }
                }}
              >
                Sell anyway
              </button>
            </div>
          </div>
        </div>
      )}

      {camera && <CameraScanner onCode={handleScan} onClose={() => setCamera(false)} />}

      {weighing && (
        <WeightDialog
          product={weighing}
          onCancel={() => setWeighing(null)}
          onAdd={(grams) => {
            addLine(weighing, grams)
            setWeighing(null)
          }}
        />
      )}
    </main>
  )
}
