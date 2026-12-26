import { useState, type FormEvent } from 'react'

import type { Product } from '../lib/db'
import { formatNaira } from '../lib/money'
import { lineTotalKobo, priceAt } from '../lib/pricing'
import { formatGrams, parseWeight, type WeightUnit } from '../lib/weight'

interface Props {
  product: Product
  onAdd: (grams: number) => void
  onCancel: () => void
}

/** WeightDialog takes a weight in kg or g and shows the whole grams and line total before adding. */
export default function WeightDialog({ product, onAdd, onCancel }: Props) {
  const [text, setText] = useState('')
  const [unit, setUnit] = useState<WeightUnit>('kg')
  const grams = parseWeight(text, unit)
  const { priceKobo, promo } = priceAt(product, new Date())

  function submit(e: FormEvent) {
    e.preventDefault()
    if (grams) {
      onAdd(grams)
    }
  }

  return (
    <div className="overlay" role="dialog" aria-modal aria-label={`Weigh ${product.name}`}>
      <form className="card dialog" onSubmit={submit}>
        <h2>{product.name}</h2>
        <p className="muted">{formatNaira(priceKobo)} per kg{promo ? ' (sale price)' : ''}</p>
        <div className="weight-row">
          <input inputMode="decimal" value={text} onChange={(e) => setText(e.target.value)} placeholder={unit === 'kg' ? '1.5' : '1500'} autoFocus aria-label="Weight" />
          <div className="toggle" role="group" aria-label="Unit">
            {(['kg', 'g'] as const).map((u) => (
              <button type="button" key={u} className={unit === u ? 'active' : ''} onClick={() => setUnit(u)}>{u}</button>
            ))}
          </div>
        </div>
        <p className="weight-preview">
          {grams ? `${formatGrams(grams)} = ${formatNaira(lineTotalKobo('weight_grams', grams, priceKobo))}` : 'Enter the weight from the scale'}
        </p>
        <div className="actions">
          <button type="button" onClick={onCancel}>Cancel</button>
          <button type="submit" className="primary" disabled={!grams}>Add</button>
        </div>
      </form>
    </div>
  )
}
