import type { OrderLine, UnitType } from '../lib/receiving'

export interface Me {
  name: string
  role: string
  is_owner: boolean
}

export interface OpenOrder {
  id: string
  supplier: string
  reference: string | null
  status: string
  ordered_at: string | null
  // is_trip is a shopping trip: counted once, and the count closes it
  is_trip: boolean
  lines: OrderLine[]
}

export interface PackSize {
  id: number
  name: string
  quantity_or_grams: number
}

export interface FoundProduct {
  sku: string
  name: string
  unit_type: UnitType
  pack_sizes: PackSize[]
  matched_pack: string | null
  quantity_on_hand?: number
}

/** UnknownItem is something delivered that is not in the system yet. Quantity is items, or grams when weighed. */
export interface UnknownItem {
  name: string
  barcode?: string
  unit_type: UnitType
  quantity: number
  expiry_date?: string
  note?: string
}

/** Receipt is what the server says a delivery now holds, without costs. */
export interface Receipt {
  id: string
  supplier: string
  status: string
  needs_review: boolean
  lines: OrderLine[]
}
