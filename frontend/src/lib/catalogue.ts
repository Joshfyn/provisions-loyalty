import { fromOurServer, UNREACHABLE } from './server'
import { getSettings, saveProducts, saveSettings, type Product, type TillDatabase } from './db'

interface FeedResponse {
  products: Product[]
  next: { updated_since: string; after_id: number } | null
}

/** CatalogueError means the server refused the till key or could not be reached. */
export class CatalogueError extends Error {
  constructor(message: string, readonly status?: number) {
    super(message)
  }
}

/**
 * refreshCatalogue pulls product changes since the last pull and saves them on the device,
 * so the till can sell from them offline. It returns how many products changed.
 */
export async function refreshCatalogue(db: TillDatabase, fetcher: typeof fetch = fetch): Promise<number> {
  const settings = await getSettings(db)
  if (!settings) {
    throw new CatalogueError('This till has no key yet.')
  }
  let cursor = settings.catalogueCursor
  let changed = 0
  for (;;) {
    const params = new URLSearchParams({ limit: '200' })
    if (cursor) {
      params.set('updated_since', cursor.updated_since)
      params.set('after_id', String(cursor.after_id))
    }
    const res = await fetcher(`/api/v1/products?${params}`, { headers: { 'X-DEVICE-KEY': settings.deviceKey } })
    if (!fromOurServer(res)) {
      throw new CatalogueError(UNREACHABLE, res.status)
    }
    if (!res.ok) {
      throw new CatalogueError(res.status === 401 ? 'The till key was not accepted.' : 'Could not load products.', res.status)
    }
    const page = (await res.json()) as FeedResponse
    await saveProducts(db, page.products)
    changed += page.products.length
    const last = page.products.at(-1)
    if (last) {
      cursor = { updated_since: last.updated_at, after_id: last.id }
    }
    if (!page.next) {
      break
    }
    cursor = page.next
  }
  await saveSettings(db, { ...settings, catalogueCursor: cursor })
  return changed
}
