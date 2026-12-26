import { useState, type FormEvent } from 'react'

import { parseCount, type UnitType } from '../lib/receiving'
import type { UnknownItem } from './types'

interface Props {
  barcode?: string
  onAdd: (item: UnknownItem) => void
  onCancel: () => void
}

/** UnknownItemForm notes something delivered that is not in the system. The owner adds it, then its stock goes in. */
export default function UnknownItemForm({ barcode = '', onAdd, onCancel }: Props) {
  const [name, setName] = useState('')
  const [code, setCode] = useState(barcode)
  const [unitType, setUnitType] = useState<UnitType>('unit')
  const [count, setCount] = useState('')
  const [expiry, setExpiry] = useState('')
  const [note, setNote] = useState('')
  const [error, setError] = useState('')

  function submit(e: FormEvent) {
    e.preventDefault()
    const quantity = parseCount(count, unitType, null)
    if (!name.trim() || quantity === null) {
      setError(unitType === 'unit' ? 'Enter a name and a whole number of items.' : 'Enter a name and the weight in kg, such as 1.5.')
      return
    }
    if (code && !/^\d{6,14}$/.test(code)) {
      setError('A barcode is 6 to 14 digits. Leave it empty if there is none.')
      return
    }
    onAdd({
      name: name.trim(),
      unit_type: unitType,
      quantity,
      ...(code ? { barcode: code } : {}),
      ...(expiry ? { expiry_date: expiry } : {}),
      ...(note.trim() ? { note: note.trim() } : {}),
    })
  }

  return (
    <form className="card stack" onSubmit={submit}>
      <h2>Item not in the system</h2>
      <p className="hint">Write what is on the pack. The owner adds it, and its stock goes in then.</p>
      <label>
        Name on the pack
        <input id="unknown-name" value={name} onChange={(e) => setName(e.target.value)} autoFocus required />
      </label>
      <label>
        Barcode (if any)
        <input id="unknown-barcode" inputMode="numeric" value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))} />
      </label>
      <div className="choice" role="group" aria-label="Counted by">
        <button type="button" className={unitType === 'unit' ? 'active' : ''} onClick={() => setUnitType('unit')}>Counted in items</button>
        <button type="button" className={unitType === 'weight_grams' ? 'active' : ''} onClick={() => setUnitType('weight_grams')}>Weighed in kg</button>
      </div>
      <label>
        {unitType === 'unit' ? 'How many items' : 'Weight in kg'}
        <input id="unknown-count" inputMode="decimal" value={count} onChange={(e) => setCount(e.target.value)} required />
      </label>
      <label>
        Expiry date (if any)
        <input id="unknown-expiry" type="date" value={expiry} onChange={(e) => setExpiry(e.target.value)} />
      </label>
      <label>
        Note for the owner
        <input id="unknown-note" value={note} maxLength={300} onChange={(e) => setNote(e.target.value)} />
      </label>
      {error && <p className="error" role="alert">{error}</p>}
      <div className="actions">
        <button type="button" onClick={onCancel}>Cancel</button>
        <button type="submit" className="primary">Add to this delivery</button>
      </div>
    </form>
  )
}
