import { useState, type FormEvent } from 'react'

import { formatNaira } from '../lib/money'
import { priceAt, promoPrice, type Promotion } from '../lib/pricing'
import { parseNaira, type UnitType } from '../lib/receiving'
import { ownerFetch } from './api'

interface Props {
  sku: string
  unitType: UnitType
  priceKobo: number
  promotions: Promotion[]
  onChanged: () => void
}

/** lagosDate turns a YYYY-MM-DD day into the start of that day in Lagos. */
function lagosDate(day: string): string {
  return `${day}T00:00:00+01:00`
}

/** dayAfter is the next YYYY-MM-DD, so a sale "to 31 Jan" runs through the whole of 31 Jan. */
function dayAfter(day: string): string {
  const d = new Date(`${day}T12:00:00Z`)
  d.setUTCDate(d.getUTCDate() + 1)
  return d.toISOString().slice(0, 10)
}

function todayLagos(): string {
  return new Date(Date.now() + 60 * 60 * 1000).toISOString().slice(0, 10)
}

function showDay(iso: string): string {
  return new Date(iso).toLocaleDateString('en-NG', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'Africa/Lagos' })
}

/** SalePrices lists a product's sale prices and lets the owner add one (percent or naira off) or end one. */
export default function SalePrices({ sku, unitType, priceKobo, promotions, onChanged }: Props) {
  const [kind, setKind] = useState<Promotion['kind']>('percent')
  const [value, setValue] = useState('')
  const [from, setFrom] = useState(todayLagos())
  const [to, setTo] = useState('')
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const per = unitType === 'weight_grams' ? ' / kg' : ''

  const amount = kind === 'percent' ? (/^\d{1,2}$/.test(value.trim()) ? Number(value) : null) : parseNaira(value)
  const preview = amount && amount > 0 ? promoPrice(priceKobo, kind, amount) : null
  const runningNow = priceAt({ unit_price_kobo: priceKobo, promotions }, new Date()).promo

  async function add(e: FormEvent) {
    e.preventDefault()
    if (!amount || (kind === 'percent' && amount > 90)) {
      setMessage({ ok: false, text: kind === 'percent' ? 'Enter a percent from 1 to 90.' : 'Enter the naira off, such as 500.' })
      return
    }
    if (!to || to < from) {
      setMessage({ ok: false, text: 'Pick a last day on or after the first day.' })
      return
    }
    setBusy(true)
    try {
      // a sale that starts today starts now, so it shows on tills straight away
      const startsAt = from === todayLagos() ? new Date().toISOString() : lagosDate(from)
      await ownerFetch(`/api/v1/products/${encodeURIComponent(sku)}/promotions`, {
        method: 'POST',
        body: JSON.stringify({ kind, value: amount, starts_at: startsAt, ends_at: lagosDate(dayAfter(to)) }),
      })
      setValue('')
      setTo('')
      setMessage({ ok: true, text: 'Sale price added. Tills pick it up at their next sync.' })
      onChanged()
    } catch (err) {
      setMessage({ ok: false, text: err instanceof Error ? err.message : 'Could not add the sale price.' })
    } finally {
      setBusy(false)
    }
  }

  async function end(id: number) {
    setBusy(true)
    try {
      await ownerFetch(`/api/v1/products/${encodeURIComponent(sku)}/promotions/${id}/cancel`, { method: 'POST' })
      setMessage({ ok: true, text: 'Sale price ended.' })
      onChanged()
    } catch (err) {
      setMessage({ ok: false, text: err instanceof Error ? err.message : 'Could not end the sale price.' })
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="card stack">
      <h3>Sale price</h3>
      <p className="hint">Take a percent or an amount off for a set time. Tills charge the sale price on those days, even offline.</p>
      {promotions.length > 0 && (
        <ul className="rows promo-list">
          {promotions.map((p) => (
            <li key={p.id}>
              <span>
                <strong>{p.kind === 'percent' ? `${p.value}% off` : `${formatNaira(p.value)} off`}</strong>
                {' → '}{formatNaira(promoPrice(priceKobo, p.kind, p.value))}{per}
                <span className="muted"> · {showDay(p.starts_at)} to {showDay(new Date(Date.parse(p.ends_at) - 1).toISOString())}</span>
                {runningNow?.id === p.id && <span className="status-pill ok"> On now</span>}
              </span>
              <button type="button" disabled={busy} onClick={() => end(p.id)}>End</button>
            </li>
          ))}
        </ul>
      )}
      <form className="stack" onSubmit={add}>
        <div className="toggle" role="group" aria-label="Discount type">
          <button type="button" className={kind === 'percent' ? 'active' : ''} onClick={() => setKind('percent')}>% off</button>
          <button type="button" className={kind === 'amount' ? 'active' : ''} onClick={() => setKind('amount')}>₦ off</button>
        </div>
        <div className="form-row">
          <label>
            {kind === 'percent' ? 'Percent off' : `Naira off${per}`}
            <input id="promo-value" inputMode="decimal" value={value} onChange={(e) => setValue(e.target.value)} placeholder={kind === 'percent' ? '10' : '500'} required />
          </label>
          <label>
            First day
            <input id="promo-from" type="date" min={todayLagos()} value={from} onChange={(e) => setFrom(e.target.value)} required />
          </label>
          <label>
            Last day
            <input id="promo-to" type="date" min={from} value={to} onChange={(e) => setTo(e.target.value)} required />
          </label>
        </div>
        {preview !== null && (
          <p className="muted" id="promo-preview">{formatNaira(priceKobo)}{per} becomes {formatNaira(preview)}{per}</p>
        )}
        {message && <p className={message.ok ? 'done' : 'error'} role={message.ok ? 'status' : 'alert'}>{message.text}</p>}
        <div className="actions">
          <button type="submit" className="primary" disabled={busy}>Add sale price</button>
        </div>
      </form>
    </section>
  )
}
