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

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { toIntlLocale } from '@/i18n/languages'
import { useAuthStore } from '@/stores/auth-store'

import { listShopAdminProducts, setShopAdminProductListing } from '../api'
import { ShopPagination } from '../components/shop-state'
import {
  shopDeliveryMethods,
  shopProductTypeOptions,
  shopProductTypes,
} from '../constants'
import { formatShopPrice } from '../lib'
import type { ShopPage, ShopProduct, ShopProductType } from '../types'

export function ShopProductActions(props: {
  filter: ShopProductType | ''
  onFilter: (filter: ShopProductType | '') => void
  onAdd: () => void
}) {
  const { t } = useTranslation()
  const options = [
    { value: '' as const, label: t('All product types') },
    ...shopProductTypeOptions.map((value) => ({
      value,
      label: t(shopProductTypes[value].labelKey),
    })),
  ]
  return (
    <div className='ml-auto flex items-center gap-2'>
      <Select
        items={options}
        value={props.filter}
        onValueChange={(value) => {
          if (value !== null) props.onFilter(value)
        }}
      >
        <SelectTrigger aria-label={t('Product type')}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent align='start' alignItemWithTrigger={false}>
          <SelectGroup>
            {options.map((option) => (
              <SelectItem key={option.value} value={option.value}>
                {option.label}
              </SelectItem>
            ))}
          </SelectGroup>
        </SelectContent>
      </Select>
      <Button onClick={props.onAdd}>
        <Plus data-icon='inline-start' aria-hidden /> {t('Add shop product')}
      </Button>
    </div>
  )
}

export function ShopAdminProducts(props: {
  filter: ShopProductType | ''
  onEdit: (product: ShopProduct) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [page, setPage] = useState(1)
  const session = useAuthStore((state) => state.auth.session?.sid)
  const queryClient = useQueryClient()
  const productsKey = ['shop-admin', session, 'products']
  const list = useQuery({
    queryKey: [...productsKey, props.filter, page],
    queryFn: () => listShopAdminProducts(page, props.filter),
    gcTime: 0,
  })
  const publication = useMutation({
    mutationFn: (input: { id: number; listed: boolean }) =>
      setShopAdminProductListing(input.id, input.listed),
    onSuccess: (_data, input) => {
      if (session !== useAuthStore.getState().auth.session?.sid) return
      queryClient.setQueriesData<ShopPage<ShopProduct>>(
        { queryKey: productsKey },
        (data) =>
          data && {
            ...data,
            items: data.items.map((product) =>
              product.id === input.id
                ? { ...product, listed: input.listed }
                : product
            ),
          }
      )
      toast.success(input.listed ? t('Listed') : t('Unlisted'))
      void queryClient.invalidateQueries({ queryKey: productsKey })
      void queryClient.invalidateQueries({ queryKey: ['shop', 'catalog'] })
    },
  })
  const columns: StaticDataTableColumn<ShopProduct>[] = [
    {
      id: 'listed',
      header: t('Status'),
      className: 'w-20',
      cellClassName: 'py-3',
      cell: (item) => (
        <Switch
          aria-label={t('List {{product}}', { product: item.name })}
          checked={item.listed}
          disabled={publication.isPending}
          onCheckedChange={(listed) =>
            publication.mutate({ id: item.id, listed })
          }
        />
      ),
    },
    {
      id: 'name',
      header: t('Product name'),
      cell: (item) => (
        <span className='block min-w-32 font-medium wrap-anywhere whitespace-normal'>
          {item.name}
        </span>
      ),
    },
    {
      id: 'product_type',
      header: t('Product type'),
      cell: (item) => t(shopProductTypes[item.product_type].labelKey),
    },
    {
      id: 'price',
      header: t('Price (CNY)'),
      cell: (item) => {
        const prices = item.variants.map((variant) => variant.price_minor)
        if (prices.length === 0) return '—'
        const price = formatShopPrice(Math.min(...prices), locale)
        return new Set(prices).size > 1 ? t('From {{price}}', { price }) : price
      },
    },
    {
      id: 'delivery_method',
      header: t('Delivery method'),
      cell: (item) => t(shopDeliveryMethods[item.delivery_method]),
    },
    {
      id: 'action',
      header: t('Actions'),
      className: 'text-right',
      cellClassName: 'text-right',
      cell: (item) => (
        <Button
          variant='ghost'
          size='sm'
          onClick={() => props.onEdit(item)}
          aria-label={t('Edit {{product}}', { product: item.name })}
        >
          <Pencil data-icon='inline-start' aria-hidden /> {t('Edit')}
        </Button>
      ),
    },
  ]

  return (
    <div className='flex flex-col gap-4'>
      {list.isPending && <LoadingState />}
      {list.isError && <ErrorState onRetry={() => void list.refetch()} />}
      {list.data && (
        <>
          <StaticDataTable
            data={list.data.items}
            columns={columns}
            getRowKey={(item) => item.id}
            className='overflow-x-auto rounded-lg border'
            emptyContent={
              <EmptyState
                title={
                  props.filter ? t('No matching results') : t('No products yet')
                }
                className='min-h-40'
              />
            }
          />
          <ShopPagination data={list.data} onPageChange={setPage} />
        </>
      )}
    </div>
  )
}
