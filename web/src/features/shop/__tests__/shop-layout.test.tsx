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

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen, within } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { Shop } from '..'
import { shopSearchSchema } from '../lib'
import type { ShopCatalog } from '../types'

const catalog: ShopCatalog = {
  products: {
    page: 1,
    page_size: 60,
    total: 1,
    items: [
      {
        id: 1,
        name: 'GPT Plus',
        description: '',
        product_type: 'openai',
        delivery_method: 'manual',
        listed: true,
        variants: [
          {
            id: 1,
            label: 'Japan',
            price_minor: 14700,
            stock: null,
            enabled: true,
            sold_out: false,
          },
        ],
      },
    ],
  },
  payment_methods: [],
}

const client = new QueryClient({
  defaultOptions: { queries: { staleTime: Infinity } },
})

afterEach(() => {
  cleanup()
  client.clear()
})

async function openShop() {
  client.setQueryData(STATUS_QUERY_KEY, { system_name: 'Coder API' })
  client.setQueryData(['notice'], { success: true, data: '' })
  client.setQueryData(['shop', 'catalog', 1], catalog)

  const root = createRootRoute()
  const shop = createRoute({ getParentRoute: () => root, path: 'shop' })
  const index = createRoute({
    getParentRoute: () => shop,
    path: '/',
    validateSearch: shopSearchSchema,
    component: Shop,
  })
  const router = createRouter({
    routeTree: root.addChildren([shop.addChildren([index])]),
    history: createMemoryHistory({ initialEntries: ['/shop'] }),
  })
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByRole('heading', { name: 'Coder Api Shop' })
}

test('the shop warranty notice sits to the right of the desktop categories and precedes the products', async () => {
  await openShop()
  const shop = within(screen.getByRole('main'))
  const categories = shop.getByRole('tablist', { name: 'Product type' })
  const notice = shop.getByRole('note')
  const title = within(notice).getByRole('heading', {
    name: 'Here for the long run, backed by a warranty',
    level: 2,
  })
  const details = within(notice).getByText(
    'Shop with confidence knowing we will be here to help after your purchase.'
  )
  const product = shop.getByRole('heading', { name: 'GPT Plus' })

  expect(notice).toHaveClass(
    'justify-self-end',
    'lg:col-start-3',
    'lg:row-start-1'
  )
  expect(categories.parentElement).toHaveClass(
    'lg:col-start-2',
    'lg:row-start-1'
  )
  expect(title).toBeVisible()
  expect(details).toBeVisible()
  expect(
    categories.compareDocumentPosition(notice) &
      Node.DOCUMENT_POSITION_FOLLOWING
  ).toBeTruthy()
  expect(
    notice.compareDocumentPosition(product) & Node.DOCUMENT_POSITION_FOLLOWING
  ).toBeTruthy()
})

test('the desktop and mobile navigation put Shop between Home and Console', async () => {
  await openShop()
  const menus = screen.getAllByRole('navigation')
  expect(menus).toHaveLength(2)
  for (const menu of menus) {
    const links = within(menu).getAllByRole('link', {
      name: /^(Home|Shop|Console)$/,
    })
    expect(links.map((link) => link.getAttribute('href'))).toEqual([
      '/',
      '/shop',
      '/dashboard',
    ])
  }
})
