import { normalizeGTIN } from './barcode'
import type { Product } from './db'

/**
 * ScaleLayout is how the store's weighing scale prints in-store EAN-13 labels: "2" and one more digit,
 * then the PLU, then the weight in grams or the price in naira, then the check digit.
 */
export interface ScaleLayout {
  pluLength: 4 | 5
  value: 'grams' | 'naira'
}

export const SCALE_LAYOUTS: { label: string; layout: ScaleLayout }[] = [
  { label: '2X + PLU (5) + weight in grams (5)', layout: { pluLength: 5, value: 'grams' } },
  { label: '2X + PLU (4) + weight in grams (6)', layout: { pluLength: 4, value: 'grams' } },
  { label: '2X + PLU (5) + price in naira (5)', layout: { pluLength: 5, value: 'naira' } },
  { label: '2X + PLU (4) + price in naira (6)', layout: { pluLength: 4, value: 'naira' } },
]

/** ScanResult is what a scanned code turned out to be. */
export type ScanResult =
  | { kind: 'item'; product: Product; quantityOrGrams: number }
  | { kind: 'scan_again' }
  | { kind: 'unknown'; code: string }

/** CatalogueIndex finds products by barcode (with the pack each one stands for) and by PLU. */
export interface CatalogueIndex {
  byGTIN: Map<string, { product: Product; quantity: number }>
  byPLU: Map<string, Product>
}

type FeedProduct = Product & {
  plu?: string | null
  barcodes?: { gtin: string; pack_name: string | null }[] | null
  pack_sizes?: { name: string; quantity_or_grams: number }[] | null
}

/** indexCatalogue builds the lookups from the products cached on the till, so scanning works offline. */
export function indexCatalogue(products: Product[]): CatalogueIndex {
  const index: CatalogueIndex = { byGTIN: new Map(), byPLU: new Map() }
  for (const p of products as FeedProduct[]) {
    if (!p.is_active) {
      continue
    }
    if (p.plu) {
      index.byPLU.set(p.plu.replace(/^0+(?=\d{4})/, ''), p)
    }
    for (const b of p.barcodes ?? []) {
      const pack = b.pack_name ? p.pack_sizes?.find((s) => s.name === b.pack_name) : undefined
      index.byGTIN.set(b.gtin, { product: p, quantity: pack?.quantity_or_grams ?? 1 })
    }
  }
  return index
}

/** gramsForPrice turns a label price into whole grams at the item's price per kg. */
function gramsForPrice(priceKobo: number, unitPriceKobo: number): number {
  return unitPriceKobo > 0 ? Math.round((priceKobo * 1000) / unitPriceKobo) : 0
}

/** readScaleLabel reads a "2…" label with the layout, or returns null when it isn't one for a known PLU. */
function readScaleLabel(code: string, layout: ScaleLayout, index: CatalogueIndex): ScanResult | null {
  if (code.length !== 13 || code[0] !== '2') {
    return null
  }
  const plu = code.slice(2, 2 + layout.pluLength).replace(/^0+(?=\d{4})/, '')
  const value = Number(code.slice(2 + layout.pluLength, 12))
  const product = index.byPLU.get(plu)
  if (!product || product.unit_type !== 'weight_grams' || value <= 0) {
    return null
  }
  const grams = layout.value === 'grams' ? value : gramsForPrice(value * 100, product.unit_price_kobo)
  return grams > 0 ? { kind: 'item', product, quantityOrGrams: grams } : null
}

/**
 * resolveScan matches a scanned code against the cached catalogue: a known barcode first (a pack barcode adds
 * the whole pack), then a scale label. A misread (bad check digit) asks for a rescan and adds nothing.
 */
export function resolveScan(raw: string, index: CatalogueIndex, layout: ScaleLayout | null): ScanResult {
  const code = raw.trim()
  const read = normalizeGTIN(code)
  if ('problem' in read) {
    return read.problem === 'bad_check_digit' ? { kind: 'scan_again' } : { kind: 'unknown', code }
  }
  const known = index.byGTIN.get(read.gtin)
  if (known) {
    return { kind: 'item', product: known.product, quantityOrGrams: known.quantity }
  }
  const label = layout ? readScaleLabel(code, layout, index) : null
  return label ?? { kind: 'unknown', code }
}

/** SCANNER_GAP_MS is the longest pause between keys from a scanner; people type much slower. */
const SCANNER_GAP_MS = 50

/**
 * ScanBuffer collects keys from a scanner that types like a keyboard and ends with Enter.
 * It returns the code on Enter only when the keys came in fast enough to be a scanner.
 */
export class ScanBuffer {
  private chars = ''
  private last = 0

  push(key: string, at: number): string | null {
    if (at - this.last > SCANNER_GAP_MS) {
      this.chars = ''
    }
    this.last = at
    if (key === 'Enter') {
      const code = this.chars
      this.chars = ''
      return code.length >= 8 ? code : null
    }
    if (/^\d$/.test(key)) {
      this.chars += key
    }
    return null
  }
}
