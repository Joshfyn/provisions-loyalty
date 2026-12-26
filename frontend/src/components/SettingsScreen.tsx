import { useEffect, useState, type FormEvent } from 'react'

import { getSettings, listUnknownBarcodes, saveSettings, type PaperWidth, type TillDatabase, type UnknownBarcode } from '../lib/db'
import { SCALE_LAYOUTS, type ScaleLayout } from '../lib/scan'

interface Props {
  db: TillDatabase
  onBack: () => void
  onSaved: () => void
}

function layoutKey(layout?: ScaleLayout | null): string {
  return layout ? `${layout.pluLength}-${layout.value}` : 'none'
}

/** SettingsScreen sets how the weighing scale prints labels, and lists unknown barcodes for the owner to link. */
export default function SettingsScreen({ db, onBack, onSaved }: Props) {
  const [layout, setLayout] = useState('none')
  const [unknown, setUnknown] = useState<UnknownBarcode[]>([])
  const [copied, setCopied] = useState(false)
  const [paper, setPaper] = useState<PaperWidth>(80)
  const [storeName, setStoreName] = useState('')
  const [nameSaved, setNameSaved] = useState(false)

  useEffect(() => {
    void getSettings(db).then((s) => {
      setLayout(layoutKey(s?.scaleLayout))
      setPaper(s?.paperWidth ?? 80)
      setStoreName(s?.storeName ?? 'Provisions Store')
    })
    void listUnknownBarcodes(db).then(setUnknown)
  }, [db])

  async function chooseLayout(key: string) {
    setLayout(key)
    const settings = await getSettings(db)
    if (settings) {
      await saveSettings(db, { ...settings, scaleLayout: SCALE_LAYOUTS.find((l) => layoutKey(l.layout) === key)?.layout ?? null })
      onSaved()
    }
  }

  async function choosePaper(width: PaperWidth) {
    setPaper(width)
    const settings = await getSettings(db)
    if (settings) {
      await saveSettings(db, { ...settings, paperWidth: width })
      onSaved()
    }
  }

  async function saveStoreName(e: FormEvent) {
    e.preventDefault()
    const settings = await getSettings(db)
    if (settings && storeName.trim()) {
      await saveSettings(db, { ...settings, storeName: storeName.trim() })
      setNameSaved(true)
      onSaved()
    }
  }

  async function copy() {
    const rows = unknown.map((u) => [u.code, u.picked_sku ?? '', String(u.times_scanned), u.first_seen_at].join(','))
    await navigator.clipboard.writeText(['barcode,picked_sku,times_scanned,first_seen_at', ...rows].join('\n') + '\n')
    setCopied(true)
  }

  return (
    <main className="rejected">
      <div className="rejected-top">
        <button type="button" onClick={onBack}>Back to sale</button>
        <h1>Till settings</h1>
      </div>

      <form className="card settings-block" onSubmit={(e) => void saveStoreName(e)}>
        <h2>Store name</h2>
        <p className="muted">Printed at the top of every receipt from this till.</p>
        <div className="customer-row">
          <input id="store-name" aria-label="Store name" maxLength={40} value={storeName} onChange={(e) => { setStoreName(e.target.value); setNameSaved(false) }} required />
          <button type="submit" className="primary">Save</button>
        </div>
        {nameSaved && <p className="done" role="status">Saved.</p>}
      </form>

      <section className="card settings-block">
        <h2>Receipt printer</h2>
        <p className="muted">The width of the thermal paper roll.</p>
        <div className="toggle" role="group" aria-label="Paper width">
          {([58, 80] as const).map((w) => (
            <button type="button" key={w} className={paper === w ? 'active' : ''} onClick={() => void choosePaper(w)}>{w} mm</button>
          ))}
        </div>
      </section>

      <section className="card settings-block">
        <h2>Scale labels</h2>
        <p className="muted">How the weighing scale prints its barcode labels. Check the scale's manual or a printed label.</p>
        <select value={layout} onChange={(e) => void chooseLayout(e.target.value)} aria-label="Scale label layout">
          <option value="none">No scale labels</option>
          {SCALE_LAYOUTS.map((l) => (
            <option key={layoutKey(l.layout)} value={layoutKey(l.layout)}>{l.label}</option>
          ))}
        </select>
      </section>

      <section className="card settings-block">
        <div className="rejected-top">
          <h2>Unknown barcodes</h2>
          <button type="button" onClick={copy} disabled={unknown.length === 0}>{copied ? 'Copied' : 'Copy as CSV'}</button>
        </div>
        <p className="muted">Codes this till didn't know, with the item the cashier picked. Link them to products from the owner tools.</p>
        {unknown.length === 0 ? (
          <p className="muted">None yet.</p>
        ) : (
          <table>
            <thead>
              <tr><th>Barcode</th><th>Picked item</th><th>Scans</th></tr>
            </thead>
            <tbody>
              {unknown.map((u) => (
                <tr key={u.code}><td className="code">{u.code}</td><td>{u.picked_sku ?? 'not picked'}</td><td>{u.times_scanned}</td></tr>
              ))}
            </tbody>
          </table>
        )}
      </section>
    </main>
  )
}
