import type { PaperWidth, PaymentMethod } from './db'
import { formatNaira } from './money'
import { lineTotal, cartTotal, type CartLine } from './sales'
import { formatGrams } from './weight'

/** COLUMNS is how many monospace characters fit on each roll at the usual 12 cpi font. */
export const COLUMNS: Record<PaperWidth, number> = { 58: 32, 80: 48 }

const PAYMENT_LABEL: Record<PaymentMethod, string> = { cash: 'Cash', pos_card: 'POS card', bank_transfer: 'Bank transfer' }

/** ReceiptInput is everything printed on a customer's receipt. */
export interface ReceiptInput {
  storeName: string
  saleID: string
  when: Date
  lines: CartLine[]
  paymentMethod: PaymentMethod
  customerPhone: string | null
}

/** row puts text on the left and an amount on the right, wrapping long names onto their own lines. */
function row(left: string, right: string, width: number): string[] {
  const room = width - right.length - 1
  if (left.length <= room) {
    return [left + ' '.repeat(width - left.length - right.length) + right]
  }
  const words = left.split(' ')
  const out: string[] = []
  let current = ''
  for (const word of words) {
    const next = current ? `${current} ${word}` : word
    if (next.length > width) {
      out.push(current)
      current = word.slice(0, width)
    } else {
      current = next
    }
  }
  out.push(current)
  const last = out.pop()!
  return [...out, ...row(last, right, width)]
}

function centre(text: string, width: number): string {
  const t = text.slice(0, width)
  return ' '.repeat(Math.floor((width - t.length) / 2)) + t
}

/**
 * receiptLines lays the receipt out for the roll width. Each amount comes from the same line-total rule as the
 * server, so the printed total matches the server to the kobo.
 */
export function receiptLines(input: ReceiptInput, paper: PaperWidth): string[] {
  const width = COLUMNS[paper]
  const rule = '-'.repeat(width)
  const out = [centre(input.storeName, width), centre(input.when.toLocaleString('en-NG'), width), centre(`Sale ${input.saleID.slice(0, 8)}`, width), rule]
  for (const l of input.lines) {
    const qty = l.unitType === 'weight_grams' ? `${formatGrams(l.quantityOrGrams)} @ ${formatNaira(l.unitPriceKobo)}/kg` : `${l.quantityOrGrams} x ${formatNaira(l.unitPriceKobo)}`
    out.push(...row(l.name, '', width).map((s) => s.trimEnd()), ...row(`  ${qty}`, formatNaira(lineTotal(l)), width))
  }
  out.push(rule, ...row('TOTAL', formatNaira(cartTotal(input.lines)), width), ...row('Paid by', PAYMENT_LABEL[input.paymentMethod], width))
  if (input.customerPhone) {
    out.push(...row('Points to', `+234 *** *** ${input.customerPhone.slice(-4)}`, width))
  }
  out.push(rule, centre('Thank you for shopping with us', width))
  return out
}
