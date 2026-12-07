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

import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

import { ShopAdminOrders } from './admin/orders'
import { ShopAdminProducts } from './admin/products'

export function ShopAdmin() {
  const { t } = useTranslation()
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Shop Management')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <Tabs defaultValue='orders' className='gap-4'>
          <TabsList className='min-h-10'>
            <TabsTrigger value='orders' className='px-4'>
              {t('Orders')}
            </TabsTrigger>
            <TabsTrigger value='products' className='px-4'>
              {t('Products')}
            </TabsTrigger>
          </TabsList>
          <TabsContent value='orders'>
            <ShopAdminOrders />
          </TabsContent>
          <TabsContent value='products'>
            <ShopAdminProducts />
          </TabsContent>
        </Tabs>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
