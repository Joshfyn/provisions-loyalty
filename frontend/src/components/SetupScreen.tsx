import { useState, type FormEvent } from 'react'

import { CatalogueError, refreshCatalogue } from '../lib/catalogue'
import { saveSettings, type TillDatabase } from '../lib/db'

interface Props {
  db: TillDatabase
  onReady: () => void
}

/** SetupScreen takes the till key from the owner and loads the products once, so the till can then sell offline. */
export default function SetupScreen({ db, onReady }: Props) {
  const [key, setKey] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await saveSettings(db, { deviceKey: key.trim() })
      await refreshCatalogue(db)
      onReady()
    } catch (err) {
      await db.delete('settings', 'till')
      setError(err instanceof CatalogueError ? err.message : 'Could not reach the server. Check the network and try again.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="setup">
      <form onSubmit={submit} className="card">
        <h1>Set up this till</h1>
        <p>Paste the till key the owner made with <code>create-device</code>. The till needs the network once, to load the products.</p>
        <label>
          Till key
          <input value={key} onChange={(e) => setKey(e.target.value)} placeholder="till_…" autoFocus required />
        </label>
        {error && <p className="error" role="alert">{error}</p>}
        <button type="submit" className="primary" disabled={busy || !key.trim()}>
          {busy ? 'Loading products…' : 'Save and load products'}
        </button>
      </form>
    </main>
  )
}
