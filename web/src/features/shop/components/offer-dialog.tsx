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
import { Link } from '@tanstack/react-router'
import { ShoppingBag } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { useStatus } from '@/hooks/use-status'
import { toIntlLocale } from '@/i18n/languages'
import { useAuthStore } from '@/stores/auth-store'

import { createShopOrder } from '../api'
import { formatShopPrice, shopRandomCode } from '../lib'
import type { ShopPaymentMethod, ShopProduct } from '../types'
import { ShopPayButton } from './pay-button'
import { ShopOrderStatus } from './shop-state'

const checkoutSchema = z.object({
  contact_email: z.union([z.email().max(254), z.literal('')]),
  payment_method: z.string().min(1),
})
type CheckoutFields = z.infer<typeof checkoutSchema>

export function ShopOfferDialog(props: {
  product: ShopProduct
  methods: ShopPaymentMethod[]
  redirectTo: string
  onClose: () => void
}) {
  const { t, i18n } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const { status } = useStatus()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [guest, setGuest] = useState(false)
  const [variantId, setVariantId] = useState(props.product.variants[0]?.id)
  const [checkoutKey] = useState(shopRandomCode)
  const [guestCode] = useState(shopRandomCode)
  const variant = props.product.variants.find((item) => item.id === variantId)
  const form = useForm<CheckoutFields>({
    resolver: zodResolver(checkoutSchema),
    defaultValues: {
      contact_email: '',
      payment_method: props.methods[0]?.type ?? '',
    },
  })
  const create = useMutation({ mutationFn: createShopOrder })
  const order = create.data
  const signInTarget =
    status?.register_enabled === false || status?.self_use_mode_enabled
      ? '/sign-in'
      : '/sign-up'

  const submit = form.handleSubmit((input) => {
    if (
      !variant ||
      !props.product.orderable ||
      variant.sold_out ||
      (!user && !guest)
    ) {
      return
    }
    create.mutate({
      ...input,
      contact_email: input.contact_email.trim(),
      product_id: props.product.id,
      variant_id: variant.id,
      expected_minor: variant.price_minor,
      checkout_key: checkoutKey,
      guest_code: user ? '' : guestCode,
    })
  })

  let action: ReactNode
  if (order) {
    action = (
      <>
        <ShopOrderStatus order={order} />
        <dl className='grid gap-3 text-sm'>
          <div className='min-w-0'>
            <dt className='text-muted-foreground'>{t('Order number')}</dt>
            <dd className='flex items-center justify-between gap-2'>
              <code className='min-w-0 wrap-anywhere'>{order.order_no}</code>
              <CopyButton
                value={order.order_no}
                aria-label={t('Copy order number')}
              />
            </dd>
          </div>
          {!user && (
            <div className='min-w-0'>
              <dt className='text-muted-foreground'>
                {t('Guest lookup code')}
              </dt>
              <dd className='flex items-center justify-between gap-2'>
                <code className='min-w-0 wrap-anywhere'>{guestCode}</code>
                <CopyButton
                  value={guestCode}
                  aria-label={t('Copy lookup code')}
                />
              </dd>
            </div>
          )}
        </dl>
        {!user && (
          <Alert>
            <AlertDescription>
              {t(
                'Save the order number and lookup code before paying. You will need them to open this guest order.'
              )}
            </AlertDescription>
          </Alert>
        )}
        <div className='flex flex-wrap justify-end gap-2'>
          {!user && (
            <CopyButton
              value={`${t('Order number')}: ${order.order_no}\n${t('Guest lookup code')}: ${guestCode}`}
              aria-label={t('Copy order and lookup code')}
              className='min-h-10 w-full sm:w-auto'
              variant='outline'
              size='default'
            >
              {t('Copy order and lookup code')}
            </CopyButton>
          )}
          <ShopPayButton
            className='w-full sm:w-auto'
            access={{
              order_no: order.order_no,
              guest_code: user ? '' : guestCode,
            }}
          />
        </div>
      </>
    )
  } else if (!props.product.orderable) {
    action = (
      <Alert>
        <AlertDescription>
          {t('This item is a preview and is not open for purchase yet.')}
        </AlertDescription>
      </Alert>
    )
  } else if (variant?.sold_out) {
    action = (
      <Alert>
        <AlertDescription>{t('Sold out')}</AlertDescription>
      </Alert>
    )
  } else if (props.methods.length === 0) {
    action = (
      <Alert>
        <AlertDescription>
          {t('Payments are temporarily unavailable.')}
        </AlertDescription>
      </Alert>
    )
  } else if (!user && !guest) {
    action = (
      <div className='grid gap-2 sm:grid-cols-2'>
        <Button
          className='min-h-10'
          variant='outline'
          onClick={() => setGuest(true)}
        >
          {t('Continue as guest')}
        </Button>
        <Link
          className={buttonVariants({ className: 'min-h-10' })}
          to={signInTarget}
          search={{ redirect: props.redirectTo }}
        >
          {t('Sign in or register')}
        </Link>
      </div>
    )
  } else {
    action = (
      <form onSubmit={submit} className='space-y-4'>
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor='shop-email'>
              {t('Delivery email (optional)')}
            </FieldLabel>
            <Input
              id='shop-email'
              type='email'
              autoComplete='email'
              maxLength={254}
              className='min-h-10'
              disabled={create.isPending}
              aria-invalid={!!form.formState.errors.contact_email}
              {...form.register('contact_email')}
            />
            <FieldDescription>
              {t(
                'Leave an email if the seller needs to contact you about delivery.'
              )}
            </FieldDescription>
            {form.formState.errors.contact_email && (
              <FieldError>{t('Enter a valid email address')}</FieldError>
            )}
          </Field>
          <Field>
            <FieldLabel htmlFor='shop-payment-method'>
              {t('Payment Method')}
            </FieldLabel>
            <NativeSelect
              id='shop-payment-method'
              className='w-full [&_select]:min-h-10'
              disabled={create.isPending}
              {...form.register('payment_method')}
            >
              {props.methods.map((method) => (
                <NativeSelectOption key={method.type} value={method.type}>
                  {method.name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Field>
        </FieldGroup>
        <div className='flex justify-end'>
          <Button
            type='submit'
            className='min-h-10 w-full sm:w-auto'
            disabled={create.isPending || !variant}
          >
            <ShoppingBag aria-hidden /> {t('Create order')}
          </Button>
        </div>
      </form>
    )
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !create.isPending) props.onClose()
      }}
      title={order ? t('Order created') : props.product.name}
      titleClassName='text-xl font-semibold'
      description={order ? undefined : props.product.category}
      contentClassName='sm:max-w-lg'
    >
      <div className='space-y-4'>
        {!order && props.product.description && (
          <p className='text-muted-foreground text-sm leading-relaxed wrap-break-word whitespace-pre-line'>
            {props.product.description}
          </p>
        )}
        {!order && props.product.variants.length > 1 && (
          <Field>
            <FieldLabel id='shop-variant-label'>
              {t('Specification')}
            </FieldLabel>
            <RadioGroup
              aria-labelledby='shop-variant-label'
              value={variantId}
              disabled={create.isPending}
              onValueChange={(value) => setVariantId(Number(value))}
            >
              {props.product.variants.map((item) => {
                const optionId = `shop-variant-${item.id}`
                return (
                  <FieldLabel
                    key={item.id}
                    htmlFor={optionId}
                    className='hover:bg-muted/40 min-h-11 w-full cursor-pointer items-center gap-3 rounded-lg border px-3 py-2.5'
                  >
                    <RadioGroupItem
                      id={optionId}
                      value={item.id}
                      aria-labelledby={`${optionId}-name`}
                      aria-describedby={`${optionId}-price`}
                    />
                    <span
                      id={`${optionId}-name`}
                      className='min-w-0 flex-1 text-sm wrap-anywhere'
                    >
                      {item.label}
                    </span>
                    <span
                      id={`${optionId}-price`}
                      className='shrink-0 text-sm font-medium tabular-nums'
                    >
                      {formatShopPrice(item.price_minor, locale)}
                    </span>
                  </FieldLabel>
                )
              })}
            </RadioGroup>
          </Field>
        )}
        {variant && (
          <div
            role='group'
            aria-label={t('Order summary')}
            className='bg-muted/45 flex items-center justify-between gap-3 rounded-lg p-3'
          >
            <span className='min-w-0 text-sm font-medium wrap-break-word'>
              {order?.product_name ?? (variant.label || props.product.name)}
            </span>
            <strong className='shrink-0 text-lg tabular-nums'>
              {formatShopPrice(
                order?.price_minor ?? variant.price_minor,
                locale
              )}
            </strong>
          </div>
        )}
        {action}
      </div>
    </Dialog>
  )
}
