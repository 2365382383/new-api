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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ClipboardList, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { CopyButton } from '@/components/copy-button'
import {
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table'
import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldDescription,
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
import { Textarea } from '@/components/ui/textarea'
import { toIntlLocale } from '@/i18n/languages'
import { formatTimestamp } from '@/lib/format'
import { useAuthStore } from '@/stores/auth-store'

import {
  getShopAdminOrder,
  handleShopAdminOrder,
  listShopAdminOrders,
} from '../api'
import { ShopOrderStatus, ShopPagination } from '../components/shop-state'
import { shopProductTypes } from '../constants'
import { formatShopPrice, shopOrderNumber } from '../lib'
import type { ShopAdminAction, ShopAdminOrder } from '../types'

const noteSchema = z.object({ note: z.string().trim().min(1).max(2_000) })
type NoteFields = z.infer<typeof noteSchema>

function OrderHandlingDialog(props: {
  order: ShopAdminOrder
  loadingDetails?: boolean
  onClose: () => void
  onHandled: (action: ShopAdminAction) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const form = useForm<NoteFields>({
    resolver: zodResolver(noteSchema),
    defaultValues: { note: '' },
  })
  const [confirm, setConfirm] = useState(false)
  const order = props.order
  const mutation = useMutation({
    mutationFn: (input: { action: ShopAdminAction; note: string }) =>
      handleShopAdminOrder(order.order_no, input.action, input.note),
    onSuccess: (_result, input) => {
      toast.success(t('Order updated'))
      props.onHandled(input.action)
    },
  })
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !mutation.isPending && !confirm) props.onClose()
      }}
      title={order.product_name}
      description={
        order.variant_label || t(shopProductTypes[order.product_type].labelKey)
      }
      contentClassName='sm:max-w-2xl'
    >
      <div className='space-y-4'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <ShopOrderStatus order={order} />
          <strong className='text-lg tabular-nums'>
            {formatShopPrice(order.price_minor, locale)}
          </strong>
        </div>
        <dl className='bg-muted/45 grid gap-3 rounded-lg p-3 text-sm'>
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
          <div className='grid gap-3 sm:grid-cols-2'>
            <div>
              <dt className='text-muted-foreground'>{t('Buyer')}</dt>
              <dd>
                {order.user_id
                  ? t('User #{{id}}', { id: order.user_id })
                  : t('Guest')}
              </dd>
            </div>
            <div>
              <dt className='text-muted-foreground'>{t('Payment time')}</dt>
              <dd>
                {order.paid_at > 0 ? formatTimestamp(order.paid_at) : '—'}
              </dd>
            </div>
          </div>
          {order.contact_email && (
            <div>
              <dt className='text-muted-foreground'>{t('Delivery email')}</dt>
              <dd className='wrap-anywhere'>{order.contact_email}</dd>
            </div>
          )}
          {order.provider_trade_no && (
            <div>
              <dt className='text-muted-foreground'>
                {t('Payment reference')}
              </dt>
              <dd className='font-mono wrap-anywhere'>
                {order.provider_trade_no}
              </dd>
            </div>
          )}
        </dl>
        {props.loadingDetails && <LoadingState />}
        {order.buyer_data?.session && (
          <section className='space-y-2' aria-labelledby='shop-buyer-session'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <h3 id='shop-buyer-session' className='text-sm font-semibold'>
                {t('ChatGPT Session')}
              </h3>
              <CopyButton
                value={order.buyer_data.session}
                aria-label={t('Copy Session')}
                variant='outline'
                size='sm'
              >
                {t('Copy Session')}
              </CopyButton>
            </div>
            <Textarea
              value={order.buyer_data.session}
              readOnly
              rows={8}
              spellCheck={false}
              className='max-h-64 font-mono text-xs leading-relaxed'
              aria-label={t('ChatGPT Session')}
            />
          </section>
        )}
        {order.fulfillment_status === 'awaiting_work' &&
          order.payment_status === 'paid' && (
            <div className='flex justify-end'>
              <Button
                className='min-h-10'
                disabled={mutation.isPending}
                onClick={() => mutation.mutate({ action: 'start', note: '' })}
              >
                {t('Start fulfillment')}
              </Button>
            </div>
          )}
        {order.fulfillment_status === 'processing' && (
          <form
            className='space-y-4'
            onSubmit={form.handleSubmit((input) =>
              mutation.mutate({ action: 'deliver', note: input.note })
            )}
          >
            <Field>
              <FieldLabel htmlFor='shop-delivery-note'>
                {t('Delivery instructions')}
              </FieldLabel>
              <Textarea
                id='shop-delivery-note'
                rows={4}
                maxLength={2_000}
                aria-invalid={!!form.formState.errors.note}
                {...form.register('note')}
              />
              <FieldDescription>
                {t(
                  'The buyer sees this delivery message and the same notification is sent by email.'
                )}
              </FieldDescription>
              {form.formState.errors.note && (
                <FieldError>{t('Enter delivery instructions')}</FieldError>
              )}
            </Field>
            <div className='flex justify-end'>
              <Button
                type='submit'
                className='min-h-10'
                disabled={mutation.isPending}
              >
                {t('Mark delivered')}
              </Button>
            </div>
          </form>
        )}
        {order.fulfillment_status === 'review' && (
          <>
            <Alert>
              <AlertDescription>
                {order.review_reason === 'late_payment'
                  ? t('Payment was confirmed after the reservation expired.')
                  : t('The payment was confirmed but stock was unavailable.')}
              </AlertDescription>
            </Alert>
            <div className='flex justify-end'>
              <Button className='min-h-10' onClick={() => setConfirm(true)}>
                {t('Approve fulfillment')}
              </Button>
            </div>
            <ConfirmDialog
              open={confirm}
              onOpenChange={setConfirm}
              title={t('Approve fulfillment')}
              desc={t(
                'Confirm you have checked the payment and can fulfill this order.'
              )}
              handleConfirm={() =>
                mutation.mutate({ action: 'review', note: '' })
              }
              isLoading={mutation.isPending}
            />
          </>
        )}
        {order.delivery_note && (
          <div className='space-y-1 text-sm'>
            <h3 className='font-semibold'>{t('Delivery details')}</h3>
            <p className='leading-relaxed wrap-anywhere whitespace-pre-wrap'>
              {order.delivery_note}
            </p>
          </div>
        )}
      </div>
    </Dialog>
  )
}

