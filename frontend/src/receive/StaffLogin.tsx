import { useState, type FormEvent } from 'react'

import { ownerFetch } from '../owner/api'
import type { Me } from './types'

interface Props {
  onDone: (me: Me) => void
}

/** StaffLogin signs a staff member in with a username and PIN. The session lives in an HttpOnly cookie. */
export default function StaffLogin({ onDone }: Props) {
  const [username, setUsername] = useState('')
  const [pin, setPin] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      onDone(await ownerFetch<Me>('/api/v1/receiving/login', { method: 'POST', body: JSON.stringify({ username, pin }) }))
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not log in.')
      setPin('')
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="setup">
      <form className="card" onSubmit={submit}>
        <h1>Receive deliveries</h1>
        <label>
          Username
          <input id="staff-username" autoComplete="username" autoCapitalize="none" value={username} onChange={(e) => setUsername(e.target.value)} autoFocus required />
        </label>
        <label>
          PIN
          <input
            type="password"
            inputMode="numeric"
            autoComplete="current-password"
            pattern="[0-9]{4,8}"
            value={pin}
            onChange={(e) => setPin(e.target.value.replace(/\D/g, '').slice(0, 8))}
            required
          />
        </label>
        {error && <p className="error" role="alert">{error}</p>}
        <button type="submit" className="primary" disabled={busy || !username || pin.length < 4}>{busy ? 'Checking…' : 'Log in'}</button>
        <p className="hint">Ask the owner for your username and PIN. The owner can <a href="/owner">open the dashboard</a> instead.</p>
      </form>
    </main>
  )
}
