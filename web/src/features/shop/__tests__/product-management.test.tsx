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
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/http-client'

import { ShopAdmin } from '../admin'

const product = {
  id: 4,
  name: 'GPT Plus',
  product_type: 'openai',
  delivery_method: 'manual',
  description: '',
  listed: true,
  variants: [
    { id: 8, label: 'Japan', price_minor: 15800, stock: null, enabled: true },
  ],
}

async function openProducts() {
  const user = userEvent.setup()
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <ShopAdmin />
    </QueryClientProvider>
  )
  await user.click(screen.getByRole('tab', { name: /products/i }))
  return user
}

afterEach(() => {
  vi.restoreAllMocks()
})

test('product tools start with all types and filter the list by the selected type', async () => {
  const get = vi.spyOn(api, 'get').mockImplementation(async (url, config) => {
    const params = config?.params as { product_type?: string } | undefined
    const items =
      url === '/api/shop/admin/products' && params?.product_type !== 'gemini'
        ? [product]
        : []
    return {
      data: {
        success: true,
        data: { items, total: items.length, page: 1, page_size: 15 },
      },
    }
  })
  const user = await openProducts()
  const filter = screen.getByRole('combobox', { name: 'Product type' })
  expect(filter).toHaveTextContent('All product types')
  expect(screen.getByRole('button', { name: 'Add shop product' })).toBeVisible()
  expect(await screen.findByText('GPT Plus')).toBeVisible()

  await user.click(filter)
  const options = within(await screen.findByRole('listbox'))
  expect(
    options.getByRole('option', { name: 'All product types' })
  ).toHaveAttribute('aria-selected', 'true')
  await user.click(options.getByRole('option', { name: 'Gemini' }))
  expect(await screen.findByText('No matching results')).toBeVisible()
  expect(get).toHaveBeenCalledWith('/api/shop/admin/products', {
    params: { p: 1, page_size: 15, product_type: 'gemini' },
  })
  expect(screen.queryByText('GPT Plus')).not.toBeInTheDocument()
})

test('a switch in the first column updates listing status independently', async () => {
  let listed = true
  vi.spyOn(api, 'get').mockImplementation(async () => ({
    data: {
      success: true,
      data: {
        items: [{ ...product, listed }],
        total: 1,
        page: 1,
        page_size: 15,
      },
    },
  }))
  const patch = vi.spyOn(api, 'patch').mockImplementation(async () => {
    listed = false
    return { data: { success: true } }
  })
  const user = await openProducts()
  const table = await screen.findByRole('table')
  expect(within(table).getAllByRole('columnheader')[0]).toHaveTextContent(
    'Status'
  )
  const toggle = within(table).getByRole('switch', { name: 'List GPT Plus' })
  expect(toggle).toBeChecked()
  toggle.focus()
  await user.keyboard(' ')
  await waitFor(() => expect(toggle).not.toBeChecked())
  expect(patch).toHaveBeenCalledWith('/api/shop/admin/products/4', {
    listed: false,
  })
})

test('new products default to OpenAI and show regional pricing independently of manual delivery', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: { items: [], total: 0, page: 1, page_size: 15 },
    },
  })
  const user = await openProducts()
  await user.click(screen.getByRole('button', { name: 'Add shop product' }))
  const editor = within(
    await screen.findByRole('dialog', { name: 'Add shop product' })
  )
  const productType = editor.getByRole('combobox', { name: 'Product type' })
  const method = editor.getByRole('combobox', { name: 'Delivery method' })
  expect(productType).toHaveTextContent('OpenAI')
  expect(method).toHaveTextContent('Manual delivery')
  await user.click(method)
  const methods = within(await screen.findByRole('listbox'))
  expect(methods.getAllByRole('option')).toHaveLength(1)
  await user.keyboard('{Escape}')

  const addRegion = editor.getByRole('button', { name: 'Add region' })
  await user.click(addRegion)
  const second = editor.getByRole('group', { name: 'Region 2' })
  const remove = within(second).getByRole('button', { name: 'Remove' })
  await user.click(remove)
  expect(editor.getAllByRole('textbox', { name: 'Region' })).toHaveLength(1)
  expect(
    editor.queryByText('Leave empty for on-demand delivery.')
  ).not.toBeInTheDocument()

  await user.click(productType)
  await user.click(await screen.findByRole('option', { name: 'Gemini' }))
  expect(editor.getByRole('textbox', { name: 'Price (CNY)' })).toBeVisible()
  expect(addRegion).not.toBeInTheDocument()
  expect(method).toHaveTextContent('Manual delivery')
})
