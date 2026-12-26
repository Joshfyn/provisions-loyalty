import { ownerFetch } from '../owner/api'
import type { FoundProduct } from './types'

/** searchProducts finds products by a barcode, or by words in the name or SKU. */
export async function searchProducts(query: string): Promise<FoundProduct[]> {
  const body = await ownerFetch<{ products: FoundProduct[] }>(`/api/v1/receiving/products?q=${encodeURIComponent(query)}`)
  return body.products
}
