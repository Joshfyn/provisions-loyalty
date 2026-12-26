import { formatGrams } from './weight'
import { getSettings, type Product, type Sale, type TillDatabase } from './db'

const SNAPSHOT_KEY = 'levels'

/** CartQuantity is an item already in the sale being rung up. */
export interface CartQuantity {
  sku: string
  quantityOrGrams: number
}

/** refreshStock saves the server's stock levels on the device. Failing quietly is fine: the last levels stay. */
export async function refreshStock(db: TillDatabase, fetcher: typeof fetch = fetch): Promise<void> {
  const settings = await getSettings(db)
  if (!settings) {
    return
  }
  try {
    const res = await fetcher('/api/v1/stock-levels', { headers: { 'X-DEVICE-KEY': settings.deviceKey } })
    if (!res.ok) {
      return
    }
    const body = (await res.json()) as { levels: { sku: string; quantity_on_hand: number }[] }
    const levels = Object.fromEntries(body.levels.map((l) => [l.sku, l.quantity_on_hand]))
    await db.put('stock', { levels, at: new Date().toISOString() }, SNAPSHOT_KEY)
  } catch {
    // offline: keep selling from the last levels
  }
}

/**
 * availableStock is what each item has left on this till: the server's last level less this till's sales
 * that haven't synced yet. It is null when the till has never loaded stock, so nothing is blocked.
 */
export async function availableStock(db: TillDatabase): Promise<Record<string, number> | null> {
  const snapshot = await db.get('stock', SNAPSHOT_KEY)
  if (!snapshot) {
    return null
  }
  const left: Record<string, number> = { ...snapshot.levels }
  const pending = (await db.getAllFromIndex('outbox', 'status', 'pending')) as Sale[]
  for (const sale of pending) {
    for (const item of sale.items) {
      if (item.sku in left) {
        left[item.sku] -= item.quantity_or_grams
      }
    }
  }
  return left
}

function amount(product: Product, q: number): string {
  return product.unit_type === 'weight_grams' ? formatGrams(q) : `${q}`
}

/**
 * stockProblem says why the till shows too little of an item, or returns null: out of stock, or only some left
 * once what is already in the sale is counted. The cashier can still sell it; the server leaves the owner a note.
 * Items the till has no level for are fine.
 */
export function stockProblem(product: Product, quantityOrGrams: number, available: Record<string, number> | null, cart: CartQuantity[]): string | null {
  if (!available || !(product.sku in available)) {
    return null
  }
  const inCart = cart.filter((l) => l.sku === product.sku).reduce((sum, l) => sum + l.quantityOrGrams, 0)
  const left = Math.max(0, available[product.sku] - inCart)
  if (left <= 0) {
    return inCart > 0 ? `No more ${product.name} in stock: it is all in this sale.` : `${product.name} is out of stock.`
  }
  if (quantityOrGrams > left) {
    return `Only ${amount(product, left)} of ${product.name} left.`
  }
  return null
}

