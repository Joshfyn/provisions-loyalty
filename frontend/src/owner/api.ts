/** OwnerAPIError carries the HTTP status, so a 401 can send the owner back to the login. */
export class OwnerAPIError extends Error {
  constructor(message: string, readonly status: number) {
    super(message)
  }
}

/** ownerFetch calls an owner route with the session cookie and returns the JSON body. */
export async function ownerFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, { credentials: 'same-origin', ...init, headers: { 'Content-Type': 'application/json', ...init?.headers } })
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { message?: string; error?: string }
    throw new OwnerAPIError(body.message ?? body.error ?? `The server answered ${res.status}.`, res.status)
  }
  return (res.status === 204 ? undefined : await res.json()) as T
}

export interface DaySales {
  day: string
  sales_kobo: number
  sales: number
}

export interface Dashboard {
  today: DaySales
  daily: DaySales[]
  active_customers_30d: number
  repeat_customers_30d: number
  segments: Record<string, number>
  at_risk_count: number
  at_risk: { phone: string; name: string | null; days_since_last_visit: number; spend_90d_kobo: number }[]
  top_products: { sku: string; name: string; unit_type: string; quantity_or_grams: number; sales_kobo: number }[]
  stock_value_kobo: number
  low_stock: { sku: string; name: string; unit_type: string; on_hand: number; reorder_point: number }[]
  expiring_this_week: { sku: string; name: string; unit_type: string; expiry_date: string; days_left: number; quantity: number; value_kobo: number }[]
  expiring_value_kobo: number
}
