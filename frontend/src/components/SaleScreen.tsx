import { useMemo, useState } from 'react'

import type { PaymentMethod, Product, TillDatabase } from '../lib/db'
import { formatNaira } from '../lib/money'
import { cartTotal, finishSale, lineTotal, SaleError, type CartLine } from '../lib/sales'
import { formatGrams } from '../lib/weight'
import CustomerPhone, { type Customer } from './CustomerPhone'
import WeightDialog from './WeightDialog'

interface Props {
  db: TillDatabase
  products: Product[]
  onSaleFinished: () => void
}

const PAYMENTS: { value: PaymentMethod; label: string }[] = [
  { value: 'cash', label: 'Cash' },
  { value: 'pos_card', label: 'POS card' },
  { value: 'bank_transfer', label: 'Transfer' },
]

/** SaleScreen rings up a sale from the products on the device and saves it to the outbox, online or not. */
export default function SaleScreen({ db, products, onSaleFinished }: Props) {
  const [lines, setLines] = useState<CartLine[]>([])
  const [search, setSearch] = useState('')
  const [weighing, setWeighing] = useState<Product | null>(null)
  const [customer, setCustomer] = useState<Customer>({ kind: 'none' })
  const [payment, setPayment] = useState<PaymentMethod | null>(null)
  const [message, setMessage] = useState<{ kind: 'error' | 'done'; text: string } | null>(null)
  const [saving, setSaving] = useState(false)

  const shown = useMemo(() => {
    const q = search.trim().toLowerCase()
    return q ? products.filter((p) => p.name.toLowerCase().includes(q) || p.sku.toLowerCase().includes(q)) : products
  }, [products, search])

  function addLine(product: Product, quantityOrGrams: number) {
    setMessage(null)
    setLines((current) => {
      // tapping a unit item again adds one more; weighed items are separate lines
      const i = product.unit_type === 'unit' ? current.findIndex((l) => l.sku === product.sku) : -1
      if (i >= 0) {
        return current.map((l, j) => (j === i ? { ...l, quantityOrGrams: l.quantityOrGrams + 1 } : l))
      }
      return [...current, { sku: product.sku, name: product.name, unitType: product.unit_type, unitPriceKobo: product.unit_price_kobo, quantityOrGrams }]
    })
  }

  function tap(product: Product) {
    if (product.unit_type === 'weight_grams') {
      setWeighing(product)
    } else {
      addLine(product, 1)
    }
  }

  async function finish() {
    if (customer.kind === 'typed') {
      setMessage({ kind: 'error', text: 'Confirm the phone number, or tap Walk-in.' })
      return
    }
    setSaving(true)
    try {
      const sale = await finishSale(db, lines, customer.kind === 'phone' ? customer.e164 : null, payment)
      setLines([])
      setCustomer({ kind: 'none' })
      setPayment(null)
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
        <input className="search" type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Search products" aria-label="Search products" />
        {products.length === 0 ? (
          <p className="muted">No products on this till yet. Connect to the network once to load them.</p>
        ) : (
          <div className="grid">
            {shown.map((p) => (
              <button key={p.sku} type="button" className="tile" onClick={() => tap(p)}>
                <span className="tile-name">{p.name}</span>
                <span className="tile-price">
                  {formatNaira(p.unit_price_kobo)}
                  {p.unit_type === 'weight_grams' ? ' / kg' : ''}
                </span>
              </button>
            ))}
          </div>
        )}
      </section>

      <section className="cart" aria-label="Current sale">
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

        <CustomerPhone customer={customer} onChange={setCustomer} />

        <div className="payments" role="group" aria-label="Payment method">
          {PAYMENTS.map((p) => (
            <button key={p.value} type="button" className={payment === p.value ? 'active' : ''} aria-pressed={payment === p.value} onClick={() => { setPayment(p.value); setMessage(null) }}>
              {p.label}
            </button>
          ))}
        </div>

        {message && <p className={message.kind === 'error' ? 'error' : 'done'} role="status">{message.text}</p>}

        <button type="button" className="primary finish" disabled={saving || lines.length === 0} onClick={finish}>
          Finish sale
        </button>
      </section>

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
