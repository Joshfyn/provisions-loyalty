import { useState, type FormEvent } from 'react'

import { ownerFetch } from './api'

interface Props {
  onDone: () => void
}

/** LoginForm checks the owner's password and starts a session held in an HttpOnly cookie. */
export default function LoginForm({ onDone }: Props) {
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await ownerFetch('/api/v1/owner/login', { method: 'POST', body: JSON.stringify({ password }) })
      onDone()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not log in.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="setup">
      <form className="card" onSubmit={submit}>
        <h1>Owner login</h1>
        <label>
          Password
          <input type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} autoFocus required />
        </label>
        {error && <p className="error" role="alert">{error}</p>}
        <button type="submit" className="primary" disabled={busy || !password}>{busy ? 'Checking…' : 'Log in'}</button>
      </form>
    </main>
  )
}
