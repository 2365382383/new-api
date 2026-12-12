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

import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { useShopPaymentStatus } from '../hooks/use-shop-payment-status'
import type { ShopOrder, ShopPage } from '../types'

export function ShopOrderStatus(props: { order: ShopOrder }) {
  const { t } = useTranslation()
  const paymentStatus = useShopPaymentStatus(props.order)
  if (paymentStatus === 'expired') {
    return <Badge variant='outline'>{t('Payment window expired')}</Badge>
  }
  if (paymentStatus === 'awaiting_payment') {
    return <Badge variant='secondary'>{t('Awaiting payment')}</Badge>
  }
  switch (props.order.fulfillment_status) {
    case 'awaiting_work':
      return (
        <Badge variant='secondary'>{t('Paid · Awaiting fulfillment')}</Badge>
      )
    case 'processing':
      return <Badge variant='secondary'>{t('Preparing delivery')}</Badge>
    case 'delivered':
      return <Badge>{t('Delivered')}</Badge>
    default:
      return <Badge variant='warning'>{t('Payment needs review')}</Badge>
  }
}

export function ShopPagination(props: {
  data: Pick<ShopPage<unknown>, 'page' | 'page_size' | 'total'>
  onPageChange: (page: number) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const last = Math.max(1, Math.ceil(props.data.total / props.data.page_size))
  if (last === 1 && props.data.page === 1) return null
  return (
    <nav
      aria-label={t('Pagination')}
      className='flex items-center justify-end gap-2'
    >
      <Button
        variant='outline'
        size='icon'
        aria-label={t('Previous page')}
        disabled={props.data.page <= 1}
        onClick={() => props.onPageChange(props.data.page - 1)}
      >
        <ChevronLeft aria-hidden />
      </Button>
      <span className='text-muted-foreground px-2 text-sm tabular-nums'>
        {formatNumber(props.data.page, locale)} / {formatNumber(last, locale)}
      </span>
      <Button
        variant='outline'
        size='icon'
        aria-label={t('Next page')}
        disabled={props.data.page >= last}
        onClick={() => props.onPageChange(props.data.page + 1)}
      >
        <ChevronRight aria-hidden />
      </Button>
    </nav>
  )
}
