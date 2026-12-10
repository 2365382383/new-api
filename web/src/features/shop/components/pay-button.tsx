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

import { useMutation } from '@tanstack/react-query'
import { ArrowUpRight, Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { submitPaymentForm } from '@/features/wallet/lib/payment'
import { cn } from '@/lib/utils'

import { getShopPayment } from '../api'
import type { ShopOrderAccess } from '../types'

export function ShopPayButton(props: {
  access: ShopOrderAccess
  className?: string
  onPaymentOpened?: () => void
}) {
  const { t } = useTranslation()
  const payment = useMutation({
    mutationFn: async (tab: Window | null) => {
      try {
        const checkout = await getShopPayment(props.access)
        if (tab?.closed) return false
        submitPaymentForm(
          checkout.url,
          checkout.form,
          'same_tab',
          tab?.document
        )
        return true
      } catch (error) {
        if (tab && !tab.closed) tab.close()
        throw error
      }
    },
    onSuccess: (opened) => {
      if (opened) props.onPaymentOpened?.()
    },
  })

  return (
    <Button
      className={cn('min-h-10', props.className)}
      disabled={payment.isPending}
      onClick={() => {
        // Open during the click so browsers can keep the tab while we fetch the form.
        const tab = window.open('about:blank', '_blank')
        if (tab) {
          tab.opener = null
          tab.document.title = t('Go to payment')
        }
        payment.mutate(tab)
      }}
    >
      {payment.isPending ? (
        <Loader2 className='animate-spin' aria-hidden />
      ) : (
        <ArrowUpRight aria-hidden />
      )}
      {t('Go to payment')}
    </Button>
  )
}
