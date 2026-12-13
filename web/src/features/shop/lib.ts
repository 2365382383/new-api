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
export const shopContactEmail = z.string().trim().pipe(z.email().max(254))
export const shopSessionMaxLength = 100_000

const shopPurchaseNoticeKey = 'new-api:shop:openai-purchase-notice:v1'

export function isShopPurchaseNoticeRemembered(): boolean {
  try {
    return window.localStorage.getItem(shopPurchaseNoticeKey) === 'true'
  } catch {
    return false
  }
}

export function rememberShopPurchaseNotice(): void {
  try {
    window.localStorage.setItem(shopPurchaseNoticeKey, 'true')
  } catch {
    // The confirmation still applies to the current checkout.
  }
}

function shopSessionHasText(value: unknown): boolean {
  return typeof value === 'string' && /[^\p{White_Space}\uFEFF]/u.test(value)
}

export function shopSessionError(session: string): string | undefined {
  if (!session.trim()) return 'Enter the complete ChatGPT Session'
  if (session.length > shopSessionMaxLength) {
    return 'ChatGPT Session is too long'
  }

  let parsed: unknown
  try {
    parsed = JSON.parse(session)
  } catch {
    return 'Paste a valid ChatGPT Session JSON object'
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    return 'Paste a valid ChatGPT Session JSON object'
  }
  const value = parsed as Record<string, unknown>
  const hasToken = [value.accessToken, value.sessionToken].some(
    shopSessionHasText
  )
  if (!hasToken) return 'Session is missing accessToken or sessionToken'

  const user = value.user
  if (!user || typeof user !== 'object' || Array.isArray(user)) {
    return 'Session is missing the account email'
  }
  const email = (user as Record<string, unknown>).email
  if (!shopSessionHasText(email)) {
    return 'Session is missing the account email'
  }
  return undefined
}

export const shopSearchSchema = z.object({
  p: z.number().int().positive().max(1_000_000).optional().catch(undefined),
  product: z.number().int().positive().optional().catch(undefined),
  region: z.number().int().positive().optional().catch(undefined),
  order: z.string().regex(shopOrderNumber).optional().catch(undefined),
  guest_order: z.string().regex(shopOrderNumber).optional().catch(undefined),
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
