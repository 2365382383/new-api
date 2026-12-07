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
}) {
  const { t } = useTranslation()
  const payment = useMutation({
    mutationFn: getShopPayment,
    onSuccess: (checkout) =>
      submitPaymentForm(checkout.url, checkout.form, 'same_tab'),
  })

  return (
    <Button
      className={cn('min-h-10', props.className)}
      disabled={payment.isPending}
      onClick={() => payment.mutate(props.access)}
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
