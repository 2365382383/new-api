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

import { useQuery } from '@tanstack/react-query'
import { RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'

import { getShopAccountOrder, lookupShopGuestOrder } from '../api'
import { useShopPaymentStatus } from '../hooks/use-shop-payment-status'
import type { ShopOrder } from '../types'
import { ShopPayButton } from './pay-button'
import { ShopOrderStatus } from './shop-state'

export function ShopCheckoutOrderCreated(props: {
  order: ShopOrder
  email: string
  guest: boolean
}) {
  const { t } = useTranslation()
  const [paymentOpened, setPaymentOpened] = useState(false)
  const number = props.order.order_no
  const access = {
    order_no: number,
    contact_email: props.guest ? props.email : undefined,
  }
  const latest = useQuery({
    queryKey: ['shop', 'checkout-order', number],
    queryFn: () =>
      props.guest ? lookupShopGuestOrder(access) : getShopAccountOrder(number),
    enabled: paymentOpened,
    refetchOnWindowFocus: true,
    staleTime: 0,
    retry: false,
    gcTime: 0,
    meta: { errorToast: false },
  })
  const order = latest.data ?? props.order
  const paymentStatus = useShopPaymentStatus(order)

  return (
    <>
      <ShopOrderStatus order={order} />
      <dl className='grid gap-3 text-sm'>
        <div className='min-w-0'>
          <dt className='text-muted-foreground'>{t('Order number')}</dt>
          <dd className='flex items-center justify-between gap-2'>
            <code className='min-w-0 wrap-anywhere'>{number}</code>
            <CopyButton value={number} aria-label={t('Copy order number')} />
          </dd>
        </div>
        <div className='min-w-0'>
          <dt className='text-muted-foreground'>{t('Notification email')}</dt>
          <dd className='wrap-anywhere'>{props.email}</dd>
        </div>
      </dl>
      {props.guest && (
        <Alert>
          <AlertDescription>
            {t(
              'Use the order number and your checkout email to find this guest order.'
            )}
          </AlertDescription>
        </Alert>
      )}
      <div className='flex flex-wrap justify-end gap-2'>
        {props.guest && (
          <CopyButton
            value={`${t('Order number')}: ${number}\n${t('Notification email')}: ${props.email}`}
            aria-label={t('Copy order lookup details')}
            className='min-h-10 w-full sm:w-auto'
            variant='outline'
            size='default'
          >
            {t('Copy order lookup details')}
          </CopyButton>
        )}
        {paymentOpened && (
          <Button
            variant='outline'
            className='min-h-10 w-full sm:w-auto'
            disabled={latest.isFetching}
            onClick={() => void latest.refetch()}
          >
            <RefreshCw aria-hidden /> {t('Refresh')}
          </Button>
        )}
        {paymentStatus === 'awaiting_payment' && (
          <ShopPayButton
            className='w-full sm:w-auto'
            access={access}
            onPaymentOpened={() => setPaymentOpened(true)}
          />
        )}
      </div>
    </>
  )
}
