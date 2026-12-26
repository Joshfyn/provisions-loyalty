import { useEffect, useState, type FormEvent } from 'react'

import { parseNaira, type UnitType } from '../lib/receiving'
import { parseWeight } from '../lib/weight'
import { ownerFetch } from './api'

export interface ProductDraft {
  name?: string
  barcode?: string
  unitType?: UnitType
}

interface Props {
  draft?: ProductDraft
  onCreated: (sku: string) => void
  onCancel?: () => void
}

/** suggestSKU makes a SKU from the name, such as "Mama Gold Rice 5kg" → "MAMA-GOLD-RICE-5KG". */
function suggestSKU(name: string): string {
  return name.toUpperCase().replace(/[^A-Z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 40)
}

/** AddProductForm adds a product. Only the owner can, so staff note new items for the owner instead. */
export default function AddProductForm({ draft, onCreated, onCancel }: Props) {
  const [name, setName] = useState(draft?.name ?? '')
  const [sku, setSku] = useState(draft?.name ? suggestSKU(draft.name) : '')
  const [skuTouched, setSkuTouched] = useState(false)
  const [category, setCategory] = useState('')
  const [categories, setCategories] = useState<string[]>([])
  const [unitType, setUnitType] = useState<UnitType>(draft?.unitType ?? 'unit')
  const [price, setPrice] = useState('')
  const [barcode, setBarcode] = useState(draft?.barcode ?? '')
  const [plu, setPlu] = useState('')
  const [packName, setPackName] = useState('')
  const [packSize, setPackSize] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    ownerFetch<{ categories: { name: string }[] }>('/api/v1/categories')
      .then((b) => setCategories(b.categories.map((c) => c.name)))
      .catch(() => setCategories([]))
  }, [])

  async function submit(e: FormEvent) {
    e.preventDefault()
    setError('')
    const priceKobo = parseNaira(price)
    if (priceKobo === null) {
      setError('Enter the selling price in naira, such as 8,500.')
      return
    }
    let packs: { name: string; quantity_or_grams: number }[] = []
    if (packName.trim()) {
      const size = unitType === 'weight_grams' ? parseWeight(packSize, 'kg') : /^\d{1,6}$/.test(packSize.trim()) ? Number(packSize) : null
      if (!size) {
        setError(unitType === 'weight_grams' ? 'Enter the pack weight in kg, such as 10.' : 'Enter how many items are in one pack.')
        return
      }
      packs = [{ name: packName.trim(), quantity_or_grams: size }]
    }
    setBusy(true)
    try {
      await ownerFetch('/api/v1/products', {
        method: 'POST',
        body: JSON.stringify({
          sku: sku.trim(),
          name: name.trim(),
          category: category.trim(),
          unit_type: unitType,
          unit_price_kobo: priceKobo,
          ...(plu.trim() ? { plu: plu.trim() } : {}),
          pack_sizes: packs,
          barcodes: barcode.trim() ? [{ code: barcode.trim() }] : [],
        }),
      })
      onCreated(sku.trim())
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not add the product.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="card stack" onSubmit={submit}>
      <h2>Add a product</h2>
      <div className="form-row">
        <label>
          Name
          <input
            id="product-name"
            value={name}
            maxLength={120}
            onChange={(e) => {
              setName(e.target.value)
              if (!skuTouched) setSku(suggestSKU(e.target.value))
            }}
            required
          />
        </label>
        <label>
          SKU (your code for it)
          <input
            id="product-sku"
            value={sku}
            maxLength={64}
            onChange={(e) => {
              setSku(e.target.value.toUpperCase())
              setSkuTouched(true)
            }}
            required
          />
        </label>
        <label>
          Category
          <input id="product-category" list="category-list" value={category} maxLength={60} onChange={(e) => setCategory(e.target.value)} required />
          <datalist id="category-list">
            {categories.map((c) => <option key={c} value={c} />)}
          </datalist>
        </label>
      </div>
      <div className="choice" role="group" aria-label="Sold by">
        <button type="button" className={unitType === 'unit' ? 'active' : ''} onClick={() => setUnitType('unit')}>Sold by the item</button>
        <button type="button" className={unitType === 'weight_grams' ? 'active' : ''} onClick={() => setUnitType('weight_grams')}>Sold by weight</button>
      </div>
      <div className="form-row">
        <label>
          {unitType === 'unit' ? 'Selling price per item (₦)' : 'Selling price per kg (₦)'}
          <input id="product-price" inputMode="decimal" value={price} onChange={(e) => setPrice(e.target.value)} required />
        </label>
        <label>
          Barcode (optional)
          <input id="product-barcode" inputMode="numeric" value={barcode} onChange={(e) => setBarcode(e.target.value.replace(/\D/g, ''))} />
        </label>
        {unitType === 'weight_grams' && (
          <label>
            Scale PLU (optional)
            <input id="product-plu" inputMode="numeric" value={plu} maxLength={5} onChange={(e) => setPlu(e.target.value.replace(/\D/g, ''))} />
          </label>
        )}
      </div>
      <div className="form-row">
        <label>
          Bought in packs called (optional)
          <input id="product-pack" placeholder={unitType === 'unit' ? 'case of 12' : 'carton 10kg'} value={packName} maxLength={60} onChange={(e) => setPackName(e.target.value)} />
        </label>
        {packName.trim() && (
          <label>
            {unitType === 'unit' ? 'Items in one pack' : 'Weight of one pack (kg)'}
            <input id="product-pack-size" inputMode="decimal" value={packSize} onChange={(e) => setPackSize(e.target.value)} required />
          </label>
        )}
      </div>
      {error && <p className="error" role="alert">{error}</p>}
      <div className="actions">
        {onCancel && <button type="button" onClick={onCancel}>Cancel</button>}
        <button type="submit" className="primary" disabled={busy}>{busy ? 'Adding…' : 'Add product'}</button>
      </div>
    </form>
  )
}
