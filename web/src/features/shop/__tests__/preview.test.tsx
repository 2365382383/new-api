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
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { ShopOfferDialog } from '../components/offer-dialog'
import type { ShopProduct } from '../types'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (message: string) => message,
    i18n: { resolvedLanguage: 'en' },
  }),
}))

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({ status: {} }),
}))

afterEach(cleanup)

test('a subscription preview shows the chosen price with checkout unavailable', async () => {
  const product: ShopProduct = {
    id: 4,
    name: 'GPT Plus',
    description: 'Choose a specification.',
    category: 'GPT',
    listed: true,
    kind: 'subscription_preview',
    orderable: false,
    variants: [
      {
        id: 7,
        label: 'Option A',
        price_minor: 13800,
        enabled: true,
        stock: null,
        sold_out: false,
      },
      {
        id: 8,
        label: 'Option B',
        price_minor: 15850,
        enabled: true,
        stock: null,
        sold_out: false,
      },
    ],
  }

  const client = new QueryClient()
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={client}>
      <ShopOfferDialog
        product={product}
        methods={[{ type: 'alipay', name: 'Alipay' }]}
        redirectTo='/shop?product=4'
        onClose={vi.fn()}
      />
    </QueryClientProvider>
  )
  const dialog = within(screen.getByRole('dialog', { name: 'GPT Plus' }))
  const summary = within(dialog.getByRole('group', { name: 'Order summary' }))
  expect(summary.getByText(/138\.00/)).toBeVisible()
  const option = dialog.getByRole('radio', { name: 'Option B' })
  await user.click(option)
  expect(option).toBeChecked()
  expect(summary.getByText(/158\.50/)).toBeVisible()
  expect(
    dialog.getByText('This item is a preview and is not open for purchase yet.')
  ).toBeVisible()
  expect(
    dialog.queryByRole('button', { name: 'Create order' })
  ).not.toBeInTheDocument()
})
