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
import { ArrowLeft, ArrowRight, ShoppingBag } from 'lucide-react'
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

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
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { useStatus } from '@/hooks/use-status'
import { useAuthStore } from '@/stores/auth-store'

import { createShopOrder } from '../api'
import { shopDeliveryMethods, shopProductTypes } from '../constants'
import {
  isShopPurchaseNoticeRemembered,
  rememberShopPurchaseNotice,
  shopContactEmail,
  shopRandomCode,
  shopSessionError,
  shopSessionMaxLength,
} from '../lib'
import type { ShopCheckout, ShopPaymentMethod, ShopProduct } from '../types'
import { ShopCheckoutOrderCreated } from './checkout-order-created'
import { ShopContactEmailField } from './contact-email-field'
import { ShopOrderSummary } from './order-summary'
import { ShopPurchaseNotice } from './purchase-notice'
import { ShopSessionGuide } from './session-guide'
import { ShopSubscriptionRegions } from './subscription-regions'

const checkoutSchema = z.object({
  contact_email: shopContactEmail,
  payment_method: z.string().min(1),
  session: z.string(),
})
type CheckoutFields = z.infer<typeof checkoutSchema>

export function ShopOfferDialog(props: {
  product: ShopProduct
  methods: ShopPaymentMethod[]
  redirectTo: string
  initialRegionId?: number
  onClose: () => void
}) {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const paymentOptions = props.methods.map((method) => ({
    value: method.type,
    label: method.name,
  }))
  const { status } = useStatus()
  const type = shopProductTypes[props.product.product_type]
  const subscription = props.product.product_type === 'openai'
  const variants = props.product.variants.filter((item) => item.enabled)
  const regions = variants.filter((item) => item.label.trim() !== '')
  const initialRegion = regions.find(
    (item) => item.id === props.initialRegionId && !item.sold_out
  )
  const defaultRegion = initialRegion ?? regions.find((item) => !item.sold_out)
  const [guest, setGuest] = useState(false)
  const [purchaseNoticeConfirmed, setPurchaseNoticeConfirmed] = useState(
    () => subscription && isShopPurchaseNoticeRemembered()
  )
  const [sessionEdited, setSessionEdited] = useState(false)
  const [checkoutKey] = useState(shopRandomCode)
  const [regionId, setRegionId] = useState(defaultRegion?.id)
  const [regionConfirmed, setRegionConfirmed] = useState(!!initialRegion)
  const stepHeading = useRef<HTMLHeadingElement>(null)
  const variant = subscription
    ? regions.find((item) => item.id === regionId && !item.sold_out)
    : variants[0]
  const selectingRegion = subscription && (!regionConfirmed || !variant)
  const hasBuyer = !!user || guest
  const showPurchaseNotice =
    subscription &&
    !purchaseNoticeConfirmed &&
    hasBuyer &&
    props.methods.length > 0
  const form = useForm<CheckoutFields>({
    resolver: zodResolver(checkoutSchema),
    defaultValues: {
      contact_email: '',
      payment_method: props.methods[0]?.type ?? '',
      session: '',
    },
  })
  const create = useMutation({
    mutationFn: (input: ShopCheckout) => createShopOrder(input, !user),
  })
  const session = form.watch('session')
  const sessionError = useMemo(() => shopSessionError(session), [session])
  const order = create.data
  const contactEmail = create.variables?.contact_email ?? ''
  const signInTarget =
    status?.register_enabled === false || status?.self_use_mode_enabled
      ? '/sign-in'
      : '/sign-up'
  const signInRedirect =
    subscription && variant
      ? `${props.redirectTo}&region=${variant.id}`
      : props.redirectTo

  useEffect(() => {
    stepHeading.current?.focus()
  }, [selectingRegion, showPurchaseNotice])

  const submit = form.handleSubmit(
    (input) => {
      if (subscription && shopSessionError(input.session)) {
        setSessionEdited(true)
        return
      }
      if (
        !variant ||
        variant.sold_out ||
        selectingRegion ||
        !hasBuyer ||
        !props.methods.some((method) => method.type === input.payment_method)
      ) {
        return
      }
      create.mutate({
        contact_email: input.contact_email,
        payment_method: input.payment_method,
        product_id: props.product.id,
        variant_id: variant.id,
        expected_minor: variant.price_minor,
        expected_region: subscription ? variant.label : undefined,
        checkout_key: checkoutKey,
        buyer_input: subscription ? { session: input.session } : {},
      })
    },
    () => {
      if (subscription) setSessionEdited(true)
    }
  )

  let action: ReactNode
  if (order) {
    action = (
      <ShopCheckoutOrderCreated
        order={order}
        email={contactEmail}
        guest={!user}
      />
    )
  } else if (selectingRegion) {
    action = (
      <section className='space-y-3'>
        <h3
          ref={stepHeading}
          tabIndex={-1}
          className='font-semibold outline-none'
        >
          {t('Choose a region')}
        </h3>
        {regions.length > 0 ? (
          <ShopSubscriptionRegions
            items={regions}
            value={regionId}
            onChange={setRegionId}
          />
        ) : (
          <Alert>
            <AlertDescription>
              {t('No regions are available for this plan.')}
            </AlertDescription>
          </Alert>
        )}
        <div className='flex justify-end'>
          <Button
            className='min-h-10 w-full sm:w-auto'
            disabled={!variant}
            onClick={() => setRegionConfirmed(true)}
          >
            {t('Continue to contact details')} <ArrowRight aria-hidden />
          </Button>
        </div>
      </section>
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
  } else if (!hasBuyer) {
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
          search={{ redirect: signInRedirect }}
        >
          {t('Sign in or register')}
        </Link>
      </div>
    )
  } else if (showPurchaseNotice) {
    action = (
      <ShopPurchaseNotice
        onConfirm={(remember) => {
          if (remember) rememberShopPurchaseNotice()
          setPurchaseNoticeConfirmed(true)
        }}
      />
    )
  } else {
    action = (
      <form onSubmit={submit} className='space-y-4' noValidate>
        <FieldGroup>
          {subscription && (
            <Field data-invalid={sessionEdited && !!sessionError}>
              <div className='flex items-center justify-between gap-3'>
                <div className='flex min-w-0 flex-wrap items-center gap-x-1'>
                  <FieldLabel htmlFor='shop-chatgpt-session'>
                    {t('ChatGPT complete Session')}
                  </FieldLabel>
                  <ShopSessionGuide />
                </div>
                {sessionEdited && (
                  <span
                    role='status'
                    className={
                      sessionError
                        ? 'text-destructive text-xs'
                        : 'text-xs text-green-700 dark:text-green-300'
                    }
                  >
                    {sessionError ? t('Format incorrect') : t('Format correct')}
                  </span>
                )}
              </div>
              <Textarea
                id='shop-chatgpt-session'
                className='field-sizing-fixed h-32 min-h-32 resize-none font-mono text-xs leading-relaxed'
                rows={6}
                required
                spellCheck={false}
                autoComplete='off'
                disabled={create.isPending}
                placeholder='{"accessToken":"...","sessionToken":"...","user":{...}}'
                aria-invalid={sessionEdited && !!sessionError}
                aria-describedby={
                  sessionEdited && sessionError
                    ? 'shop-chatgpt-session-help shop-chatgpt-session-error'
                    : 'shop-chatgpt-session-help'
                }
                {...form.register('session', {
                  onChange: () => setSessionEdited(true),
                })}
              />
              <FieldDescription className='flex items-baseline justify-between gap-2 leading-relaxed'>
                <span
                  id='shop-chatgpt-session-help'
                  className='min-w-0 wrap-anywhere'
                >
                  {t(
                    'Paste the complete JSON returned by chatgpt.com/api/auth/session.'
                  )}
                </span>
                <span className='shrink-0 text-xs whitespace-nowrap tabular-nums'>
                  {session.length} / {shopSessionMaxLength}
                </span>
              </FieldDescription>
              {sessionEdited && sessionError && (
                <FieldError id='shop-chatgpt-session-error'>
                  {t(sessionError)}
                </FieldError>
              )}
            </Field>
          )}
          <ShopContactEmailField
            id='shop-email'
            label={t('Notification email')}
            description={
              guest
                ? t(
                    'We will email your order number after payment and notify you again when it is delivered.'
                  )
                : t('We will email you when your order is delivered.')
            }
            autoComplete='email'
            required
            disabled={create.isPending}
            invalid={!!form.formState.errors.contact_email}
            {...form.register('contact_email')}
          />
          <Field>
            <FieldLabel htmlFor='shop-payment-method'>
              {t('Payment Method')}
            </FieldLabel>
            <Controller
              name='payment_method'
              control={form.control}
              render={({ field }) => (
                <Select
                  name={field.name}
                  items={paymentOptions}
                  value={field.value}
                  disabled={create.isPending}
                  onValueChange={field.onChange}
                >
                  <SelectTrigger
                    id='shop-payment-method'
                    className='min-h-10 w-full'
                    ref={field.ref}
                    onBlur={field.onBlur}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      {paymentOptions.map((option) => (
                        <SelectItem key={option.value} value={option.value}>
                          {option.label}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
              )}
            />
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

  const regionLabel = order?.variant_label ?? variant?.label
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !create.isPending) props.onClose()
      }}
      title={order ? t('Order created') : props.product.name}
      titleClassName='text-xl font-semibold'
      description={order ? undefined : t(type.labelKey)}
      contentClassName={
        subscription
          ? 'sm:max-w-2xl data-[nested-dialog-open]:invisible'
          : 'sm:max-w-lg'
      }
    >
      <div className='space-y-4'>
        {!order && props.product.description && (
          <p className='text-muted-foreground text-sm leading-relaxed wrap-break-word whitespace-pre-line'>
            {props.product.description}
          </p>
        )}
        {(subscription || variant) && (
          <ShopOrderSummary
            label={order?.product_name ?? props.product.name}
            priceMinor={order?.price_minor ?? variant?.price_minor}
          >
            {subscription && (
              <dl className='border-border/70 grid grid-cols-2 gap-x-4 gap-y-3 border-t pt-3 text-sm sm:grid-cols-3'>
                <div className='min-w-0'>
                  <dt className='text-muted-foreground'>
                    {t('Subscription term')}
                  </dt>
                  <dd className='mt-0.5 font-medium'>{t('One month')}</dd>
                </div>
                <div className='min-w-0'>
                  <dt className='text-muted-foreground'>{t('Region')}</dt>
                  <dd className='mt-0.5 font-medium wrap-anywhere'>
                    {regionLabel ?? t('Not selected')}
                  </dd>
                </div>
                <div>
                  <dt className='text-muted-foreground'>{t('Delivery')}</dt>
                  <dd className='mt-0.5 font-medium'>
                    {t(shopDeliveryMethods[props.product.delivery_method])}
                  </dd>
                </div>
              </dl>
            )}
          </ShopOrderSummary>
        )}
        {subscription && !selectingRegion && !order && (
          <section
            className='space-y-3'
            aria-labelledby='shop-checkout-heading'
          >
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <h3
                id='shop-checkout-heading'
                ref={stepHeading}
                tabIndex={-1}
                className='font-semibold outline-none'
              >
                {showPurchaseNotice
                  ? t('Before you buy')
                  : t('Contact details')}
              </h3>
              <Button
                variant='ghost'
                size='sm'
                disabled={create.isPending}
                onClick={() => setRegionConfirmed(false)}
              >
                <ArrowLeft aria-hidden /> {t('Change region')}
              </Button>
            </div>
            {action}
          </section>
        )}
        {(!subscription || selectingRegion || order) && action}
      </div>
    </Dialog>
  )
}
