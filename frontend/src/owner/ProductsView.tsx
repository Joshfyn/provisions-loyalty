import { useState } from 'react'

import ProductSearch from '../receive/ProductSearch'
import type { FoundProduct } from '../receive/types'
import AddProductForm from './AddProductForm'

/** ProductsView lets the owner find products and add new ones. */
export default function ProductsView() {
  const [added, setAdded] = useState<string[]>([])
  const [picked, setPicked] = useState<FoundProduct | null>(null)
  const [formKey, setFormKey] = useState(0)

  return (
    <main className="owner-pad dashboard">
      <AddProductForm
        key={formKey}
        onCreated={(sku) => {
          setAdded((a) => [sku, ...a])
          setFormKey((k) => k + 1)
        }}
      />
      {added.length > 0 && <p className="done" role="status">Added {added.join(', ')}. Tills pick it up when they next refresh.</p>}
      <section className="card stack">
        <h2>Find a product</h2>
        <ProductSearch onPick={setPicked} />
        {picked && (
          <p>
            <strong>{picked.name}</strong> <span className="muted">· {picked.sku} · {picked.unit_type === 'weight_grams' ? 'sold by weight' : 'sold by the item'}</span>
            {picked.pack_sizes.length > 0 && <span className="muted"> · packs: {picked.pack_sizes.map((p) => p.name).join(', ')}</span>}
          </p>
        )}
      </section>
    </main>
  )
}
