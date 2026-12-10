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

import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

import { ShopAdminOrders } from './admin/orders'
import { ShopProductEditor } from './admin/product-editor'
import { ShopAdminProducts, ShopProductActions } from './admin/products'
import type { ShopProduct, ShopProductType } from './types'

export function ShopAdmin() {
  const { t } = useTranslation()
  const [tab, setTab] = useState('orders')
  const [filter, setFilter] = useState<ShopProductType | ''>('')
  const [editor, setEditor] = useState<ShopProduct | 'new'>()

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Shop Management')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <Tabs value={tab} onValueChange={setTab} className='gap-4'>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <TabsList>
              <TabsTrigger value='orders' className='px-3'>
                {t('Orders')}
              </TabsTrigger>
              <TabsTrigger value='products' className='px-3'>
                {t('Shop products')}
              </TabsTrigger>
            </TabsList>
            {tab === 'products' && (
              <ShopProductActions
                filter={filter}
                onFilter={setFilter}
                onAdd={() => setEditor('new')}
              />
            )}
          </div>
          <TabsContent value='orders'>
            <ShopAdminOrders />
          </TabsContent>
          <TabsContent value='products'>
            <ShopAdminProducts
              key={filter}
              filter={filter}
              onEdit={setEditor}
            />
          </TabsContent>
        </Tabs>
        {editor && (
          <ShopProductEditor
            product={editor === 'new' ? undefined : editor}
            onClose={() => setEditor(undefined)}
          />
        )}
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
