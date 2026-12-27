import { getSettings, type HeldSale, type TillDatabase } from './db'

/** holdSale keeps a sale on the device so the cashier can serve someone else. It survives a restart. */
export async function holdSale(db: TillDatabase, sale: Omit<HeldSale, 'id' | 'held_at'>): Promise<HeldSale> {
  const held: HeldSale = { ...sale, id: crypto.randomUUID(), held_at: new Date().toISOString() }
  await db.put('held', held)
  return held
}

/** listHeld returns held sales, oldest first. */
export async function listHeld(db: TillDatabase): Promise<HeldSale[]> {
  return (await db.getAll('held')).sort((a, b) => a.held_at.localeCompare(b.held_at))
}

/** takeHeld removes a held sale and returns it, to resume or cancel it. */
export async function takeHeld(db: TillDatabase, id: string): Promise<HeldSale | undefined> {
  const tx = db.transaction('held', 'readwrite')
  const sale = await tx.store.get(id)
  await tx.store.delete(id)
  await tx.done
  return sale
}

/** heldBySku adds up what held sales keep back, by SKU. */
export function heldBySku(sales: HeldSale[]): Record<string, number> {
  const held: Record<string, number> = {}
  for (const sale of sales) {
    for (const l of sale.lines) {
      held[l.sku] = (held[l.sku] ?? 0) + l.quantityOrGrams
    }
  }
  return held
}

/**
 * sendHolds tells the server every sale on hold here, so other tills count those items as taken. The full list
 * replaces the last one, so a lost request is fixed by the next. Failing quietly is fine.
 */
export async function sendHolds(db: TillDatabase, fetcher: typeof fetch = fetch): Promise<void> {
  const settings = await getSettings(db)
  if (!settings) {
    return
  }
  const holds = (await listHeld(db))
    .filter((s) => s.lines.length > 0)
    .map((s) => ({ id: s.id, held_at: s.held_at, lines: s.lines.map((l) => ({ sku: l.sku, quantity_or_grams: l.quantityOrGrams })) }))
  try {
    await fetcher('/api/v1/holds', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', 'X-DEVICE-KEY': settings.deviceKey },
      body: JSON.stringify({ holds }),
    })
  } catch {
    // offline: the next round sends them
  }
}
