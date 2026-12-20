import { useEffect, useState } from 'react'

import { ownerFetch } from './api'

interface Template {
  name: string
  label: string
  sms: string
}

interface Result {
  queued: number
  skipped_no_consent: number
  skipped_already_messaged_today: number
}

interface Props {
  onSent: () => void
}

const SEGMENTS = [
  { value: 'at_risk', label: 'Stopped coming' },
  { value: 'household', label: 'Households' },
  { value: 'commercial', label: 'Commercial' },
  { value: 'all', label: 'Everyone' },
]

/**
 * SendMessage sends an approved message to a segment. The server only sends to customers who agreed,
 * at most one marketing message per customer per day.
 */
export default function SendMessage({ onSent }: Props) {
  const [templates, setTemplates] = useState<Template[]>([])
  const [segment, setSegment] = useState('at_risk')
  const [template, setTemplate] = useState('')
  const [confirming, setConfirming] = useState(false)
  const [result, setResult] = useState<Result | null>(null)
  const [error, setError] = useState('')
  // one key per send, so a double tap or a retry queues it once
  const [key, setKey] = useState(() => crypto.randomUUID())

  useEffect(() => {
    void ownerFetch<{ templates: Template[] }>('/api/v1/campaigns/templates').then((r) => {
      setTemplates(r.templates)
      setTemplate(r.templates[0]?.name ?? '')
    })
  }, [])

  async function send() {
    setError('')
    try {
      setResult(await ownerFetch<Result>('/api/v1/campaigns', { method: 'POST', body: JSON.stringify({ idempotency_key: key, segment, template }) }))
      setKey(crypto.randomUUID())
      setConfirming(false)
      onSent()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not send.')
    }
  }

  const chosen = templates.find((t) => t.name === template)
  return (
    <section className="card send-message">
      <h2>Message a group</h2>
      <div className="form-row">
        <label>
          To
          <select value={segment} onChange={(e) => { setSegment(e.target.value); setConfirming(false) }}>
            {SEGMENTS.map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
          </select>
        </label>
        <label>
          Message
          <select value={template} onChange={(e) => { setTemplate(e.target.value); setConfirming(false) }}>
            {templates.map((t) => <option key={t.name} value={t.name}>{t.label}</option>)}
          </select>
        </label>
      </div>
      {chosen && <p className="preview">{chosen.sms}</p>}
      <p className="muted">Only customers who agreed to messages get it, and nobody gets more than one of these a day.</p>
      {error && <p className="error" role="alert">{error}</p>}
      {result && (
        <p className="done" role="status">
          Sent to {result.queued}. Skipped {result.skipped_no_consent} who didn't agree and {result.skipped_already_messaged_today} already messaged today.
        </p>
      )}
      {confirming ? (
        <div className="actions">
          <button type="button" onClick={() => setConfirming(false)}>Cancel</button>
          <button type="button" className="primary" onClick={send}>Yes, send now</button>
        </div>
      ) : (
        <button type="button" className="primary" disabled={!template} onClick={() => { setResult(null); setConfirming(true) }}>Send…</button>
      )}
    </section>
  )
}
