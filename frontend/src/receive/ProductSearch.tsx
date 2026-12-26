import { useState, type FormEvent } from 'react'

import { searchProducts } from './search'
import type { FoundProduct } from './types'

interface Props {
  onPick: (product: FoundProduct) => void
  label?: string
}

/** ProductSearch finds a product by name, SKU or barcode and hands back the one picked. */
export default function ProductSearch({ onPick, label = 'Find a product' }: Props) {
  const [query, setQuery] = useState('')
  const [results, setResults] = useState<FoundProduct[] | null>(null)
  const [error, setError] = useState('')

  async function search(e: FormEvent) {
    e.preventDefault()
    if (!query.trim()) {
      return
    }
    setError('')
    try {
      setResults(await searchProducts(query.trim()))
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not search.')
    }
  }

  return (
    <div className="stack">
      <form className="search-row" onSubmit={search}>
        <input aria-label={label} placeholder="Name, SKU or barcode" value={query} onChange={(e) => setQuery(e.target.value)} />
        <button type="submit">Search</button>
      </form>
      {error && <p className="error" role="alert">{error}</p>}
      {results && results.length === 0 && <p className="muted">Nothing found.</p>}
      {results && results.length > 0 && (
        <ul className="pick-list">
          {results.map((p) => (
            <li key={p.sku}>
              <button
                type="button"
                onClick={() => {
                  onPick(p)
                  setResults(null)
                  setQuery('')
                }}
              >
                <span>{p.name}</span>
                <span className="muted">{p.sku}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
