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

import { useCallback, useSyncExternalStore } from 'react'

import type { ShopOrder } from '../types'

export function useShopPaymentStatus(
  order: ShopOrder
): ShopOrder['payment_status'] {
  const { payment_status: status, expires_at: expiresAt } = order
  const deadline = expiresAt * 1000
  const subscribe = useCallback(
    (onExpire: () => void) => {
      const delay = deadline - Date.now()
      if (status !== 'awaiting_payment' || delay <= 0) return () => {}
      const timeout = window.setTimeout(onExpire, delay)
      return () => window.clearTimeout(timeout)
    },
    [status, deadline]
  )
  return useSyncExternalStore(
    subscribe,
    () =>
      status === 'awaiting_payment' && deadline <= Date.now()
        ? 'expired'
        : status,
    () => status
  )
}
