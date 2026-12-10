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

import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'

import { formatShopPrice } from '../lib'

export function ShopOrderSummary(props: {
  label: string
  priceMinor?: number
  children?: ReactNode
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <div
      role='group'
      aria-label={t('Order summary')}
      className='bg-muted/45 space-y-3 rounded-lg p-3'
    >
      <div className='flex items-center justify-between gap-3'>
        <span className='min-w-0 text-sm font-medium wrap-break-word'>
          {props.label}
        </span>
        <strong className='shrink-0 text-lg tabular-nums'>
          {props.priceMinor === undefined
            ? '—'
            : formatShopPrice(props.priceMinor, locale)}
        </strong>
      </div>
      {props.children}
    </div>
  )
}
