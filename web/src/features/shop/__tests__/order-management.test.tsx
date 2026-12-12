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
import { expect, test, vi } from 'vitest'

import { api } from '@/lib/http-client'

import { ShopAdminOrders } from '../admin/orders'
import type { ShopAdminOrder } from '../types'

async function openOrders(
  productType: 'openai' | 'gemini',
  detail: Partial<ShopAdminOrder> = {}
) {
  const order: ShopAdminOrder = {
    order_no: 'SHOPABCDEFGHIJKLMNOPQRSTUVWXYZ',
    product_name: productType === 'openai' ? 'GPT Plus' : 'Gemini account',
    product_type: productType,
    variant_label: productType === 'openai' ? 'Japan' : '',
    delivery_method: 'manual',
    price_minor: 15800,
    payment_method: 'alipay',
    payment_status: 'paid',
    fulfillment_status: 'awaiting_work',
    contact_email: 'buyer@example.test',
    user_id: 1,
    created_at: 1,
    expires_at: 1201,
    paid_at: 2,
    delivered_at: 0,
  }
  const detailPath = `/api/shop/admin/orders/${order.order_no}`
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: {
      success: true,
      data:
        url === detailPath
          ? { ...order, ...detail }
          : { items: [order], total: 1, page: 1, page_size: 20 },
    },
  }))
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true } })
  const user = userEvent.setup()
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <ShopAdminOrders />
    </QueryClientProvider>
  )
  const table = within(await screen.findByRole('table'))
  return { user, table, post, detailPath, order }
}

test('marks a paid OpenAI order as activated directly from its row', async () => {
  const { user, table, post, detailPath } = await openOrders('openai')
  await user.click(table.getByRole('button', { name: 'Mark as activated' }))

  await waitFor(() => {
    expect(post).toHaveBeenCalledWith(detailPath, {
      action: 'deliver',
      note: '',
    })
  })
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
})

test('uploads multiline Gemini delivery instructions from a dialog', async () => {
  const { user, table, post, detailPath } = await openOrders('gemini')
  await user.click(table.getByRole('button', { name: 'Upload' }))
  const dialog = within(await screen.findByRole('dialog', { name: 'Upload' }))
  const upload = dialog.getByRole('button', { name: 'Upload' })
  await user.click(upload)
  expect(await dialog.findByText('Enter delivery instructions')).toBeVisible()
  expect(post).not.toHaveBeenCalled()

  const field = dialog.getByRole('textbox', { name: 'Delivery instructions' })
  await user.type(field, 'Your activation invitation is ready.')
  await user.keyboard('{Enter}Open the invitation to accept it.')
  await user.click(upload)
  await waitFor(() => {
    expect(post).toHaveBeenCalledWith(detailPath, {
      action: 'deliver',
      note: 'Your activation invitation is ready.\nOpen the invitation to accept it.',
    })
  })
})

test('omits private OpenAI order data from the rendered details', async () => {
  const fixture = 'private fixture value'
  const { user, table, order } = await openOrders('openai', {
    buyer_data: { session: fixture },
  })
  await user.click(table.getByRole('button', { name: 'Details' }))
  const dialog = within(
    await screen.findByRole('dialog', { name: order.product_name })
  )
  expect(
    await dialog.findByRole('button', { name: 'Copy Session' })
  ).toBeVisible()
  expect(dialog.queryByDisplayValue(fixture)).not.toBeInTheDocument()
  expect(dialog.queryByText(fixture)).not.toBeInTheDocument()
})
