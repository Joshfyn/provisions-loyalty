import { useState } from 'react'

import { whenAt } from '../lib/money'
import { ownerFetch } from './api'

/** Feedback is the owner's rating of a vendor for one inbound. */
export interface Feedback {
  purchase_order_id: string
  rating: number
  comment: string | null
  updated_at: string
}

/** Vendor is how to reach an inbound's vendor and how they have done before. */
export interface Vendor {
  phone_number: string | null
  email: string | null
  average_rating: number | null
  rating_count: number
  recent_feedback: Feedback[]
}

function stars(n: number): string {
  return '★'.repeat(n) + '☆'.repeat(5 - n)
}

/** VendorCard shows how to reach the vendor, their rating and recent feedback, and lets the owner fix the contact. */
export function VendorCard({ supplierID, name, vendor, onChanged }: { supplierID: number; name: string; vendor: Vendor; onChanged: () => void }) {
  const [editing, setEditing] = useState(false)
  const [phone, setPhone] = useState(vendor.phone_number ?? '')
  const [email, setEmail] = useState(vendor.email ?? '')
  const [error, setError] = useState('')

  async function save() {
    setError('')
    try {
      await ownerFetch(`/api/v1/suppliers/${supplierID}`, { method: 'PATCH', body: JSON.stringify({ phone_number: phone.trim(), email: email.trim() }) })
      setEditing(false)
      onChanged()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save the contact.')
    }
  }

  return (
    <section className="link-box stack vendor" aria-label="Vendor">
      <div className="line-head">
        <h3>Vendor: {name}</h3>
        {vendor.average_rating !== null && (
          <span className="rating" title={`${vendor.average_rating} out of 5`}>
            {stars(Math.round(vendor.average_rating))} <span className="muted">{vendor.average_rating} from {vendor.rating_count}</span>
          </span>
        )}
      </div>
      {editing ? (
        <div className="form-row">
          <label>
            Phone
            <input id="vendor-phone" inputMode="tel" value={phone} onChange={(e) => setPhone(e.target.value)} />
          </label>
          <label>
            Email
            <input id="vendor-email" type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
          </label>
          <div className="actions">
            <button type="button" onClick={() => setEditing(false)}>Cancel</button>
            <button type="button" className="primary" onClick={() => void save()}>Save contact</button>
          </div>
        </div>
      ) : (
        <p className="vendor-contact">
          {vendor.phone_number && <a href={`tel:${vendor.phone_number}`}>{vendor.phone_number}</a>}
          {vendor.email && <a href={`mailto:${vendor.email}`}>{vendor.email}</a>}
          {!vendor.phone_number && !vendor.email && <span className="muted">No phone or email yet.</span>}
          <button type="button" className="link" onClick={() => setEditing(true)}>Change contact</button>
        </p>
      )}
      {error && <p className="error" role="alert">{error}</p>}
      {vendor.recent_feedback.length > 0 && (
        <details>
          <summary>Earlier feedback ({vendor.recent_feedback.length})</summary>
          <ul className="rows">
            {vendor.recent_feedback.map((f) => (
              <li key={f.purchase_order_id}>
                <span><span className="rating">{stars(f.rating)}</span> {f.comment ?? <span className="muted">No comment</span>}</span>
                <span className="muted">{whenAt(f.updated_at)}</span>
              </li>
            ))}
          </ul>
        </details>
      )}
    </section>
  )
}

/** NotesCard shows an inbound's notes and lets the owner change them. */
export function NotesCard({ orderID, notes, onChanged }: { orderID: string; notes: string | null; onChanged: () => void }) {
  const [text, setText] = useState(notes ?? '')
  const [saved, setSaved] = useState('')
  const [error, setError] = useState('')

  async function save() {
    setError('')
    try {
      await ownerFetch(`/api/v1/purchase-orders/${orderID}`, { method: 'PATCH', body: JSON.stringify({ notes: text }) })
      setSaved('Notes saved.')
      onChanged()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save the notes.')
    }
  }

  return (
    <section className="stack" aria-label="Notes">
      <label>
        Notes
        <textarea id="inbound-notes" rows={3} maxLength={1000} value={text} placeholder="Such as: pay on delivery, call before coming" onChange={(e) => { setText(e.target.value); setSaved('') }} />
      </label>
      <div className="actions">
        {saved && <span className="done" role="status">{saved}</span>}
        <button type="button" disabled={text === (notes ?? '')} onClick={() => void save()}>Save notes</button>
      </div>
      {error && <p className="error" role="alert">{error}</p>}
    </section>
  )
}

