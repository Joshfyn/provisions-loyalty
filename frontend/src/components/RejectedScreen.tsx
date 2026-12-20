import { useState } from 'react'

import type { Sale } from '../lib/db'
import { formatNaira } from '../lib/money'

interface Props {
  sales: Sale[]
  onBack: () => void
}

const HEADER = ['sale_id', 'occurred_at', 'reason', 'message', 'customer_phone', 'payment_method', 'total_kobo', 'items']

function csvCell(value: string): string {
  return /[",\n]/.test(value) ? `"${value.replace(/"/g, '""')}"` : value
}

/** rejectedCSV writes the rejected sales with their reasons, one per row. */
export function rejectedCSV(sales: Sale[]): string {
  const rows = sales.map((s) => [
    s.idempotency_key,
    s.occurred_at,
    s.rejection?.code ?? '',
    s.rejection?.message ?? '',
    s.customer_phone ?? '',
    s.payment_method,
    String(s.total_amount_kobo),
    s.items.map((i) => `${i.sku} x ${i.quantity_or_grams} @ ${i.unit_price_kobo}`).join('; '),
  ])
  return [HEADER, ...rows].map((r) => r.map(csvCell).join(',')).join('\n') + '\n'
}

/** RejectedScreen shows the supervisor every sale the server refused, with its reason, and copies them as CSV. */
export default function RejectedScreen({ sales, onBack }: Props) {
  const [copied, setCopied] = useState(false)

  async function copy() {
    await navigator.clipboard.writeText(rejectedCSV(sales))
    setCopied(true)
  }

  return (
    <main className="rejected">
      <div className="rejected-top">
        <button type="button" onClick={onBack}>Back to sale</button>
        <h1>Rejected sales</h1>
        <button type="button" className="primary" onClick={copy} disabled={sales.length === 0}>
          {copied ? 'Copied' : 'Copy as CSV'}
        </button>
      </div>
      <p className="muted">The server refused these. They are not counted. Show them to the supervisor to fix by hand.</p>
      <table>
        <thead>
          <tr>
            <th>When</th>
            <th>Reason</th>
            <th>Total</th>
            <th>Items</th>
          </tr>
        </thead>
        <tbody>
          {sales.map((s) => (
            <tr key={s.idempotency_key}>
              <td>{new Date(s.occurred_at).toLocaleString()}</td>
              <td>
                <strong className="code">{s.rejection?.code}</strong>
                <div className="muted">{s.rejection?.message}</div>
              </td>
              <td className="num">{formatNaira(s.total_amount_kobo)}</td>
              <td>{s.items.length}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </main>
  )
}
