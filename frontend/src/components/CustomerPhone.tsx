import { useState } from 'react'

import { displayPhone, normalizePhone } from '../lib/phone'

export type Customer = { kind: 'none' } | { kind: 'typed' } | { kind: 'walk-in' } | { kind: 'phone'; e164: string }

interface Props {
  customer: Customer
  onChange: (customer: Customer) => void
}

/** CustomerPhone takes an optional phone, shows it as +234… to confirm, and lets a walk-in skip with one tap. */
export default function CustomerPhone({ customer, onChange }: Props) {
  const [text, setText] = useState('')
  const e164 = normalizePhone(text)

  if (customer.kind === 'walk-in' || customer.kind === 'phone') {
    return (
      <div className="customer chosen">
        <span>{customer.kind === 'walk-in' ? 'Walk-in customer' : `Points to ${displayPhone(customer.e164)}`}</span>
        <button type="button" className="link" onClick={() => { setText(''); onChange({ kind: 'none' }) }}>Change</button>
      </div>
    )
  }
  return (
    <div className="customer">
      <div className="customer-row">
        <input
          inputMode="tel"
          value={text}
          onChange={(e) => {
            setText(e.target.value)
            onChange(e.target.value.trim() ? { kind: 'typed' } : { kind: 'none' })
          }}
          placeholder="Customer phone (optional)"
          aria-label="Customer phone"
        />
        <button type="button" onClick={() => onChange({ kind: 'walk-in' })}>Walk-in</button>
      </div>
      {text.trim() !== '' && (e164 ? (
        <button type="button" className="confirm-phone" onClick={() => onChange({ kind: 'phone', e164 })}>
          Confirm {displayPhone(e164)}
        </button>
      ) : (
        <p className="hint">Not a Nigerian mobile number yet</p>
      ))}
    </div>
  )
}
