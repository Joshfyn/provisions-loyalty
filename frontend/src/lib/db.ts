import { openDB, type DBSchema, type IDBPDatabase } from 'idb'

import type { UnitType } from './pricing'

export const DB_NAME = 'provisions-till'

/** Product is the till's copy of one catalogue item. */
export interface Product {
  id: number
  sku: string
  name: string
  category: string
  unit_type: UnitType
  unit_price_kobo: number
  is_active: boolean
  updated_at: string
}

/** SaleItem is one line as the server's sync API takes it. */
export interface SaleItem {
  sku: string
  quantity_or_grams: number
  unit_price_kobo: number
}

/** Sale is a finished sale waiting in the outbox. Its ID and time are fixed on the till when it is finished. */
export interface Sale {
  idempotency_key: string
  occurred_at: string
  customer_phone: string | null
  payment_method: PaymentMethod
  total_amount_kobo: number
  items: SaleItem[]
  status: 'pending' | 'rejected'
}

export type PaymentMethod = 'cash' | 'pos_card' | 'bank_transfer'

/** Settings is how this till reaches the server. */
export interface Settings {
  deviceKey: string
  catalogueCursor?: { updated_since: string; after_id: number }
}

interface TillDB extends DBSchema {
  products: { key: string; value: Product }
  outbox: { key: string; value: Sale; indexes: { status: string } }
  settings: { key: string; value: Settings }
}

export type TillDatabase = IDBPDatabase<TillDB>

const SETTINGS_KEY = 'till'

/** openTillDB opens the till's on-device database. */
export function openTillDB(name = DB_NAME): Promise<TillDatabase> {
  return openDB<TillDB>(name, 1, {
    upgrade(db) {
      db.createObjectStore('products', { keyPath: 'sku' })
      db.createObjectStore('outbox', { keyPath: 'idempotency_key' }).createIndex('status', 'status')
      db.createObjectStore('settings')
    },
  })
}

export function getSettings(db: TillDatabase): Promise<Settings | undefined> {
  return db.get('settings', SETTINGS_KEY)
}

export async function saveSettings(db: TillDatabase, settings: Settings): Promise<void> {
  await db.put('settings', settings, SETTINGS_KEY)
}

/** saveProducts stores catalogue changes; delisted items are kept so old sales still show names. */
export async function saveProducts(db: TillDatabase, products: Product[]): Promise<void> {
  const tx = db.transaction('products', 'readwrite')
  await Promise.all([...products.map((p) => tx.store.put(p)), tx.done])
}

export async function listProducts(db: TillDatabase): Promise<Product[]> {
  return (await db.getAll('products')).filter((p) => p.is_active).sort((a, b) => a.name.localeCompare(b.name))
}

/** addSale writes a finished sale to the outbox in one IndexedDB transaction, which survives a power cut once done. */
export async function addSale(db: TillDatabase, sale: Sale): Promise<void> {
  await db.add('outbox', sale)
}

export function countPending(db: TillDatabase): Promise<number> {
  return db.countFromIndex('outbox', 'status', 'pending')
}

export function listPending(db: TillDatabase): Promise<Sale[]> {
  return db.getAllFromIndex('outbox', 'status', 'pending')
}
