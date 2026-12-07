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

import { useQuery } from '@tanstack/react-query'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { ArrowRight, ReceiptText, ShoppingBag } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { PublicLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toIntlLocale } from '@/i18n/languages'
import { getLobeIcon } from '@/lib/lobe-icon'
import { useAuthStore } from '@/stores/auth-store'

import { getShopCatalog } from './api'
import { ShopOfferDialog } from './components/offer-dialog'
import { ShopOrdersDialog } from './components/orders-dialog'
import { ShopPagination } from './components/shop-state'
import { formatShopPrice } from './lib'
import type { ShopProduct } from './types'

const categoryIcons = new Map([
  ['gemini', 'Gemini.Color'],
  ['gpt', 'OpenAI'],
])

function ProductCard(props: { product: ShopProduct; onOpen: () => void }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const variants = props.product.variants
  const prices = variants.map((item) => item.price_minor)
  const soldOut = variants.every((item) => item.sold_out)
  const price = formatShopPrice(Math.min(...prices), locale)
  let action = t('View options')
  if (props.product.orderable) action = soldOut ? t('Sold out') : t('Buy')
  return (
    <Card className='h-full gap-0 rounded-2xl py-0'>
      <CardHeader className='gap-2.5 p-5 pb-4'>
        <CardTitle className='min-w-0 text-lg leading-snug font-semibold wrap-break-word'>
          <h3>{props.product.name}</h3>
        </CardTitle>
        {!props.product.orderable && (
          <CardAction>
            <Badge variant='secondary'>{t('Preview')}</Badge>
          </CardAction>
        )}
        {props.product.description && (
          <CardDescription className='line-clamp-3 max-w-prose leading-relaxed wrap-break-word whitespace-pre-line'>
            {props.product.description}
          </CardDescription>
        )}
      </CardHeader>
      <CardContent className='border-border/80 mt-auto flex min-h-20 flex-wrap items-center justify-between gap-2.5 border-t px-5 py-3.5'>
        <div className='min-w-0'>
          <p className='text-[1.125rem] font-semibold tracking-tight tabular-nums'>
            {new Set(prices).size > 1 ? t('From {{price}}', { price }) : price}
          </p>
          {props.product.orderable && (
            <p className='text-muted-foreground mt-0.5 text-xs'>
              {t('Manual delivery')}
            </p>
          )}
        </div>
        <Button
          variant={props.product.orderable ? 'default' : 'outline'}
          disabled={props.product.orderable && soldOut}
          onClick={props.onOpen}
          className='min-h-10'
          aria-label={
            props.product.orderable && !soldOut
              ? t('Buy {{product}}', { product: props.product.name })
              : undefined
          }
        >
          {action}
          {!soldOut && <ArrowRight aria-hidden />}
        </Button>
      </CardContent>
    </Card>
  )
}

export function Shop() {
  const { t } = useTranslation()
  const search = useSearch({ from: '/shop/' })
  const navigate = useNavigate({ from: '/shop/' })
  const user = useAuthStore((state) => state.auth.user)
  const [category, setCategory] = useState<string>()
  const page = search.p ?? 1
  const catalog = useQuery({
    queryKey: ['shop', 'catalog', page],
    queryFn: () => getShopCatalog(page),
  })
  const products = (catalog.data?.products.items ?? []).filter(
    (item) => item.variants.length > 0
  )
  const offer = products.find((item) => item.id === search.product)
  const categories = [...new Set(products.map((item) => item.category))]
  const active =
    offer?.category ??
    categories.find((name) => name === category) ??
    categories[0]
  const orderDialogOpen = search.orders || !!search.order
  const openOrders = () =>
    void navigate({ search: { p: search.p, orders: true } })
  const orderLabel = user ? t('My orders') : t('Look up order')

  return (
    <PublicLayout showMainContainer={false} headerProps={{ fullWidth: true }}>
      <main className='w-full min-w-0 px-4 pt-22 pb-16 sm:px-6 sm:pt-27 lg:px-8 2xl:px-12'>
        <header className='border-border/80 mb-7 flex flex-wrap items-end justify-between gap-4 border-b pb-6 sm:mb-8'>
          <div className='min-w-0 space-y-2'>
            <h1 className='text-3xl leading-tight font-semibold tracking-tight sm:text-4xl'>
              {t('Shop')}
            </h1>
            <p className='text-muted-foreground max-w-xl text-sm leading-relaxed sm:text-base'>
              {t('Choose an item and track delivery from your order details.')}
            </p>
          </div>
          <Button variant='outline' className='min-h-10' onClick={openOrders}>
            <ReceiptText aria-hidden /> {orderLabel}
          </Button>
        </header>
        {catalog.isPending && <LoadingState />}
        {catalog.isError && (
          <ErrorState onRetry={() => void catalog.refetch()} />
        )}
        {catalog.data && (
          <div className='space-y-5'>
            {active ? (
              <Tabs
                value={active}
                onValueChange={setCategory}
                className='min-w-0 gap-5'
              >
                <div className='min-w-0 overflow-x-auto p-1'>
                  <TabsList
                    className='mx-auto flex min-h-12 w-max gap-1 rounded-xl p-1 sm:min-h-13'
                    aria-label={t('Product categories')}
                  >
                    {categories.map((name) => {
                      const icon = categoryIcons.get(name.toLowerCase())
                      return (
                        <TabsTrigger
                          key={name}
                          value={name}
                          className='data-active:border-primary/30 h-10 max-w-48 min-w-26 shrink-0 gap-2 px-4 text-base font-semibold sm:h-11 sm:min-w-32 sm:px-5'
                        >
                          {icon && (
                            <span
                              aria-hidden
                              className='grid size-5 shrink-0 place-items-center'
                            >
                              {getLobeIcon(icon)}
                            </span>
                          )}
                          <span className='truncate'>{name}</span>
                        </TabsTrigger>
                      )
                    })}
                  </TabsList>
                </div>
                <TabsContent key={active} value={active}>
                  <div className='grid grid-cols-[min(100%,30rem)] gap-4 md:grid-cols-[repeat(auto-fill,minmax(min(100%,22rem),1fr))]'>
                    {products
                      .filter((item) => item.category === active)
                      .map((product) => (
                        <ProductCard
                          key={product.id}
                          product={product}
                          onOpen={() => {
                            setCategory(product.category)
                            void navigate({
                              search: { p: search.p, product: product.id },
                            })
                          }}
                        />
                      ))}
                  </div>
                </TabsContent>
              </Tabs>
            ) : (
              <EmptyState
                icon={ShoppingBag}
                title={t('No items are on sale yet')}
                bordered
              />
            )}
            <ShopPagination
              data={catalog.data.products}
              onPageChange={(p) => void navigate({ search: { p } })}
            />
          </div>
        )}
      </main>
      {offer && catalog.data && (
        <ShopOfferDialog
          key={`${offer.id}:${user?.id ?? 'guest'}`}
          product={offer}
          methods={catalog.data.payment_methods}
          redirectTo={`/shop?product=${offer.id}${search.p ? `&p=${search.p}` : ''}`}
          onClose={() =>
            void navigate({ search: { p: search.p }, replace: true })
          }
        />
      )}
      {orderDialogOpen && (
        <ShopOrdersDialog
          key={search.order ?? 'orders'}
          number={search.order}
          onClose={() =>
            void navigate({ search: { p: search.p }, replace: true })
          }
        />
      )}
    </PublicLayout>
  )
}
