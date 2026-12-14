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
import { useMutation, useQuery } from '@tanstack/react-query'
import { ReceiptText, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toIntlLocale } from '@/i18n/languages'
import { formatTimestamp } from '@/lib/format'
import { useAuthStore } from '@/stores/auth-store'

import {
  getShopAccountOrder,
  listShopAccountOrders,
  lookupShopGuestOrder,
} from '../api'
import { useShopPaymentStatus } from '../hooks/use-shop-payment-status'
import { formatShopPrice, shopContactEmail, shopOrderNumber } from '../lib'
import type { ShopOrder, ShopOrderAccess } from '../types'
import { ShopContactEmailField } from './contact-email-field'
import { ShopPayButton } from './pay-button'
import { ShopOrderStatus, ShopPagination } from './shop-state'

const lookupSchema = z.object({
  order_no: z.string().trim().regex(shopOrderNumber),
  contact_email: shopContactEmail,
})

function ShopOrderDetail(props: {
  order: ShopOrder
  access: ShopOrderAccess
  fetching: boolean
  onRefresh: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const order = props.order
  const paymentStatus = useShopPaymentStatus(order)
  return (
    <div className='space-y-4'>
      <div className='bg-muted/45 flex flex-wrap items-start justify-between gap-2 rounded-lg p-4'>
        <div className='min-w-0'>
          <h3 className='text-base font-semibold wrap-break-word'>
            {order.product_name}
          </h3>
          {order.variant_label && (
            <p className='text-muted-foreground text-sm'>
              {order.variant_label}
            </p>
          )}
        </div>
        <strong className='text-lg tabular-nums'>
          {formatShopPrice(order.price_minor, locale)}
        </strong>
      </div>
      <div className='flex flex-wrap items-center gap-2'>
        <ShopOrderStatus order={order} />
        {order.paid_at > 0 && (
          <span className='text-muted-foreground text-xs tabular-nums'>
            {formatTimestamp(order.paid_at)}
          </span>
        )}
      </div>
      <div className='flex min-w-0 items-center gap-2'>
        <code className='min-w-0 text-sm wrap-anywhere'>{order.order_no}</code>
        <CopyButton
          value={order.order_no}
          aria-label={t('Copy order number')}
        />
      </div>
      {order.delivery_note && (
        <div className='border-border bg-card space-y-1.5 rounded-lg border p-4'>
          <h3 className='text-sm font-semibold'>{t('Delivery details')}</h3>
          <p className='text-foreground/85 text-sm leading-relaxed wrap-anywhere whitespace-pre-wrap'>
            {order.delivery_note}
          </p>
        </div>
      )}
      <div className='flex flex-wrap justify-end gap-2'>
        <Button
          variant='outline'
          className='min-h-10'
          disabled={props.fetching}
          onClick={props.onRefresh}
        >
          <RefreshCw aria-hidden /> {t('Refresh')}
        </Button>
        {paymentStatus === 'awaiting_payment' && (
          <ShopPayButton access={props.access} />
        )}
      </div>
    </div>
  )
}

function GuestLookup(props: { number?: string }) {
  const { t } = useTranslation()
  const form = useForm<z.infer<typeof lookupSchema>>({
    resolver: zodResolver(lookupSchema),
    defaultValues: { order_no: props.number ?? '', contact_email: '' },
  })
  const lookup = useMutation({
    mutationFn: lookupShopGuestOrder,
    meta: { errorToast: false },
  })

  if (lookup.data && lookup.variables) {
    const access = lookup.variables
    return (
      <div className='space-y-3'>
        <ShopOrderDetail
          order={lookup.data}
          access={access}
          fetching={lookup.isPending}
          onRefresh={() => lookup.mutate(access)}
        />
        <Button variant='ghost' onClick={() => lookup.reset()}>
          {t('Look up another order')}
        </Button>
      </div>
    )
  }
  return (
    <form
      className='space-y-4'
      noValidate
      onSubmit={form.handleSubmit((input) => lookup.mutate(input))}
    >
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor='shop-order-number'>
            {t('Order number')}
          </FieldLabel>
          <Input
            id='shop-order-number'
            className='min-h-10'
            autoComplete='off'
            maxLength={40}
            aria-invalid={!!form.formState.errors.order_no}
            {...form.register('order_no')}
          />
          {form.formState.errors.order_no && (
            <FieldError>{t('Enter a valid order number')}</FieldError>
          )}
        </Field>
        <ShopContactEmailField
          id='shop-guest-email'
          label={t('Checkout email')}
          description={t(
            'Use the same email you entered when placing the order.'
          )}
          autoComplete='email'
          required
          invalid={!!form.formState.errors.contact_email}
          {...form.register('contact_email')}
        />
      </FieldGroup>
      {lookup.isError && (
        <p className='text-destructive text-sm' role='alert'>
          {t('The shop item or order could not be found')}
        </p>
      )}
      <div className='flex justify-end'>
        <Button type='submit' className='min-h-10' disabled={lookup.isPending}>
          {t('Look up order')}
        </Button>
      </div>
    </form>
  )
}

function AccountOrders(props: { initialOrder?: string; session: string }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [number, setNumber] = useState(props.initialOrder)
  const [page, setPage] = useState(1)
  const history = useQuery({
    queryKey: ['shop', 'account', props.session, page],
    queryFn: () => listShopAccountOrders(page),
    enabled: !number,
    gcTime: 0,
  })
  const order = useQuery({
    queryKey: ['shop', 'order', props.session, number],
    queryFn: () => getShopAccountOrder(number ?? ''),
    enabled: !!number,
    gcTime: 0,
    retry: false,
    meta: { errorToast: false },
    refetchInterval: (query) =>
      query.state.data?.payment_status === 'awaiting_payment' &&
      query.state.data.expires_at * 1000 > Date.now()
        ? 4_000
        : false,
  })
  if (number) {
    let detail = (
      <ErrorState
        description={t('If you ordered as a guest, use the guest lookup tab.')}
        className='min-h-36'
      />
    )
    if (order.isPending) {
      detail = <LoadingState />
    } else if (order.data) {
      detail = (
        <ShopOrderDetail
          order={order.data}
          access={{ order_no: number }}
          fetching={order.isFetching}
          onRefresh={() => void order.refetch()}
        />
      )
    }
    return (
      <div className='space-y-3'>
        <Button variant='ghost' onClick={() => setNumber(undefined)}>
          {t('Back to orders')}
        </Button>
        {detail}
      </div>
    )
  }
  if (history.isPending) return <LoadingState />
  if (history.isError) {
    return <ErrorState onRetry={() => void history.refetch()} />
  }
  if (!history.data.items.length) {
    return (
      <EmptyState
        icon={ReceiptText}
        title={t('No orders yet')}
        className='min-h-38'
      />
    )
  }
  return (
    <div className='space-y-3'>
      <ul className='divide-border divide-y'>
        {history.data.items.map((item) => (
          <li
            key={item.order_no}
            className='grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 py-2'
          >
            <div className='flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1'>
              <p className='min-w-0 text-sm font-medium wrap-anywhere'>
                {item.product_name}
              </p>
              <ShopOrderStatus order={item} />
            </div>
            <div className='flex flex-wrap items-center justify-end gap-1.5 text-sm'>
              <span className='font-medium tabular-nums'>
                {formatShopPrice(item.price_minor, locale)}
              </span>
              <Button
                variant='outline'
                size='sm'
                onClick={() => setNumber(item.order_no)}
              >
                {t('Details')}
              </Button>
            </div>
          </li>
        ))}
      </ul>
      <ShopPagination data={history.data} onPageChange={setPage} />
    </div>
  )
}

export function ShopOrdersDialog(props: {
  number?: string
  guest?: boolean
  onClose: () => void
}) {
  const { t } = useTranslation()
  const session = useAuthStore((state) => state.auth.session?.sid)
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      title={t('Shop orders')}
      contentClassName='sm:max-w-xl'
    >
      {session ? (
        <Tabs
          defaultValue={props.guest ? 'guest' : 'account'}
          className='gap-4'
        >
          <TabsList>
            <TabsTrigger value='account'>{t('My orders')}</TabsTrigger>
            <TabsTrigger value='guest'>{t('Guest lookup')}</TabsTrigger>
          </TabsList>
          <TabsContent value='account'>
            <AccountOrders
              initialOrder={props.guest ? undefined : props.number}
              session={session}
            />
          </TabsContent>
          <TabsContent value='guest'>
            <GuestLookup number={props.number} />
          </TabsContent>
        </Tabs>
      ) : (
        <GuestLookup number={props.number} />
      )}
    </Dialog>
  )
}
