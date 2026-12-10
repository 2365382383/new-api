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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Controller, useFieldArray, useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  SideDrawerSection,
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
  sideDrawerSwitchItemClassName,
} from '@/components/drawer-layout'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Sheet,
  SheetContent,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { useAuthStore } from '@/stores/auth-store'

import { saveShopAdminProduct } from '../api'
import {
  shopDeliveryMethods,
  shopProductTypeOptions,
  shopProductTypes,
} from '../constants'
import {
  newShopVariant,
  shopProductFormSchema,
  type ShopProductFields,
} from '../lib/product-form'
import type { ShopDeliveryMethod, ShopProduct } from '../types'
import { ShopProductVariants } from './product-variants'

export function ShopProductEditor(props: {
  product?: ShopProduct
  onClose: () => void
}) {
  const { t } = useTranslation()
  const session = useAuthStore((state) => state.auth.session?.sid)
  const queryClient = useQueryClient()
  const form = useForm<ShopProductFields>({
    resolver: zodResolver(shopProductFormSchema),
    defaultValues: {
      product_type: props.product?.product_type ?? 'openai',
      delivery_method: props.product?.delivery_method ?? 'manual',
      name: props.product?.name ?? '',
      description: props.product?.description ?? '',
      listed: false,
      variants: props.product?.variants.map((variant) => ({
        savedId: variant.id,
        label: variant.label,
        price: (variant.price_minor / 100).toFixed(2),
        stock: variant.stock?.toString() ?? '',
        enabled: variant.enabled,
      })) ?? [newShopVariant],
    },
  })
  const productType = useWatch({ control: form.control, name: 'product_type' })
  const typeOptions = shopProductTypeOptions.map((value) => ({
    value,
    label: t(shopProductTypes[value].labelKey),
  }))
  const deliveryOptions = (
    Object.keys(shopDeliveryMethods) as ShopDeliveryMethod[]
  ).map((value) => ({ value, label: t(shopDeliveryMethods[value]) }))
  const variants = useFieldArray({ control: form.control, name: 'variants' })
  const mutation = useMutation({
    mutationFn: (value: ShopProductFields) =>
      saveShopAdminProduct(props.product?.id, {
        ...value,
        listed: props.product ? undefined : value.listed,
        variants: value.variants.map((variant) => {
          const prior = props.product?.variants.find(
            (item) => item.id === variant.savedId
          )
          const stock = variant.stock === '' ? null : Number(variant.stock)
          const [whole, fraction = ''] = variant.price.split('.')
          return {
            id: variant.savedId,
            label: shopProductTypes[value.product_type].requiresRegion
              ? variant.label
              : '',
            enabled:
              !shopProductTypes[value.product_type].requiresRegion ||
              variant.enabled,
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
      void queryClient.invalidateQueries({
        queryKey: ['shop-admin', session, 'products'],
      })
      void queryClient.invalidateQueries({ queryKey: ['shop', 'catalog'] })
      props.onClose()
    },
  })

  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !mutation.isPending) props.onClose()
      }}
    >
      <SheetContent className={sideDrawerContentClassName('sm:max-w-xl')}>
        <SheetHeader className={sideDrawerHeaderClassName('pr-14 sm:pr-14')}>
          <SheetTitle>
            {props.product ? t('Edit shop product') : t('Add shop product')}
          </SheetTitle>
        </SheetHeader>
        <form
          id='shop-product-form'
          className={sideDrawerFormClassName()}
          onSubmit={form.handleSubmit((value) => mutation.mutate(value))}
        >
          <SideDrawerSection>
            <FieldGroup className='gap-4'>
              <div className='grid gap-4 sm:grid-cols-2'>
                <Field>
                  <FieldLabel htmlFor='shop-product-type'>
                    {t('Product type')}
                  </FieldLabel>
                  <Controller
                    control={form.control}
                    name='product_type'
                    render={({ field }) => (
                      <Select
                        name={field.name}
                        items={typeOptions}
                        value={field.value}
                        disabled={!!props.product || mutation.isPending}
                        onValueChange={(type) => {
                          if (type === null) return
                          const limit = shopProductTypes[type].maxVariants
                          if (variants.fields.length > limit) {
                            variants.replace(
                              form.getValues('variants').slice(0, limit)
                            )
                          }
                          form.clearErrors('variants')
                          field.onChange(type)
                        }}
                      >
                        <SelectTrigger
                          id='shop-product-type'
                          className='w-full'
                          ref={field.ref}
                          onBlur={field.onBlur}
                        >
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent alignItemWithTrigger={false}>
                          <SelectGroup>
                            {typeOptions.map((option) => (
                              <SelectItem
                                key={option.value}
                                value={option.value}
                              >
                                {option.label}
                              </SelectItem>
                            ))}
                          </SelectGroup>
                        </SelectContent>
                      </Select>
                    )}
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor='shop-delivery-method'>
                    {t('Delivery method')}
                  </FieldLabel>
                  <Controller
                    control={form.control}
                    name='delivery_method'
                    render={({ field }) => (
                      <Select
                        name={field.name}
                        items={deliveryOptions}
                        value={field.value}
                        disabled={mutation.isPending}
                        onValueChange={(value) => {
                          if (value !== null) field.onChange(value)
                        }}
                      >
                        <SelectTrigger
                          id='shop-delivery-method'
                          className='w-full'
                          ref={field.ref}
                          onBlur={field.onBlur}
                        >
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent alignItemWithTrigger={false}>
                          <SelectGroup>
                            {deliveryOptions.map((option) => (
                              <SelectItem
                                key={option.value}
                                value={option.value}
                              >
                                {option.label}
                              </SelectItem>
                            ))}
                          </SelectGroup>
                        </SelectContent>
                      </Select>
                    )}
                  />
                </Field>
              </div>
              <Field data-invalid={!!form.formState.errors.name}>
                <FieldLabel htmlFor='shop-product-name'>
                  {t('Product name')}
                </FieldLabel>
                <Input
                  id='shop-product-name'
                  maxLength={100}
                  disabled={mutation.isPending}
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
                  disabled={mutation.isPending}
                  {...form.register('description')}
                />
              </Field>
              {!props.product && (
                <Field
                  orientation='horizontal'
                  className={sideDrawerSwitchItemClassName()}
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
                        disabled={mutation.isPending}
                        onCheckedChange={field.onChange}
                      />
                    )}
                  />
                </Field>
              )}
            </FieldGroup>
          </SideDrawerSection>
          <ShopProductVariants
            form={form}
            variants={variants}
            type={productType}
            disabled={mutation.isPending}
          />
        </form>
        <SheetFooter className={sideDrawerFooterClassName()}>
          <Button
            variant='outline'
            onClick={props.onClose}
            disabled={mutation.isPending}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='submit'
            form='shop-product-form'
            disabled={mutation.isPending}
          >
            {mutation.isPending ? t('Saving...') : t('Save product')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