const searchSchema = z.object({
  order_no: z
    .string()
    .trim()
    .refine((number) => number === '' || shopOrderNumber.test(number)),
})
type SearchFields = z.infer<typeof searchSchema>

export function ShopAdminOrders() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const session = useAuthStore((state) => state.auth.session?.sid)
  const [page, setPage] = useState(1)
  const [filter, setFilter] = useState('awaiting_work')
  const statusOptions = [
    { value: 'awaiting_work', label: t('Paid · Awaiting fulfillment') },
    { value: 'processing', label: t('Preparing delivery') },
    { value: 'delivered', label: t('Delivered') },
    { value: 'awaiting_payment', label: t('Awaiting payment') },
    { value: 'review', label: t('Payment needs review') },
    { value: 'all', label: t('All orders') },
  ]
  const [number, setNumber] = useState('')
  const [selected, setSelected] = useState<ShopAdminOrder>()
  const form = useForm<SearchFields>({
    resolver: zodResolver(searchSchema),
    defaultValues: { order_no: '' },
  })
  const queryClient = useQueryClient()
  const list = useQuery({
    queryKey: ['shop-admin', session, 'orders', page, filter, number],
    queryFn: () => listShopAdminOrders(page, filter, number),
    gcTime: 0,
    refetchInterval: 30_000,
  })
  const selectedDetails = useQuery({
    queryKey: ['shop-admin', session, 'order', selected?.order_no],
    queryFn: () => getShopAdminOrder(selected?.order_no ?? ''),
    enabled: !!selected,
    gcTime: 0,
  })
  const columns: StaticDataTableColumn<ShopAdminOrder>[] = [
    {
      id: 'product',
      header: t('Product name'),
      cell: (order) => (
        <div className='min-w-48 space-y-1'>
          <span className='block font-medium wrap-break-word'>
            {order.product_name}
            {order.variant_label ? ` · ${order.variant_label}` : ''}
          </span>
          <span className='text-muted-foreground block font-mono text-xs wrap-anywhere'>
            {order.order_no}
          </span>
        </div>
      ),
    },
    {
      id: 'status',
      header: t('Status'),
      cell: (order) => <ShopOrderStatus order={order} />,
    },
    {
      id: 'amount',
      header: t('Amount'),
      cell: (order) => (
        <span className='tabular-nums'>
          {formatShopPrice(order.price_minor, locale)}
        </span>
      ),
    },
    {
      id: 'time',
      header: t('Payment time'),
      cell: (order) =>
        order.paid_at > 0 ? formatTimestamp(order.paid_at) : '—',
    },
    {
      id: 'action',
      header: t('Actions'),
      className: 'text-right',
      cellClassName: 'text-right',
      cell: (order) => (
        <Button variant='outline' size='sm' onClick={() => setSelected(order)}>
          {t('Details')}
        </Button>
      ),
    },
  ]

  return (
    <div className='space-y-4'>
      <form
        className='space-y-2'
        onSubmit={form.handleSubmit((input) => {
          setPage(1)
          setNumber(input.order_no)
          if (input.order_no) setFilter('all')
        })}
      >
        <FieldGroup className='grid grid-cols-[minmax(0,1fr)_auto_auto] items-end gap-x-2 gap-y-3 sm:grid-cols-[minmax(10rem,14rem)_minmax(0,18rem)_auto_auto] sm:justify-start'>
          <Field className='col-span-full min-w-0 sm:col-span-1'>
            <FieldLabel htmlFor='shop-order-filter'>
              {t('Order status')}
            </FieldLabel>
            <Select
              items={statusOptions}
              value={filter}
              onValueChange={(value) => {
                if (value === null) return
                setPage(1)
                setFilter(value)
              }}
            >
              <SelectTrigger id='shop-order-filter' className='min-h-10 w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent align='start' alignItemWithTrigger={false}>
                <SelectGroup>
                  {statusOptions.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {option.label}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
          <Field className='min-w-0'>
            <FieldLabel htmlFor='shop-admin-order-no'>
              {t('Order number')}
            </FieldLabel>
            <Input
              id='shop-admin-order-no'
              className='min-h-10'
              maxLength={40}
              aria-invalid={!!form.formState.errors.order_no}
              {...form.register('order_no')}
            />
          </Field>
          <Button type='submit' variant='outline' className='min-h-10'>
            {t('Search')}
          </Button>
          <Button
            type='button'
            variant='outline'
            className='min-h-10'
            aria-label={t('Refresh')}
            disabled={list.isFetching}
            onClick={() => void list.refetch()}
          >
            <RefreshCw aria-hidden />
          </Button>
        </FieldGroup>
        {form.formState.errors.order_no && (
          <FieldError>{t('Enter a valid order number')}</FieldError>
        )}
      </form>
      {list.isPending && <LoadingState />}
      {list.isError && <ErrorState onRetry={() => void list.refetch()} />}
      {list.data && list.data.items.length === 0 && (
        <EmptyState
          icon={ClipboardList}
          title={t('No orders match this view')}
          className='min-h-44'
          bordered
        />
      )}
      {list.data && list.data.items.length > 0 && (
        <>
          <StaticDataTable
            data={list.data.items}
            columns={columns}
            getRowKey={(order) => order.order_no}
            className='hidden overflow-x-auto rounded-lg border md:block'
          />
          <ul className='grid gap-2 md:hidden'>
            {list.data.items.map((order) => (
              <li
                key={order.order_no}
                className='bg-card min-w-0 space-y-3 rounded-lg border p-3'
              >
                <div className='flex items-start justify-between gap-2'>
                  <h3 className='min-w-0 font-medium wrap-break-word'>
                    {order.product_name}
                  </h3>
                  <span className='shrink-0 text-sm tabular-nums'>
                    {formatShopPrice(order.price_minor, locale)}
                  </span>
                </div>
                <div className='flex flex-wrap items-center justify-between gap-2'>
                  <ShopOrderStatus order={order} />
                  <Button
                    variant='outline'
                    size='sm'
                    onClick={() => setSelected(order)}
                  >
                    {t('Details')}
                  </Button>
                </div>
              </li>
            ))}
          </ul>
          <ShopPagination data={list.data} onPageChange={setPage} />
        </>
      )}
      {selected && (
        <OrderHandlingDialog
          order={selectedDetails.data ?? selected}
          loadingDetails={selectedDetails.isPending}
          onClose={() => setSelected(undefined)}
          onHandled={() => {
            setSelected(undefined)
            void queryClient.invalidateQueries({
              queryKey: ['shop-admin', session, 'orders'],
            })
            void queryClient.invalidateQueries({
              queryKey: ['shop', 'catalog'],
            })
          }}
        />
      )}
    </div>
  )
}
