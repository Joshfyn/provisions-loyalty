import { useEffect, useRef, useState } from 'react'

import { searchProducts } from './search'
import type { FoundProduct } from './types'

interface Props {
  onPick: (product: FoundProduct) => void
  label?: string
  // search replaces the server search, such as one that also works offline
  search?: (query: string) => Promise<FoundProduct[]>
}

const TYPING_PAUSE_MS = 250

/** ProductSearch shows matching products as you type a name, SKU or barcode, and hands back the one picked. */
export default function ProductSearch({ onPick, label = 'Find a product', search = searchProducts }: Props) {
  const [query, setQuery] = useState('')
  const [results, setResults] = useState<FoundProduct[] | null>(null)
  const [error, setError] = useState('')
  // only the latest search may show, so a slow answer for "ch" can't replace the one for "chi"
  const latest = useRef(0)

  useEffect(() => {
    const text = query.trim()
    if (text.length < 2) {
      setResults(null)
      return
    }
    const id = ++latest.current
    const timer = setTimeout(async () => {
      try {
        const found = await search(text)
        if (id === latest.current) {
          setResults(found)
          setError('')
        }
      } catch (err) {
        if (id === latest.current) {
          setError(err instanceof Error ? err.message : 'Could not search.')
        }
      }
    }, TYPING_PAUSE_MS)
    return () => clearTimeout(timer)
  }, [query, search])

  function pick(p: FoundProduct) {
    onPick(p)
    latest.current++
    setResults(null)
    setQuery('')
  }

  return (
    <div className="stack search-box">
      <input
        type="search"
        aria-label={label}
        placeholder="Type a name, SKU or barcode"
        autoComplete="off"
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && results?.length === 1) {
            e.preventDefault()
            pick(results[0])
          }
        }}
      />
      {error && <p className="error" role="alert">{error}</p>}
      {results && results.length === 0 && <p className="muted">No product matches “{query.trim()}”.</p>}
      {results && results.length > 0 && (
        <ul className="pick-list" aria-label="Matching products">
          {results.map((p) => (
            <li key={p.sku}>
              <button type="button" onClick={() => pick(p)}>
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
