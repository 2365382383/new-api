/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

export type ShopKind = 'manual_digital' | 'subscription_preview'

export type ShopVariant = {
  id: number
  label: string
  price_minor: number
  stock: number | null
  enabled: boolean
  sold_out: boolean
}

export type ShopProduct = {
  id: number
  kind: ShopKind
  category: string
  name: string
  description: string
  listed: boolean
  orderable: boolean
  variants: ShopVariant[]
}

export type ShopProductInput = Pick<
  ShopProduct,
  'kind' | 'category' | 'name' | 'description' | 'listed'
> & {
  variants: (Omit<ShopVariant, 'sold_out'> & {
    change_stock: boolean
    expected_stock: number | null
  })[]
}

export type ShopPaymentMethod = { type: string; name: string }
export type ShopPage<T> = {
  page: number
  page_size: number
  total: number
  items: T[]
}

export type ShopCatalog = {
  products: ShopPage<ShopProduct>
  payment_methods: ShopPaymentMethod[]
}

export type ShopFulfillment =
  | 'awaiting_payment'
  | 'awaiting_work'
  | 'processing'
  | 'delivered'
  | 'review'

export type ShopOrder = {
  order_no: string
  product_name: string
  variant_label: string
  category: string
  price_minor: number
  payment_method: string
  payment_status: 'awaiting_payment' | 'paid'
  fulfillment_status: ShopFulfillment
  created_at: number
  expires_at: number
  paid_at: number
  delivered_at: number
  delivery_note?: string
}

export type ShopAdminOrder = ShopOrder & {
  user_id: number
  contact_email: string
  provider_trade_no?: string
  review_reason?: 'late_payment' | 'stock'
  handled_by?: number
}

export type ShopCheckout = {
  product_id: number
  variant_id: number
  expected_minor: number
  checkout_key: string
  guest_code: string
  payment_method: string
  contact_email: string
}
export type ShopOrderAccess = { order_no: string; guest_code: string }
export type ShopAdminAction = 'review' | 'start' | 'deliver'
