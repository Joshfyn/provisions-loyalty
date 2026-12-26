import { useCallback, useEffect, useState, type FormEvent } from 'react'

import { ownerFetch } from './api'

interface StaffMember {
  id: string
  name: string
  username: string
  role: string
  is_active: boolean
}

/** StaffView lets the owner add staff who receive deliveries, switch them off and set new PINs. */
export default function StaffView() {
  const [staff, setStaff] = useState<StaffMember[]>([])
  const [name, setName] = useState('')
  const [username, setUsername] = useState('')
  const [pin, setPin] = useState('')
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    try {
      setStaff((await ownerFetch<{ staff: StaffMember[] }>('/api/v1/staff')).staff)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load staff.')
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  async function add(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    setMessage('')
    try {
      await ownerFetch('/api/v1/staff', { method: 'POST', body: JSON.stringify({ name, username, pin }) })
      setMessage(`${name} can now log in at /receive with username ${username.toLowerCase()} and the PIN you set.`)
      setName('')
      setUsername('')
      setPin('')
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not add the staff member.')
    } finally {
      setBusy(false)
    }
  }

  async function change(member: StaffMember, body: Record<string, unknown>, done: string) {
    setError('')
    setMessage('')
    try {
      await ownerFetch(`/api/v1/staff/${member.id}`, { method: 'PATCH', body: JSON.stringify(body) })
      setMessage(done)
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save the change.')
    }
  }

  function newPIN(member: StaffMember) {
    const next = window.prompt(`New PIN for ${member.name} (4 to 8 digits)`)
    if (next && /^\d{4,8}$/.test(next)) {
      void change(member, { pin: next }, `${member.name} has a new PIN and was logged out.`)
    } else if (next) {
      setError('A PIN is 4 to 8 digits.')
    }
  }

  return (
    <main className="owner-pad dashboard">
      <form className="card stack" onSubmit={add}>
        <h2>Add a staff member</h2>
        <p className="hint">Staff can receive deliveries and note items that aren't in the system. They can't add products or see cost prices.</p>
        <div className="form-row">
          <label>
            Name
            <input id="staff-name" value={name} maxLength={80} onChange={(e) => setName(e.target.value)} required />
          </label>
          <label>
            Username
            <input id="staff-new-username" autoCapitalize="none" value={username} maxLength={32} onChange={(e) => setUsername(e.target.value)} required />
          </label>
          <label>
            PIN (4 to 8 digits)
            <input id="staff-pin" inputMode="numeric" value={pin} onChange={(e) => setPin(e.target.value.replace(/\D/g, '').slice(0, 8))} required />
          </label>
        </div>
        <div className="actions">
          <button type="submit" className="primary" disabled={busy || pin.length < 4}>Add staff member</button>
        </div>
      </form>
      {message && <p className="done" role="status">{message}</p>}
      {error && <p className="error" role="alert">{error}</p>}
      <section className="card">
        <h2>Staff</h2>
        {staff.length === 0 && <p className="muted">No staff yet.</p>}
        <ul className="rows">
          {staff.map((m) => (
            <li key={m.id}>
              <span>
                {m.name} <span className="muted">· {m.username}{!m.is_active && ' · switched off'}</span>
              </span>
              <span className="row-end">
                {m.is_active && <button type="button" className="link" onClick={() => newPIN(m)}>New PIN</button>}
                <button type="button" className="link" onClick={() => void change(m, { is_active: !m.is_active }, m.is_active ? `${m.name} is switched off.` : `${m.name} is switched back on.`)}>
                  {m.is_active ? 'Switch off' : 'Switch on'}
                </button>
              </span>
            </li>
          ))}
        </ul>
      </section>
    </main>
  )
}
