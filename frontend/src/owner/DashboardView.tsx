import { formatNaira } from '../lib/money'
import { formatGrams } from '../lib/weight'
import type { Dashboard } from './api'
import SendMessage from './SendMessage'

interface Props {
  data: Dashboard
  onReload: () => void
}

function amount(unitType: string, q: number): string {
  return unitType === 'weight_grams' ? formatGrams(q) : `${q}`
}

/** SalesBars draws the last 14 days of takings as simple bars, labelled for screen readers. */
function SalesBars({ days }: { days: Dashboard['daily'] }) {
  const max = Math.max(1, ...days.map((d) => d.sales_kobo))
  return (
    <div className="bars" role="img" aria-label="Takings for the last 14 days">
      {days.map((d) => (
        <div key={d.day} className="bar-col" title={`${d.day}: ${formatNaira(d.sales_kobo)}, ${d.sales} sales`}>
          <div className="bar" style={{ height: `${Math.max(2, (d.sales_kobo / max) * 100)}%` }} />
          <span className="bar-label">{d.day.slice(8)}</span>
        </div>
      ))}
    </div>
  )
}

/** DashboardView shows sales, customers, stock and expiry on one screen, laid out for a phone first. */
export default function DashboardView({ data, onReload }: Props) {
  const repeatRate = data.active_customers_30d ? Math.round((data.repeat_customers_30d / data.active_customers_30d) * 100) : 0
  const month = new Date().toISOString().slice(0, 7)

  return (
    <main className="owner-pad dashboard">
      <section className="stats">
        <div className="stat">
          <span className="stat-label">Today</span>
          <strong>{formatNaira(data.today.sales_kobo)}</strong>
          <span className="muted">{data.today.sales} sales</span>
        </div>
        <div className="stat">
          <span className="stat-label">Stock value</span>
          <strong>{formatNaira(data.stock_value_kobo)}</strong>
          <span className="muted">at average cost</span>
        </div>
        <div className="stat">
          <span className="stat-label">Repeat customers (30 days)</span>
          <strong>{repeatRate}%</strong>
          <span className="muted">{data.repeat_customers_30d} of {data.active_customers_30d}</span>
        </div>
        <div className="stat">
          <span className="stat-label">Stopped coming</span>
          <strong>{data.at_risk_count}</strong>
          <span className="muted">regulars at risk</span>
        </div>
      </section>

      <section className="card">
        <h2>Takings, last 14 days</h2>
        <SalesBars days={data.daily} />
      </section>

      <div className="two-col">
        <section className="card">
          <h2>Low stock</h2>
          {data.low_stock.length === 0 ? <p className="muted">Nothing below its reorder point.</p> : (
            <ul className="rows">
              {data.low_stock.map((l) => (
                <li key={l.sku}><span>{l.name}</span><span className="warn-text">{amount(l.unit_type, l.on_hand)} / {amount(l.unit_type, l.reorder_point)}</span></li>
              ))}
            </ul>
          )}
        </section>

        <section className="card">
          <h2>Expiring this week</h2>
          {data.expiring_this_week.length === 0 ? <p className="muted">Nothing expires in the next 7 days.</p> : (
            <>
              <p className="muted">Worth {formatNaira(data.expiring_value_kobo)} at cost</p>
              <ul className="rows">
                {data.expiring_this_week.map((b, i) => (
                  <li key={`${b.sku}-${i}`}>
                    <span>{b.name} · {amount(b.unit_type, b.quantity)}</span>
                    <span className={b.days_left <= 2 ? 'warn-text' : ''}>{b.days_left < 0 ? 'expired' : `${b.days_left} days`}</span>
                  </li>
                ))}
              </ul>
            </>
          )}
        </section>

        <section className="card">
          <h2>Top products, 30 days</h2>
          <ul className="rows">
            {data.top_products.map((p) => (
              <li key={p.sku}><span>{p.name}</span><span>{formatNaira(p.sales_kobo)}</span></li>
            ))}
          </ul>
        </section>

        <section className="card">
          <h2>Customers</h2>
          <ul className="rows">
            {Object.entries(data.segments).map(([name, n]) => (
              <li key={name}><span className="cap">{name}</span><span>{n}</span></li>
            ))}
          </ul>
          {data.at_risk.length > 0 && (
            <>
              <h3>Stopped coming, highest spenders</h3>
              <ul className="rows">
                {data.at_risk.map((c) => (
                  <li key={c.phone}><span>{c.name ?? c.phone}</span><span>{c.days_since_last_visit} days ago</span></li>
                ))}
              </ul>
            </>
          )}
        </section>
      </div>

      <SendMessage onSent={onReload} />

      <section className="card">
        <h2>Exports</h2>
        <p className="muted">CSV files for your records. Phone numbers are masked.</p>
        <div className="export-links">
          <a className="button-link" href="/api/v1/exports/customers.csv" download>Customers</a>
          <a className="button-link" href={`/api/v1/exports/sales.csv?month=${month}`} download>Sales this month</a>
          <a className="button-link" href="/api/v1/reports/stock-value?format=csv" download>Stock value</a>
          <a className="button-link" href={`/api/v1/reports/losses?format=csv&month=${month}`} download>Losses this month</a>
        </div>
      </section>
    </main>
  )
}
