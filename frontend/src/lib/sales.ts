import { addSale, type PaymentMethod, type Sale, type TillDatabase } from './db'
import { lineTotalKobo, type UnitType } from './pricing'

/** CartLine is one item in the sale being rung up. Weighed items are whole grams. */
export interface CartLine {
  sku: string
  name: string
  unitType: UnitType
  unitPriceKobo: number
  quantityOrGrams: number
}

/** SaleError explains why a sale can't be finished yet. */
export class SaleError extends Error {}

export function lineTotal(line: CartLine): number {
  return lineTotalKobo(line.unitType, line.quantityOrGrams, line.unitPriceKobo)
}

export function cartTotal(lines: CartLine[]): number {
  return lines.reduce((sum, line) => sum + lineTotal(line), 0)
}

/** buildSale fixes the sale's ID and time now, on the till, so a resend is the same sale. */
export function buildSale(lines: CartLine[], customerPhone: string | null, paymentMethod: PaymentMethod | null, now = new Date()): Sale {
  if (lines.length === 0) {
    throw new SaleError('Add at least one item.')
  }
  if (!paymentMethod) {
    throw new SaleError('Pick how the customer paid.')
  }
  return {
    idempotency_key: crypto.randomUUID(),
    occurred_at: now.toISOString(),
    customer_phone: customerPhone,
    payment_method: paymentMethod,
    total_amount_kobo: cartTotal(lines),
    items: lines.map((l) => ({ sku: l.sku, quantity_or_grams: l.quantityOrGrams, unit_price_kobo: l.unitPriceKobo })),
    status: 'pending',
  }
}

/** finishSale saves the sale to the outbox and returns it. Checkout never waits for the server. */
export async function finishSale(db: TillDatabase, lines: CartLine[], customerPhone: string | null, paymentMethod: PaymentMethod | null): Promise<Sale> {
  const sale = buildSale(lines, customerPhone, paymentMethod)
  await addSale(db, sale)
  return sale
}
