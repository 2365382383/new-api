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

import { useTranslation } from 'react-i18next'

import { FieldLabel } from '@/components/ui/field'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { toIntlLocale } from '@/i18n/languages'

import { formatShopPrice } from '../lib'
import type { ShopVariant } from '../types'

export function ShopSubscriptionRegions(props: {
  items: ShopVariant[]
  value?: number
  onChange: (value: number) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  return (
    <RadioGroup
      aria-label={t('Region')}
      className='sm:grid-cols-2'
      value={props.value?.toString() ?? ''}
      onValueChange={(value) => props.onChange(Number(value))}
    >
      {props.items.map((item) => {
        const id = `shop-region-${item.id}`
        return (
          <FieldLabel
            key={item.id}
            htmlFor={id}
            className='hover:bg-muted/40 min-h-11 w-full cursor-pointer items-center gap-3 rounded-lg border px-3 py-2.5 has-[:disabled]:cursor-not-allowed has-[:disabled]:opacity-60'
          >
            <RadioGroupItem
              id={id}
              value={String(item.id)}
              disabled={item.sold_out}
              aria-labelledby={`${id}-name`}
              aria-describedby={`${id}-price`}
            />
            <span
              id={`${id}-name`}
              className='min-w-0 flex-1 text-sm wrap-anywhere'
            >
              {item.label}
            </span>
            <span
              id={`${id}-price`}
              className='shrink-0 text-sm font-medium tabular-nums'
            >
              {item.sold_out
                ? t('Sold out')
                : formatShopPrice(item.price_minor, locale)}
            </span>
          </FieldLabel>
        )
      })}
    </RadioGroup>
  )
}
