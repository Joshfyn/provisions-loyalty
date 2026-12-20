import { useState, type FormEvent } from 'react'

import { CatalogueError, refreshCatalogue } from '../lib/catalogue'
import { getSettings, saveSettings, type TillDatabase } from '../lib/db'

interface Props {
  db: TillDatabase
  onReady: () => void
  // waiting is set when an already paired till must pair again; its sales stay safe meanwhile
  waiting?: number
}

/** SetupScreen takes the till key from the owner and loads the products once, so the till can then sell offline. */
export default function SetupScreen({ db, onReady, waiting }: Props) {
  const [key, setKey] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    const previous = await getSettings(db)
    try {
      await saveSettings(db, { ...previous, deviceKey: key.trim() })
      await refreshCatalogue(db)
      onReady()
    } catch (err) {
      if (previous) {
        await saveSettings(db, previous)
      } else {
        await db.delete('settings', 'till')
      }
      setError(err instanceof CatalogueError ? err.message : 'Could not reach the server. Check the network and try again.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="setup">
      <form onSubmit={submit} className="card">
        {waiting === undefined ? (
          <>
            <h1>Set up this till</h1>
            <p>Paste the till key the owner made with <code>create-device</code>. The till needs the network once, to load the products.</p>
          </>
        ) : (
          <>
            <h1>Pair this till again</h1>
            <p>The server no longer accepts this till's key. Ask the owner for a new one. {waiting === 1 ? '1 sale is' : `${waiting} sales are`} safe on this till and will sync once it is paired.</p>
          </>
        )}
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
