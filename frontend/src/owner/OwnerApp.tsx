import { useCallback, useEffect, useState } from 'react'

import { ownerFetch, OwnerAPIError, type Dashboard } from './api'
import DashboardView from './DashboardView'
import LoginForm from './LoginForm'
import './owner.css'

/** OwnerApp is the owner's login and dashboard, on its own page at /owner. */
export default function OwnerApp() {
  const [data, setData] = useState<Dashboard | null>(null)
  const [state, setState] = useState<'loading' | 'login' | 'ready' | 'error'>('loading')
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    try {
      setData(await ownerFetch<Dashboard>('/api/v1/dashboard'))
      setState('ready')
    } catch (err) {
      if (err instanceof OwnerAPIError && err.status === 401) {
        setState('login')
      } else {
        setError(err instanceof Error ? err.message : 'Could not load the dashboard.')
        setState('error')
      }
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  async function logout() {
    await ownerFetch('/api/v1/owner/logout', { method: 'POST' }).catch(() => undefined)
    setData(null)
    setState('login')
  }

  return (
    <div className="owner">
      <header className="header">
        <div className="brand">Provisions Owner</div>
        {state === 'ready' && (
          <button type="button" className="settings-link" onClick={logout}>Log out</button>
        )}
      </header>
      {state === 'loading' && <div className="loading">Loading the dashboard…</div>}
      {state === 'login' && <LoginForm onDone={load} />}
      {state === 'error' && <p className="error owner-pad" role="alert">{error}</p>}
      {state === 'ready' && data && <DashboardView data={data} onReload={load} />}
    </div>
  )
}
