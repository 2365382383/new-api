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

import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { useAuthStore } from '@/stores/auth-store'

import { listShopAdminProducts } from '../api'
import { ShopPagination } from '../components/shop-state'
import { formatShopPrice } from '../lib'
import type { ShopProduct } from '../types'
import { ShopProductEditor } from './product-editor'

export function ShopAdminProducts() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [page, setPage] = useState(1)
  const [edit, setEdit] = useState<ShopProduct | 'new'>()
  const session = useAuthStore((state) => state.auth.session?.sid)
  const queryClient = useQueryClient()
  const list = useQuery({
    queryKey: ['shop-admin', session, 'products', page],
    queryFn: () => listShopAdminProducts(page),
    gcTime: 0,
  })
  const columns: StaticDataTableColumn<ShopProduct>[] = [
    {
      id: 'name',
      header: t('Product name'),
      cell: (item) => (
        <div className='min-w-36 space-y-1'>
          <span className='block font-medium wrap-break-word'>{item.name}</span>
          <span className='text-muted-foreground text-xs'>
            {item.category} ·{' '}
            {item.orderable ? t('Manual delivery') : t('Preview')}
          </span>
        </div>
      ),
    },
    {
      id: 'price',
      header: t('Price (CNY)'),
      cell: (item) => {
        const prices = item.variants.map((variant) => variant.price_minor)
        const price = formatShopPrice(Math.min(...prices), locale)
        return new Set(prices).size > 1 ? t('From {{price}}', { price }) : price
      },
    },
    {
      id: 'listed',
      header: t('Status'),
      cell: (item) => (
        <Badge variant={item.listed ? 'default' : 'outline'}>
          {item.listed ? t('Listed') : t('Unlisted')}
        </Badge>
      ),
    },
    {
      id: 'action',
      header: t('Actions'),
      className: 'text-right',
      cellClassName: 'text-right',
      cell: (item) => (
        <Button
          variant='outline'
          size='sm'
          onClick={() => setEdit(item)}
          aria-label={t('Edit {{product}}', { product: item.name })}
        >
          {t('Edit')}
        </Button>
      ),
    },
  ]

  return (
    <div className='space-y-4'>
      <div className='flex justify-end'>
        <Button className='min-h-10' onClick={() => setEdit('new')}>
          <Plus aria-hidden /> {t('Add product')}
        </Button>
      </div>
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
              <EmptyState title={t('No products yet')} className='min-h-40' />
            }
          />
          <ShopPagination data={list.data} onPageChange={setPage} />
        </>
      )}
      {edit && (
        <ShopProductEditor
          product={edit === 'new' ? undefined : edit}
          onClose={() => setEdit(undefined)}
          onSaved={() => {
            setEdit(undefined)
            void queryClient.invalidateQueries({
              queryKey: ['shop-admin', session, 'products'],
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
