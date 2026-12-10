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

import { Plus } from 'lucide-react'
import {
  Controller,
  type UseFieldArrayReturn,
  type UseFormReturn,
} from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { SideDrawerSection } from '@/components/drawer-layout'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldSet,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'

import { shopProductTypes } from '../constants'
import { newShopVariant, type ShopProductFields } from '../lib/product-form'
import type { ShopProductType } from '../types'

export function ShopProductVariants(props: {
  form: UseFormReturn<ShopProductFields>
  variants: UseFieldArrayReturn<ShopProductFields, 'variants'>
  type: ShopProductType
  disabled: boolean
}) {
  const { t } = useTranslation()
  const { requiresRegion, maxVariants } = shopProductTypes[props.type]
  const { fields, append, remove } = props.variants

  return (
    <SideDrawerSection>
      {fields.map((variant, index) => {
        const errors = props.form.formState.errors.variants?.[index]
        const titleId = `shop-variant-title-${index}`
        return (
          <FieldSet
            key={variant.id}
            aria-labelledby={titleId}
            className='min-w-0 gap-3 rounded-lg border p-3'
          >
            <div className='flex min-h-7 items-center justify-between gap-2'>
              <h3 id={titleId} className='font-medium'>
                {requiresRegion
                  ? t('Region {{number}}', { number: index + 1 })
                  : t('Price and stock')}
              </h3>
              {requiresRegion && variant.savedId === 0 && fields.length > 1 && (
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  disabled={props.disabled}
                  onClick={() => remove(index)}
                >
                  {t('Remove')}
                </Button>
              )}
            </div>
            <FieldGroup className='gap-3'>
              {requiresRegion && (
                <Field data-invalid={!!errors?.label}>
                  <FieldLabel htmlFor={`shop-label-${index}`}>
                    {t('Region')}
                  </FieldLabel>
                  <Input
                    id={`shop-label-${index}`}
                    placeholder={t('Example: Japan')}
                    maxLength={80}
                    disabled={props.disabled}
                    aria-invalid={!!errors?.label}
                    {...props.form.register(`variants.${index}.label`)}
                  />
                  {errors?.label && (
                    <FieldError>{t('Enter a region')}</FieldError>
                  )}
                </Field>
              )}
              <div className='grid gap-3 sm:grid-cols-2'>
                <Field data-invalid={!!errors?.price}>
                  <FieldLabel htmlFor={`shop-price-${index}`}>
                    {t('Price (CNY)')}
                  </FieldLabel>
                  <Input
                    id={`shop-price-${index}`}
                    inputMode='decimal'
                    maxLength={10}
                    placeholder='19.90'
                    disabled={props.disabled}
                    aria-invalid={!!errors?.price}
                    {...props.form.register(`variants.${index}.price`)}
                  />
                  {errors?.price && (
                    <FieldError>{t('Enter a valid price')}</FieldError>
                  )}
                </Field>
                <Field data-invalid={!!errors?.stock}>
                  <FieldLabel htmlFor={`shop-stock-${index}`}>
                    {t('Stock (optional)')}
                  </FieldLabel>
                  <Input
                    id={`shop-stock-${index}`}
                    inputMode='numeric'
                    maxLength={6}
                    disabled={props.disabled}
                    aria-invalid={!!errors?.stock}
                    {...props.form.register(`variants.${index}.stock`)}
                  />
                  {errors?.stock && (
                    <FieldError>{t('Enter a valid stock quantity')}</FieldError>
                  )}
                </Field>
              </div>
              {requiresRegion && (
                <Field orientation='horizontal' className='justify-between'>
                  <FieldLabel htmlFor={`shop-enabled-${index}`}>
                    {t('Show region')}
                  </FieldLabel>
                  <Controller
                    control={props.form.control}
                    name={`variants.${index}.enabled`}
                    render={({ field }) => (
                      <Switch
                        id={`shop-enabled-${index}`}
                        checked={field.value}
                        disabled={props.disabled}
                        onCheckedChange={field.onChange}
                      />
                    )}
                  />
                </Field>
              )}
            </FieldGroup>
          </FieldSet>
        )
      })}
      {requiresRegion && fields.length < maxVariants && (
        <Button
          type='button'
          variant='outline'
          className='self-start'
          disabled={props.disabled}
          onClick={() => append(newShopVariant)}
        >
          <Plus data-icon='inline-start' aria-hidden /> {t('Add region')}
        </Button>
      )}
    </SideDrawerSection>
  )
}
