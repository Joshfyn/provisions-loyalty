import { describeCount } from '../lib/receiving'
import type { UnknownItem } from './types'

interface Props {
  items: UnknownItem[]
  onRemove: (index: number) => void
}

/** UnknownList shows the items noted for the owner on this delivery. */
export default function UnknownList({ items, onRemove }: Props) {
  if (items.length === 0) {
    return null
  }
  return (
    <section className="card stack">
      <h2>Not in the system ({items.length})</h2>
      <ul className="rows">
        {items.map((it, i) => (
          <li key={i}>
            <span>
              {it.name}
              {it.barcode && <span className="muted"> · {it.barcode}</span>}
            </span>
            <span className="row-end">
              {describeCount(it.quantity, it.unit_type, null)}
              <button type="button" className="link" onClick={() => onRemove(i)}>Remove</button>
            </span>
          </li>
        ))}
      </ul>
    </section>
  )
}