/** FeedbackForm lets the owner rate the vendor for this inbound, 1 to 5 stars, with a comment. On a trip it rates one seller. */
export function FeedbackForm({
  orderID,
  feedback,
  onChanged,
  seller,
}: {
  orderID: string
  feedback: Feedback | null
  onChanged: () => void
  seller?: { id: number; name: string }
}) {
  const [rating, setRating] = useState(feedback?.rating ?? 0)
  const [comment, setComment] = useState(feedback?.comment ?? '')
  const [error, setError] = useState('')

  async function save() {
    if (rating < 1) {
      setError('Pick 1 to 5 stars.')
      return
    }
    setError('')
    try {
      await ownerFetch(`/api/v1/purchase-orders/${orderID}/feedback`, { method: 'PUT', body: JSON.stringify({ rating, comment, ...(seller ? { supplier_id: seller.id } : {}) }) })
      onChanged()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save the feedback.')
    }
  }

  return (
    <section className="stack" aria-label={seller ? `Feedback for ${seller.name}` : 'Feedback for the vendor'}>
      {!seller && <h3>Feedback for the vendor</h3>}
      {!seller && <p className="hint">How did the vendor do on this inbound? On time, right amounts, good quality?</p>}
      <div className="star-pick" role="radiogroup" aria-label="Rating">
        {[1, 2, 3, 4, 5].map((n) => (
          <button key={n} type="button" role="radio" aria-checked={rating === n} aria-label={`${n} star${n === 1 ? '' : 's'}`} className={n <= rating ? 'on' : ''} onClick={() => setRating(n)}>
            ★
          </button>
        ))}
      </div>
      <label>
        Comment (optional)
        <textarea id="feedback-comment" rows={2} maxLength={500} value={comment} placeholder="Such as: 2 cartons were thawed" onChange={(e) => setComment(e.target.value)} />
      </label>
      {feedback && <p className="muted">Last saved {whenAt(feedback.updated_at)}.</p>}
      {error && <p className="error" role="alert">{error}</p>}
      <div className="actions">
        <button type="button" className="primary" onClick={() => void save()}>{feedback ? 'Update feedback' : 'Save feedback'}</button>
      </div>
    </section>
  )
}

/** TripSeller is a vendor who sold items on a shopping trip. */
export interface TripSeller {
  supplier_id: number
  name: string
  phone_number: string | null
  email: string | null
  feedback: Feedback | null
}

/** TripSellers shows each seller on a trip, how to reach them, and a rating for each. */
export function TripSellers({ orderID, sellers, canRate, onChanged }: { orderID: string; sellers: TripSeller[]; canRate: boolean; onChanged: () => void }) {
  if (sellers.length === 0) {
    return <p className="muted">No sellers were named on this trip.</p>
  }
  return (
    <section className="stack" aria-label="Sellers">
      <h3>Sellers on this trip</h3>
      {sellers.map((s) => (
        <div key={s.supplier_id} className="link-box stack vendor">
          <div className="line-head">
            <strong>{s.name}</strong>
            <span className="vendor-contact">
              {s.phone_number && <a href={`tel:${s.phone_number}`}>{s.phone_number}</a>}
              {s.email && <a href={`mailto:${s.email}`}>{s.email}</a>}
            </span>
          </div>
          {canRate && (
            <FeedbackForm key={`fb-${s.supplier_id}-${s.feedback?.updated_at ?? ''}`} orderID={orderID} feedback={s.feedback} onChanged={onChanged} seller={{ id: s.supplier_id, name: s.name }} />
          )}
        </div>
      ))}
    </section>
  )
}
