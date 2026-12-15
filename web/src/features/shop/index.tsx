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
import { ReceiptText, ShoppingBag } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { PublicLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Card,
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
import { ShopContactInfo } from './components/shop-contact-info'
import { ShopPagination } from './components/shop-state'
import { shopDeliveryMethods, shopProductTypes } from './constants'
import { formatShopPrice } from './lib'
import type { ShopProduct, ShopProductType } from './types'

function ProductCard(props: { product: ShopProduct; onOpen: () => void }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const variants = props.product.variants
  const prices = variants.map((item) => item.price_minor)
  const soldOut = variants.every((item) => item.sold_out)
  const price = formatShopPrice(Math.min(...prices), locale)
  const canBuy = !soldOut
  return (
    <Card className='h-full gap-0 rounded-2xl py-0'>
      <CardHeader className='gap-2.5 p-5 pb-4'>
        <CardTitle className='min-w-0 text-lg leading-snug font-semibold wrap-break-word'>
          <h3>{props.product.name}</h3>
        </CardTitle>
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
          <p className='text-muted-foreground mt-0.5 text-xs'>
            {t(shopDeliveryMethods[props.product.delivery_method])}
          </p>
        </div>
        <Button
          variant='outline'
          disabled={!canBuy}
          onClick={props.onOpen}
          className='max-sm:min-h-10'
          aria-label={
            canBuy
              ? t('Buy {{product}}', { product: props.product.name })
              : undefined
          }
        >
          {canBuy ? t('Buy') : t('Sold out')}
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
  const [productType, setProductType] = useState<ShopProductType>()
  const page = search.p ?? 1
  const catalog = useQuery({
    queryKey: ['shop', 'catalog', page],
    queryFn: () => getShopCatalog(page),
  })
  const products = (catalog.data?.products.items ?? []).filter(
    (item) => item.variants.length > 0
  )
  const offer = products.find((item) => item.id === search.product)
  const availableTypes = [...new Set(products.map((item) => item.product_type))]
  const active =
    offer?.product_type ??
    availableTypes.find((type) => type === productType) ??
    availableTypes[0]
  const orderNumber = search.guest_order ?? search.order
  const orderDialogOpen = search.orders || !!orderNumber
  const openOrders = () =>
    void navigate({ search: { p: search.p, orders: true } })
  const closeDialog = () =>
    void navigate({ search: { p: search.p }, replace: true })
  const orderLabel = user ? t('My orders') : t('Look up order')

  return (
    <PublicLayout showMainContainer={false} headerProps={{ fullWidth: true }}>
      <main className='w-full min-w-0 px-4 pt-22 pb-16 sm:px-6 sm:pt-27 lg:px-8 2xl:px-12'>
        <header className='border-border/80 mb-5 grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3 border-b pb-4 sm:mb-6 lg:grid-cols-[auto_minmax(0,1fr)_auto] lg:gap-x-4'>
          <h1 className='min-w-0 text-2xl leading-tight font-semibold tracking-tight sm:text-3xl'>
            {t('Coder Api Shop')}
          </h1>
          <div className='col-span-full row-start-2 min-w-0 lg:col-span-1 lg:col-start-2 lg:row-start-1'>
            <ShopContactInfo />
          </div>
          <Button
            variant='outline'
            className='col-start-2 row-start-1 min-h-10 lg:col-start-3'
            onClick={openOrders}
          >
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
                onValueChange={setProductType}
                className='min-w-0 gap-5'
              >
                <div className='grid min-w-0 grid-cols-1 gap-1 lg:grid-cols-[minmax(0,1fr)_fit-content(50%)_minmax(0,1fr)] lg:items-center lg:gap-x-4'>
                  <div className='min-w-0 overflow-x-auto p-1 lg:col-start-2 lg:row-start-1'>
                    <TabsList
                      className='mx-auto flex min-h-12 w-max gap-1 rounded-xl p-1 sm:min-h-13'
                      aria-label={t('Product type')}
                    >
                      {availableTypes.map((type) => {
                        const config = shopProductTypes[type]
                        return (
                          <TabsTrigger
                            key={type}
                            value={type}
                            className='data-active:border-primary/30 h-10 max-w-48 min-w-26 shrink-0 gap-2 px-4 text-base font-semibold sm:h-11 sm:min-w-32 sm:px-5'
                          >
                            <span
                              aria-hidden
                              className='grid size-5 shrink-0 place-items-center'
                            >
                              {getLobeIcon(config.icon)}
                            </span>
                            <span className='truncate'>
                              {t(config.labelKey)}
                            </span>
                          </TabsTrigger>
                        )
                      })}
                    </TabsList>
                  </div>
                  <Alert
                    role='note'
                    className='border-primary/20 bg-primary/5 w-fit max-w-full min-w-0 gap-0.5 justify-self-end px-3 py-1.5 text-end lg:col-start-3 lg:row-start-1'
                  >
                    <h2 className='text-sm leading-snug font-semibold wrap-anywhere'>
                      {t('Here for the long run, backed by a warranty')}
                    </h2>
                    <AlertDescription className='text-xs leading-snug wrap-anywhere'>
                      {t(
                        'Shop with confidence knowing we will be here to help after your purchase.'
                      )}
                    </AlertDescription>
                  </Alert>
                </div>
                <TabsContent key={active} value={active}>
                  <div className='grid grid-cols-[min(100%,30rem)] gap-4 md:auto-rows-[minmax(12.75rem,1fr)] md:grid-cols-[repeat(auto-fill,minmax(min(100%,26.5rem),1fr))]'>
                    {products
                      .filter((item) => item.product_type === active)
                      .map((product) => (
                        <ProductCard
                          key={product.id}
                          product={product}
                          onOpen={() => {
                            setProductType(product.product_type)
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
          initialRegionId={search.region}
          redirectTo={`/shop?product=${offer.id}${search.p ? `&p=${search.p}` : ''}`}
          onClose={closeDialog}
        />
      )}
      {orderDialogOpen && (
        <ShopOrdersDialog
          key={orderNumber ?? 'orders'}
          number={orderNumber}
          guest={!!search.guest_order}
          onClose={closeDialog}
        />
      )}
    </PublicLayout>
  )
}
