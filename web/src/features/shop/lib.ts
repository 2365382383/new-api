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

import { z } from 'zod'

export const shopOrderNumber = /^SHOP[A-Z2-7]{26}$/
export const shopLookupCode = /^[0-9a-f]{48}$/

export const shopSearchSchema = z.object({
  p: z.number().int().positive().max(1_000_000).optional().catch(undefined),
  product: z.number().int().positive().optional().catch(undefined),
  order: z.string().regex(shopOrderNumber).optional().catch(undefined),
  orders: z.boolean().optional().catch(undefined),
})
export type ShopSearch = z.infer<typeof shopSearchSchema>

export function formatShopPrice(priceMinor: number, locale?: string): string {
  // Store prices are actual CNY, independent of the wallet's quota display.
  return new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: 'CNY',
  }).format(priceMinor / 100)
}

export function shopRandomCode(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(24)), (byte) =>
    byte.toString(16).padStart(2, '0')
  ).join('')
}
