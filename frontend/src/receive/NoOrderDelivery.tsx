import { useEffect, useMemo, useState } from 'react'

import { countsInGrams, parseCount } from '../lib/receiving'
import { ownerFetch } from '../owner/api'
import ProductSearch from './ProductSearch'
import { searchProducts } from './search'
import type { FoundProduct, Receipt, UnknownItem } from './types'
import UnknownItemForm from './UnknownItemForm'
import UnknownList from './UnknownList'
import { useScanner } from './useScanner'

interface Props {
  onDone: (receipt: Receipt) => void
  onBack: () => void
}

interface Row {
  product: FoundProduct
  packName: string | null
  count: string
  expiry: string
}

/** NoOrderDelivery records a delivery that came with no order. Stock goes in now; the owner checks it and adds costs. */
export default function NoOrderDelivery({ onDone, onBack }: Props) {
  const key = useMemo(() => crypto.randomUUID(), [])
  const [suppliers, setSuppliers] = useState<{ id: number; name: string }[]>([])
  const [supplierID, setSupplierID] = useState('')
  const [reference, setReference] = useState('')
  const [rows, setRows] = useState<Row[]>([])
  const [unknown, setUnknown] = useState<UnknownItem[]>([])
  const [unknownForm, setUnknownForm] = useState<{ barcode?: string } | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    ownerFetch<{ suppliers: { id: number; name: string }[] }>('/api/v1/receiving/suppliers')
      .then((b) => setSuppliers(b.suppliers))
      .catch((err) => setError(err instanceof Error ? err.message : 'Could not load suppliers.'))
  }, [])

  function add(product: FoundProduct) {
    setRows((r) => {
      const packName = product.matched_pack ?? product.pack_sizes[0]?.name ?? null
      const i = r.findIndex((x) => x.product.sku === product.sku && x.packName === packName)
      if (i >= 0 && !countsInGrams(product.unit_type, packName)) {
        return r.map((x, j) => (j === i ? { ...x, count: String((Number(x.count) || 0) + 1) } : x))
      }
      return [...r, { product, packName, count: countsInGrams(product.unit_type, packName) ? '' : '1', expiry: '' }]
    })
  }

  useScanner(async (code) => {
    try {
      const found = await searchProducts(code)
      if (found[0]) {
        add(found[0])
      } else {
        setUnknownForm({ barcode: code })
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not look up that barcode.')
    }
  })

  function update(i: number, patch: Partial<Row>) {
    setRows((r) => r.map((x, j) => (j === i ? { ...x, ...patch } : x)))
  }

  async function submit() {
    setError('')
    if (!supplierID) {
      setError('Pick who delivered it.')
      return
    }
    const lines: Record<string, unknown>[] = []
    for (const r of rows) {
      const quantity = parseCount(r.count, r.product.unit_type, r.packName)
      if (quantity === null) {
        setError(`Check the count for ${r.product.name}.`)
        return
      }
      lines.push({ sku: r.product.sku, quantity, ...(r.packName ? { pack_name: r.packName } : {}), ...(r.expiry ? { expiry_date: r.expiry } : {}) })
    }
    if (lines.length === 0 && unknown.length === 0) {
      setError('Add at least one item.')
      return
    }
    setBusy(true)
    try {
      onDone(
        await ownerFetch<Receipt>('/api/v1/receiving/deliveries', {
          method: 'POST',
          body: JSON.stringify({
            idempotency_key: key,
            supplier_id: Number(supplierID),
            ...(reference.trim() ? { reference: reference.trim() } : {}),
            lines,
            unknown_items: unknown,
          }),
        }),
      )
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
        <h1>Delivery with no order</h1>
      </div>
      <p className="hint">Stock goes in when you save. The owner checks it and adds the cost prices.</p>

      <section className="card stack">
        <label>
          Who delivered it
          <select id="supplier" value={supplierID} onChange={(e) => setSupplierID(e.target.value)}>
            <option value="">Pick a supplier</option>
            {suppliers.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </select>
        </label>
        <label>
          Delivery note number (if any)
          <input id="reference" value={reference} maxLength={60} onChange={(e) => setReference(e.target.value)} />
        </label>
      </section>

      <section className="card stack">
        <h2>Items</h2>
        <p className="hint">Scan each pack, or search by name.</p>
        <ProductSearch onPick={add} />
        <ul className="receive-lines">
          {rows.map((r, i) => {
            const grams = countsInGrams(r.product.unit_type, r.packName)
            return (
              <li key={`${r.product.sku}-${r.packName}`} className="receive-line">
                <div className="line-head">
                  <strong>{r.product.name}</strong>
                  <button type="button" className="link" onClick={() => setRows((x) => x.filter((_, j) => j !== i))}>Remove</button>
                </div>
                <div className="line-inputs">
                  <label>
                    Counted as
                    <select value={r.packName ?? ''} onChange={(e) => update(i, { packName: e.target.value || null })}>
                      {r.product.pack_sizes.map((p) => <option key={p.id} value={p.name}>{p.name}</option>)}
                      <option value="">{r.product.unit_type === 'weight_grams' ? 'Loose, by weight' : 'Single items'}</option>
                    </select>
                  </label>
                  <label>
                    {grams ? 'Weight (kg)' : 'How many'}
                    <input inputMode={grams ? 'decimal' : 'numeric'} value={r.count} onChange={(e) => update(i, { count: e.target.value })} />
                  </label>
                  <label>
                    Expiry date
                    <input type="date" value={r.expiry} onChange={(e) => update(i, { expiry: e.target.value })} />
                  </label>
                </div>
              </li>
            )
          })}
        </ul>
      </section>

      <UnknownList items={unknown} onRemove={(i) => setUnknown((u) => u.filter((_, j) => j !== i))} />
      <button type="button" onClick={() => setUnknownForm({})}>+ Item not in the system</button>

      {error && <p className="error" role="alert">{error}</p>}
      <button type="button" className="primary big" onClick={submit} disabled={busy}>{busy ? 'Saving…' : 'Save delivery'}</button>
    </main>
  )
}
