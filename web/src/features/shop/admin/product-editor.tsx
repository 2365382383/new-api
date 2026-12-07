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

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { Controller, useFieldArray, useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { useAuthStore } from '@/stores/auth-store'

import { saveShopAdminProduct } from '../api'
import type { ShopProduct } from '../types'

const shopProductEditorSchema = z.object({
  kind: z.enum(['manual_digital', 'subscription_preview']),
  category: z.string().trim().min(1).max(40),
  name: z.string().trim().min(1).max(100),
  description: z.string().trim().max(2_000),
  listed: z.boolean(),
  variants: z
    .array(
      z.object({
        savedId: z.number().int().nonnegative(),
        label: z.string().trim().max(80),
        price: z
          .string()
          .trim()
          .regex(/^\d{1,7}(\.\d{1,2})?$/)
          .refine((price) => Number(price) > 0 && Number(price) <= 1_000_000),
        stock: z
          .string()
          .trim()
          .regex(/^\d{0,6}$/)
          .refine((stock) => Number(stock) <= 100_000),
        enabled: z.boolean(),
      })
    )
    .min(1)
    .max(16),
})
type ProductFields = z.infer<typeof shopProductEditorSchema>

const newVariant = {
  savedId: 0,
  label: '',
  price: '',
  stock: '',
  enabled: true,
}

export function ShopProductEditor(props: {
  product?: ShopProduct
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const session = useAuthStore((state) => state.auth.session?.sid)
  const form = useForm<ProductFields>({
    resolver: zodResolver(shopProductEditorSchema),
    defaultValues: props.product
      ? {
          kind: props.product.kind,
          category: props.product.category,
          name: props.product.name,
          description: props.product.description,
          listed: props.product.listed,
          variants: props.product.variants.map((variant) => ({
            savedId: variant.id,
            label: variant.label,
            price: (variant.price_minor / 100).toFixed(2),
            stock: variant.stock?.toString() ?? '',
            enabled: variant.enabled,
          })),
        }
      : {
          kind: 'manual_digital',
          category: '',
          name: '',
          description: '',
          listed: false,
          variants: [newVariant],
        },
  })
  const kind = useWatch({ control: form.control, name: 'kind' })
  const variants = useFieldArray({ control: form.control, name: 'variants' })
  const mutation = useMutation({
    mutationFn: (value: ProductFields) =>
      saveShopAdminProduct(props.product?.id, {
        ...value,
        variants: value.variants.map((variant) => {
          const prior = props.product?.variants.find(
            (item) => item.id === variant.savedId
          )
          const stock = variant.stock === '' ? null : Number(variant.stock)
          const [whole, fraction = ''] = variant.price.split('.')
          return {
            id: variant.savedId,
            label: variant.label,
            enabled: variant.enabled,
            price_minor: Number(whole) * 100 + Number(fraction.padEnd(2, '0')),
            stock,
            expected_stock: prior?.stock ?? null,
            change_stock: (prior?.stock ?? null) !== stock,
          }
        }),
      }),
    onSuccess: () => {
      if (session !== useAuthStore.getState().auth.session?.sid) return
      toast.success(t('Product saved'))
      props.onSaved()
    },
  })

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !mutation.isPending) props.onClose()
      }}
      title={props.product ? t('Edit product') : t('Add product')}
      contentClassName='sm:max-w-2xl'
    >
      <form
        className='space-y-5'
        onSubmit={form.handleSubmit((value) => mutation.mutate(value))}
      >
        <FieldGroup className='gap-3'>
          <div className='grid gap-3 sm:grid-cols-2'>
            <Field>
              <FieldLabel htmlFor='shop-product-kind'>
                {t('Purchase type')}
              </FieldLabel>
              <Controller
                control={form.control}
                name='kind'
                render={({ field }) => (
                  <NativeSelect
                    id='shop-product-kind'
                    className='w-full [&_select]:min-h-10'
                    value={field.value}
                    disabled={!!props.product || mutation.isPending}
                    onChange={(event) => {
                      field.onChange(event.target.value)
                      if (event.target.value === 'manual_digital') {
                        variants.replace(form.getValues('variants').slice(0, 1))
                      }
                    }}
                  >
                    <NativeSelectOption value='manual_digital'>
                      {t('Manual delivery')}
                    </NativeSelectOption>
                    <NativeSelectOption value='subscription_preview'>
                      {t('Subscription preview')}
                    </NativeSelectOption>
                  </NativeSelect>
                )}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor='shop-product-category'>
                {t('Category')}
              </FieldLabel>
              <Input
                id='shop-product-category'
                className='min-h-10'
                maxLength={40}
                placeholder='Gemini'
                aria-invalid={!!form.formState.errors.category}
                {...form.register('category')}
              />
              {form.formState.errors.category && (
                <FieldError>{t('Enter a category')}</FieldError>
              )}
            </Field>
          </div>
          <Field>
            <FieldLabel htmlFor='shop-product-name'>
              {t('Product name')}
            </FieldLabel>
            <Input
              id='shop-product-name'
              className='min-h-10'
              maxLength={100}
              aria-invalid={!!form.formState.errors.name}
              {...form.register('name')}
            />
            {form.formState.errors.name && (
              <FieldError>{t('Enter a product name')}</FieldError>
            )}
          </Field>
          <Field>
            <FieldLabel htmlFor='shop-product-description'>
              {t('Description')}
            </FieldLabel>
            <Textarea
              id='shop-product-description'
              rows={3}
              maxLength={2_000}
              {...form.register('description')}
            />
          </Field>
          <Field
            orientation='horizontal'
            className='justify-between rounded-lg border p-3'
          >
            <FieldLabel htmlFor='shop-product-listed'>
              {t('List in the shop')}
            </FieldLabel>
            <Controller
              control={form.control}
              name='listed'
              render={({ field }) => (
                <Switch
                  id='shop-product-listed'
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </Field>
        </FieldGroup>

        <div className='space-y-3'>
          {variants.fields.map((variant, index) => (
            <fieldset
              key={variant.id}
              className='border-border min-w-0 space-y-3 rounded-lg border p-3'
            >
              <legend className='px-1 text-sm font-medium'>
                {kind === 'subscription_preview'
                  ? t('Specification {{number}}', { number: index + 1 })
                  : t('Price and stock')}
              </legend>
              {kind === 'subscription_preview' && (
                <Field>
                  <FieldLabel htmlFor={`shop-label-${index}`}>
                    {t('Specification')}
                  </FieldLabel>
                  <Input
                    id={`shop-label-${index}`}
                    placeholder={t('Example: One month')}
                    maxLength={80}
                    {...form.register(`variants.${index}.label`)}
                  />
                </Field>
              )}
              <div className='grid gap-3 sm:grid-cols-2'>
                <Field>
                  <FieldLabel htmlFor={`shop-price-${index}`}>
                    {t('Price (CNY)')}
                  </FieldLabel>
                  <Input
                    id={`shop-price-${index}`}
                    className='min-h-10'
                    inputMode='decimal'
                    maxLength={10}
                    placeholder='19.90'
                    aria-invalid={
                      !!form.formState.errors.variants?.[index]?.price
                    }
                    {...form.register(`variants.${index}.price`)}
                  />
                  {form.formState.errors.variants?.[index]?.price && (
                    <FieldError>{t('Enter a valid price')}</FieldError>
                  )}
                </Field>
                {kind === 'manual_digital' && (
                  <Field>
                    <FieldLabel htmlFor={`shop-stock-${index}`}>
                      {t('Stock (optional)')}
                    </FieldLabel>
                    <Input
                      id={`shop-stock-${index}`}
                      className='min-h-10'
                      inputMode='numeric'
                      maxLength={6}
                      aria-invalid={
                        !!form.formState.errors.variants?.[index]?.stock
                      }
                      {...form.register(`variants.${index}.stock`)}
                    />
                    {form.formState.errors.variants?.[index]?.stock ? (
                      <FieldError>
                        {t('Enter a valid stock quantity')}
                      </FieldError>
                    ) : (
                      <FieldDescription>
                        {t('Leave empty for on-demand delivery.')}
                      </FieldDescription>
                    )}
                  </Field>
                )}
              </div>
              {kind === 'subscription_preview' && (
                <div className='flex flex-wrap items-center justify-between gap-2'>
                  <Field orientation='horizontal'>
                    <FieldLabel htmlFor={`shop-enabled-${index}`}>
                      {t('Show specification')}
                    </FieldLabel>
                    <Controller
                      control={form.control}
                      name={`variants.${index}.enabled`}
                      render={({ field }) => (
                        <Switch
                          id={`shop-enabled-${index}`}
                          checked={field.value}
                          onCheckedChange={field.onChange}
                        />
                      )}
                    />
                  </Field>
                  {variant.savedId === 0 && variants.fields.length > 1 && (
                    <Button
                      type='button'
                      variant='ghost'
                      size='sm'
                      onClick={() => variants.remove(index)}
                    >
                      {t('Remove')}
                    </Button>
                  )}
                </div>
              )}
            </fieldset>
          ))}
          {kind === 'subscription_preview' && variants.fields.length < 16 && (
            <Button
              type='button'
              variant='outline'
              onClick={() => variants.append(newVariant)}
            >
              <Plus aria-hidden /> {t('Add specification')}
            </Button>
          )}
        </div>
        <div className='flex justify-end gap-2'>
          <Button
            type='button'
            variant='outline'
            onClick={props.onClose}
            disabled={mutation.isPending}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='submit'
            className='min-h-10'
            disabled={mutation.isPending}
          >
            {t('Save product')}
          </Button>
        </div>
      </form>
    </Dialog>
  )
}
