import { formatGrams } from './weight'
import { getSettings, type Product, type Sale, type TillDatabase } from './db'
import { heldBySku, listHeld } from './holds'

const SNAPSHOT_KEY = 'levels'

/** CartQuantity is an item already in the sale being rung up. */
export interface CartQuantity {
  sku: string
  quantityOrGrams: number
}

/** refreshStock saves the server's stock levels, and what other tills hold, on the device. Failing quietly is fine: the last levels stay. */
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
    const body = (await res.json()) as { levels: { sku: string; quantity_on_hand: number; held_elsewhere?: number }[] }
    const levels = Object.fromEntries(body.levels.map((l) => [l.sku, l.quantity_on_hand]))
    const heldElsewhere = Object.fromEntries(body.levels.filter((l) => l.held_elsewhere).map((l) => [l.sku, l.held_elsewhere ?? 0]))
    await db.put('stock', { levels, heldElsewhere, at: new Date().toISOString() }, SNAPSHOT_KEY)
  } catch {
    // offline: keep selling from the last levels
  }
}

/**
 * availableStock is what each item has left on this till: the server's last level less this till's sales
 * that haven't synced yet and less what held sales keep back, here or at other tills. It is null when the till
 * has never loaded stock, so nothing is checked.
 */
export async function availableStock(db: TillDatabase): Promise<Record<string, number> | null> {
  const snapshot = await db.get('stock', SNAPSHOT_KEY)
  if (!snapshot) {
    return null
  }
  const left: Record<string, number> = { ...snapshot.levels }
  for (const [sku, q] of Object.entries(await heldStock(db))) {
    if (sku in left) {
      left[sku] -= q
    }
  }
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

/** heldStock is what sales on hold keep back, by SKU: at this till, plus at other tills as last heard. */
export async function heldStock(db: TillDatabase): Promise<Record<string, number>> {
  const held = heldBySku(await listHeld(db))
  const elsewhere = (await db.get('stock', SNAPSHOT_KEY))?.heldElsewhere ?? {}
  for (const [sku, q] of Object.entries(elsewhere)) {
    held[sku] = (held[sku] ?? 0) + q
  }
  return held
}

function amount(product: Product, q: number): string {
  return product.unit_type === 'weight_grams' ? formatGrams(q) : `${q}`
}

/**
 * stockProblem says why the till shows too little of an item, or returns null: out of stock, or only some left
 * once what is already in the sale is counted. held says how much of that is kept back by sales on hold. The cashier
 * can still sell it; the server leaves the owner a note. Items the till has no level for are fine.
 */
export function stockProblem(
  product: Product,
  quantityOrGrams: number,
  available: Record<string, number> | null,
  cart: CartQuantity[],
  held: Record<string, number> = {},
): string | null {
  if (!available || !(product.sku in available)) {
    return null
  }
  const inCart = cart.filter((l) => l.sku === product.sku).reduce((sum, l) => sum + l.quantityOrGrams, 0)
  const left = Math.max(0, available[product.sku] - inCart)
  const onHold = held[product.sku] ?? 0
  const heldNote = onHold > 0 ? ` ${amount(product, onHold)} is held for a sale that isn’t finished.` : ''
  if (left <= 0) {
    if (inCart > 0) {
      return `No more ${product.name} in stock: it is all in this sale.${heldNote}`
    }
    return onHold > 0 ? `${product.name}: the rest is held for a sale that isn’t finished.` : `${product.name} is out of stock.`
  }
  if (quantityOrGrams > left) {
    return `Only ${amount(product, left)} of ${product.name} left.${heldNote}`
  }
  return null
}

