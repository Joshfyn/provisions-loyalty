import { openDB, type DBSchema, type IDBPDatabase } from 'idb'

import type { Promotion, UnitType } from './pricing'
import type { CartLine } from './sales'
import type { ScaleLayout } from './scan'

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
  promotions?: Promotion[]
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
  rejection?: { code: string; message: string; rejected_at: string }
}

/** SyncState is how the last sync went, kept for the header and for backing off. */
export interface SyncState {
  lastSuccessAt?: string
  failures: number
  nextAttemptAt?: number
  clockSkewMs?: number
  lastError?: string
  needsPairing?: boolean
}

export type PaymentMethod = 'cash' | 'pos_card' | 'bank_transfer'

/** Settings is how this till reaches the server, and how its weighing scale prints labels. */
export interface Settings {
  deviceKey: string
  catalogueCursor?: { updated_since: string; after_id: number }
  scaleLayout?: ScaleLayout | null
  paperWidth?: PaperWidth
  storeName?: string
}

/** PaperWidth is the thermal printer roll, in millimetres. */
export type PaperWidth = 58 | 80

/** UnknownBarcode is a code the till didn't know, with the item the cashier picked for it, for the owner to link. */
export interface UnknownBarcode {
  code: string
  first_seen_at: string
  times_scanned: number
  picked_sku?: string
}

/** StockSnapshot is how much of each item the server last said was in stock, and held at other tills, by SKU. */
export interface StockSnapshot {
  levels: Record<string, number>
  heldElsewhere?: Record<string, number>
  at: string
}

/** HeldCustomer is who a held sale is for, as far as the cashier had got. */
export type HeldCustomer = { kind: 'none' } | { kind: 'walk-in' } | { kind: 'phone'; e164: string }

/** HeldSale is a sale put on hold so the cashier can serve someone else. Its items stay taken until it is finished or cancelled. */
export interface HeldSale {
  id: string
  held_at: string
  lines: CartLine[]
  customer: HeldCustomer
  consent: boolean
  payment: PaymentMethod | null
  sell_anyway: string[]
}

/** QueuedConsent is a customer's yes to messages, taken at the till, waiting to reach the server. */
export interface QueuedConsent {
  phone: string
  channel: 'whatsapp' | 'sms'
  at: string
}

interface TillDB extends DBSchema {
  products: { key: string; value: Product }
  outbox: { key: string; value: Sale; indexes: { status: string } }
  settings: { key: string; value: Settings }
  meta: { key: string; value: SyncState }
  unknownBarcodes: { key: string; value: UnknownBarcode }
  stock: { key: string; value: StockSnapshot }
  consents: { key: string; value: QueuedConsent }
  held: { key: string; value: HeldSale }
}

export type TillDatabase = IDBPDatabase<TillDB>

const SETTINGS_KEY = 'till'

/** openTillDB opens the till's on-device database. */
export function openTillDB(name = DB_NAME): Promise<TillDatabase> {
  return openDB<TillDB>(name, 6, {
    upgrade(db, oldVersion) {
      if (oldVersion < 1) {
        db.createObjectStore('products', { keyPath: 'sku' })
        db.createObjectStore('outbox', { keyPath: 'idempotency_key' }).createIndex('status', 'status')
        db.createObjectStore('settings')
      }
      if (oldVersion < 2) {
        db.createObjectStore('meta')
      }
      if (oldVersion < 3) {
        db.createObjectStore('unknownBarcodes', { keyPath: 'code' })
      }
      if (oldVersion < 4) {
        db.createObjectStore('stock')
      }
      if (oldVersion < 5) {
        db.createObjectStore('consents')
      }
      if (oldVersion < 6) {
        db.createObjectStore('held', { keyPath: 'id' })
      }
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

export function listRejected(db: TillDatabase): Promise<Sale[]> {
  return db.getAllFromIndex('outbox', 'status', 'rejected')
}

const SYNC_KEY = 'sync'

export async function getSyncState(db: TillDatabase): Promise<SyncState> {
  return (await db.get('meta', SYNC_KEY)) ?? { failures: 0 }
}

export async function saveSyncState(db: TillDatabase, state: SyncState): Promise<void> {
  await db.put('meta', state, SYNC_KEY)
}

/** listAllProducts includes delisted items, for scanning lookups that must ignore them explicitly. */
export function listAllProducts(db: TillDatabase): Promise<Product[]> {
  return db.getAll('products')
}

/** recordUnknownBarcode keeps an unknown code, counting repeat scans and the item picked for it. */
export async function recordUnknownBarcode(db: TillDatabase, code: string, pickedSku?: string): Promise<void> {
  const tx = db.transaction('unknownBarcodes', 'readwrite')
  const current = await tx.store.get(code)
  await tx.store.put({
    code,
    first_seen_at: current?.first_seen_at ?? new Date().toISOString(),
    times_scanned: (current?.times_scanned ?? 0) + (pickedSku ? 0 : 1),
    picked_sku: pickedSku ?? current?.picked_sku,
  })
  await tx.done
}

export function listUnknownBarcodes(db: TillDatabase): Promise<UnknownBarcode[]> {
  return db.getAll('unknownBarcodes')
}

/** queueConsent keeps a customer's yes to messages on the device until sync sends it. */
export async function queueConsent(db: TillDatabase, phone: string, channel: QueuedConsent['channel']): Promise<void> {
  await db.put('consents', { phone, channel, at: new Date().toISOString() }, `${phone}|${channel}`)
}
