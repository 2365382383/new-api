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
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/http-client'
import { useAuthStore } from '@/stores/auth-store'

import { ShopCheckoutOrderCreated } from '../components/checkout-order-created'
import { ShopOfferDialog } from '../components/offer-dialog'
import { ShopPayButton } from '../components/pay-button'
import type { ShopOrder, ShopProduct } from '../types'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (message: string) => message,
    i18n: { resolvedLanguage: 'en' },
  }),
}))

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({ status: {} }),
}))

const product: ShopProduct = {
  id: 4,
  name: 'GPT Plus',
  description: 'Manual delivery.',
  product_type: 'openai',
  delivery_method: 'manual',
  listed: true,
  variants: [
    {
      id: 7,
      label: 'United States',
      price_minor: 13800,
      enabled: true,
      stock: null,
      sold_out: false,
    },
    {
      id: 8,
      label: 'Japan',
      price_minor: 15850,
      enabled: true,
      stock: null,
      sold_out: false,
    },
    {
      id: 9,
      label: 'Sold-out region',
      price_minor: 12800,
      enabled: true,
      stock: 0,
      sold_out: true,
    },
  ],
}

function renderPlan(plan: ShopProduct = product, initialRegionId?: number) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ShopOfferDialog
        product={plan}
        methods={[{ type: 'alipay', name: 'Alipay' }]}
        redirectTo='/shop?product=4'
        initialRegionId={initialRegionId}
        onClose={vi.fn()}
      />
    </QueryClientProvider>
  )
  return within(screen.getByRole('dialog', { name: plan.name }))
}

async function renderCheckoutForm(user: ReturnType<typeof userEvent.setup>) {
  const dialog = renderPlan(product, 8)
  await user.click(dialog.getByRole('button', { name: 'Confirm and continue' }))
  return dialog
}

beforeEach(() => {
  window.localStorage.clear()
  useAuthStore.getState().auth.setUser({ id: 1, username: 'buyer', role: 1 })
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  useAuthStore.getState().auth.reset('idle')
  window.localStorage.clear()
})

test('confirming the OpenAI purchase notice without opting out opens the form for this checkout', async () => {
  const user = userEvent.setup()
  const dialog = renderPlan(product, 8)
  expect(dialog.getByRole('heading', { name: 'Before you buy' })).toBeVisible()
  const tutorial = dialog.getByRole('link', {
    name: 'View the API relay tutorial',
  })
  expect(tutorial).toHaveAttribute('href', 'https://coderapi.vip/docs')
  expect(tutorial).toHaveAttribute('target', '_blank')
  expect(
    dialog.getByRole('checkbox', { name: "Don't show again" })
  ).not.toBeChecked()
  expect(
    dialog.queryByRole('textbox', { name: 'ChatGPT complete Session' })
  ).not.toBeInTheDocument()
  expect(
    dialog.queryByRole('button', { name: 'Create order' })
  ).not.toBeInTheDocument()

  await user.click(dialog.getByRole('button', { name: 'Confirm and continue' }))
  const session = dialog.getByRole('textbox', {
    name: 'ChatGPT complete Session',
  })
  expect(session).toHaveAccessibleDescription(
    'Paste the complete JSON returned by chatgpt.com/api/auth/session.'
  )
  expect(dialog.getByText('0 / 100000')).toBeVisible()
  expect(dialog.getByRole('heading', { name: 'Contact details' })).toHaveFocus()

  cleanup()
  const nextCheckout = renderPlan(product, 8)
  expect(
    nextCheckout.getByRole('heading', { name: 'Before you buy' })
  ).toBeVisible()
})

test('opting out is remembered by the browser only after confirming the purchase notice', async () => {
  const user = userEvent.setup()
  const first = renderPlan(product, 8)
  await user.click(first.getByRole('checkbox', { name: "Don't show again" }))
  cleanup()

  const second = renderPlan(product, 8)
  const remember = second.getByRole('checkbox', { name: "Don't show again" })
  expect(remember).not.toBeChecked()
  remember.focus()
  await user.keyboard(' ')
  expect(remember).toBeChecked()
  await user.click(second.getByRole('button', { name: 'Confirm and continue' }))
  cleanup()

  const later = renderPlan(product, 8)
  expect(
    later.queryByRole('heading', { name: 'Before you buy' })
  ).not.toBeInTheDocument()
  expect(
    later.getByRole('textbox', { name: 'ChatGPT complete Session' })
  ).toBeVisible()
})

test('Gemini checkout opens the contact form without a purchase notice', () => {
  const dialog = renderPlan({
    ...product,
    name: 'Gemini Standard',
    product_type: 'gemini',
    variants: [{ ...product.variants[0], label: '' }],
  })
  expect(
    dialog.getByRole('textbox', { name: 'Notification email' })
  ).toBeVisible()
  expect(
    dialog.queryByRole('heading', { name: 'Before you buy' })
  ).not.toBeInTheDocument()
})

test('the first available region is selected by default and changing regions preserves the notification email', async () => {
  const user = userEvent.setup()
  const dialog = renderPlan()
  const summary = within(dialog.getByRole('group', { name: 'Order summary' }))
  const next = () =>
    dialog.getByRole('button', { name: 'Continue to contact details' })
  expect(summary.getByText('One month')).toBeVisible()
  expect(summary.getByText('United States')).toBeVisible()
  expect(summary.getByText(/138\.00/)).toBeVisible()
  expect(dialog.getByRole('radio', { name: 'United States' })).toHaveAttribute(
    'aria-checked',
    'true'
  )
  expect(next()).toBeEnabled()
  expect(
    dialog.getByRole('radio', { name: 'Sold-out region' })
  ).toHaveAttribute('aria-disabled', 'true')

  await user.click(next())
  await user.click(dialog.getByRole('button', { name: 'Confirm and continue' }))
  await user.type(
    dialog.getByRole('textbox', { name: 'Notification email' }),
    'buyer@example.test'
  )
  await user.click(dialog.getByRole('button', { name: 'Change region' }))
  await user.click(dialog.getByRole('radio', { name: 'Japan' }))
  expect(summary.getByText(/158\.50/)).toBeVisible()
  await user.click(next())
  expect(
    dialog.getByRole('textbox', { name: 'Notification email' })
  ).toHaveValue('buyer@example.test')
})

test('checkout with a valid email creates an order for the resumed region and offers payment', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: {
        order_no: 'SHOPAAAAAAAAAAAAAAAAAAAAAAAAAA',
        product_name: 'GPT Plus',
        variant_label: 'Japan',
        price_minor: 15850,
        payment_status: 'awaiting_payment',
        fulfillment_status: 'awaiting_payment',
        expires_at: Math.floor(Date.now() / 1000) + 1800,
      },
    },
  })
  const user = userEvent.setup()
  const dialog = await renderCheckoutForm(user)
  const email = dialog.getByRole('textbox', { name: 'Notification email' })
  const submit = dialog.getByRole('button', { name: 'Create order' })
  expect(dialog.queryByRole('checkbox')).not.toBeInTheDocument()
  await user.type(email, 'not-an-address')
  await user.click(submit)
  expect(dialog.getByText('Enter a valid email address')).toBeVisible()
  expect(post).not.toHaveBeenCalled()

  await user.clear(email)
  await user.type(email, 'buyer@example.test')
  const session =
    ' \n{"accessToken":"buyer-session","user":{"email":"buyer@example.test"},"extra":{"keep":true}}\n '
  fireEvent.change(
    dialog.getByRole('textbox', { name: 'ChatGPT complete Session' }),
    {
      target: { value: session },
    }
  )
  await user.click(submit)
  const created = await screen.findByRole('dialog', { name: 'Order created' })
  expect(post).toHaveBeenCalledWith(
    '/api/shop/orders',
    expect.objectContaining({
      product_id: 4,
      variant_id: 8,
      expected_region: 'Japan',
      expected_minor: 15850,
      contact_email: 'buyer@example.test',
      payment_method: 'alipay',
      buyer_input: { session },
    }),
    undefined
  )
  expect(
    within(created).getByRole('button', { name: 'Go to payment' })
  ).toBeEnabled()
  expect(within(created).getByText('Japan')).toBeVisible()
})

test('going to payment posts to the gateway in a separate tab', async () => {
  const order = 'SHOPAAAAAAAAAAAAAAAAAAAAAAAAAA'
  const gateway = 'https://checkout.example.test/submit.php'
  const tab = {
    document: document.implementation.createHTMLDocument(),
    opener: window,
    closed: false,
    close: vi.fn(),
  }
  const open = vi
    .spyOn(window, 'open')
    .mockReturnValue(tab as unknown as Window)
  const submit = vi
    .spyOn(HTMLFormElement.prototype, 'submit')
    .mockImplementation(function (this: HTMLFormElement) {
      expect(this.ownerDocument).toBe(tab.document)
      expect(this.method).toBe('post')
      expect(this.action).toBe(gateway)
      expect(new FormData(this).get('out_trade_no')).toBe(order)
      expect(tab.opener).toBeNull()
    })
  vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: { url: gateway, form: { out_trade_no: order } },
    },
  })
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ShopPayButton access={{ order_no: order }} />
    </QueryClientProvider>
  )

  await user.click(screen.getByRole('button', { name: 'Go to payment' }))

  expect(open).toHaveBeenCalledWith('about:blank', '_blank')
  await waitFor(() => expect(submit).toHaveBeenCalledOnce())
})

test('an open checkout changes to expired at the payment deadline and keeps the order details', () => {
  vi.useFakeTimers()
  try {
    vi.setSystemTime(new Date('2026-01-01T00:29:59Z'))
    const order: ShopOrder = {
      order_no: 'SHOPAAAAAAAAAAAAAAAAAAAAAAAAAA',
      product_name: 'GPT Plus',
      variant_label: 'Japan',
      product_type: 'openai',
      delivery_method: 'manual',
      price_minor: 15850,
      payment_method: 'alipay',
      payment_status: 'awaiting_payment',
      fulfillment_status: 'awaiting_payment',
      created_at: Date.parse('2026-01-01T00:00:00Z') / 1000,
      expires_at: Date.parse('2026-01-01T00:30:00Z') / 1000,
      paid_at: 0,
      delivered_at: 0,
    }
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ShopCheckoutOrderCreated
          order={order}
          email='buyer@example.test'
          guest
        />
      </QueryClientProvider>
    )
    expect(screen.getByRole('button', { name: 'Go to payment' })).toBeVisible()

    act(() => vi.advanceTimersByTime(1_000))
    expect(screen.getByText('Payment window expired')).toBeVisible()
    expect(
      screen.queryByRole('button', { name: 'Go to payment' })
    ).not.toBeInTheDocument()
    expect(screen.getByText(order.order_no)).toBeVisible()
  } finally {
    cleanup()
    vi.useRealTimers()
  }
})

test('editing the Session immediately changes the format status and blocks invalid checkout', async () => {
  const post = vi.spyOn(api, 'post')
  const user = userEvent.setup()
  const dialog = await renderCheckoutForm(user)
  const session = dialog.getByRole('textbox', {
    name: 'ChatGPT complete Session',
  })
  await user.type(
    dialog.getByRole('textbox', { name: 'Notification email' }),
    'buyer@example.test'
  )
  expect(dialog.queryByText('Format correct')).not.toBeInTheDocument()
  expect(dialog.queryByText('Format incorrect')).not.toBeInTheDocument()

  fireEvent.change(session, { target: { value: '{broken' } })
  expect(dialog.getByText('Format incorrect')).toHaveClass('text-destructive')
  expect(session).toHaveAttribute('aria-invalid', 'true')
  await user.click(dialog.getByRole('button', { name: 'Create order' }))
  expect(post).not.toHaveBeenCalled()

  fireEvent.change(session, {
    target: {
      value:
        '{"sessionToken":"test-token","user":{"email":"buyer@example.test"}}',
    },
  })
  expect(dialog.getByText('Format correct')).toHaveClass('text-green-700')
  expect(session).toHaveAttribute('aria-invalid', 'false')
  fireEvent.change(session, {
    target: { value: '{"accessToken":"test-token"}' },
  })
  expect(dialog.getByText('Format incorrect')).toBeVisible()
  expect(session).toHaveAttribute('aria-invalid', 'true')
})

test('an oversized Session is reported without truncating the pasted content', async () => {
  const dialog = await renderCheckoutForm(userEvent.setup())
  const session = dialog.getByRole('textbox', {
    name: 'ChatGPT complete Session',
  })
  const pasted = `{"accessToken":"synthetic","user":{"email":"buyer@example.test"},"extra":"${'x'.repeat(100_000)}"}`
  fireEvent.change(session, { target: { value: pasted } })
  expect(session).toHaveValue(pasted)
  expect(dialog.getByText('Format incorrect')).toBeVisible()
  expect(dialog.getByText('ChatGPT Session is too long')).toBeVisible()
})

test('the two-step Session guide returns to checkout without changing the pasted Session', async () => {
  const user = userEvent.setup()
  const checkout = await renderCheckoutForm(user)
  const session = checkout.getByRole('textbox', {
    name: 'ChatGPT complete Session',
  })
  const value =
    '{"accessToken":"synthetic","user":{"email":"buyer@example.test"}}'
  fireEvent.change(session, { target: { value } })

  await user.click(checkout.getByRole('button', { name: 'How to get Session' }))
  const guide = within(
    await screen.findByRole('dialog', { name: 'How to get ChatGPT Session' })
  )
  expect(guide.getByRole('link', { name: 'Open' })).toHaveAttribute(
    'href',
    'https://chatgpt.com'
  )
  expect(guide.getByRole('button', { name: 'Previous' })).toBeDisabled()

  await user.click(guide.getByRole('button', { name: 'Next' }))
  expect(guide.getByRole('link', { name: 'Open' })).toHaveAttribute(
    'href',
    'https://chatgpt.com/api/auth/session'
  )
  expect(guide.getByRole('link', { name: 'Open' })).toHaveAttribute(
    'target',
    '_blank'
  )
  await user.click(guide.getByRole('button', { name: 'Replay' }))
  expect(guide.getByRole('link', { name: 'Open' })).toHaveAttribute(
    'href',
    'https://chatgpt.com/api/auth/session'
  )
  await user.click(guide.getByRole('button', { name: 'Copy address' }))
  await waitFor(async () =>
    expect(await navigator.clipboard.readText()).toBe(
      'https://chatgpt.com/api/auth/session'
    )
  )
  await user.click(guide.getByRole('button', { name: 'Previous' }))
  expect(guide.getByRole('link', { name: 'Open' })).toHaveAttribute(
    'href',
    'https://chatgpt.com'
  )
  await user.click(guide.getByRole('button', { name: 'Next' }))
  await user.click(guide.getByRole('button', { name: 'Done' }))
  await waitFor(() =>
    expect(
      screen.queryByRole('dialog', { name: 'How to get ChatGPT Session' })
    ).not.toBeInTheDocument()
  )
  expect(
    checkout.getByRole('textbox', { name: 'ChatGPT complete Session' })
  ).toHaveValue(value)
  expect(checkout.getByText('Format correct')).toBeVisible()
})

test('Escape closes the Session guide and returns focus to its checkout button', async () => {
  const user = userEvent.setup()
  const checkout = await renderCheckoutForm(user)
  const help = checkout.getByRole('button', { name: 'How to get Session' })
  await user.click(help)
  expect(
    await screen.findByRole('dialog', { name: 'How to get ChatGPT Session' })
  ).toBeVisible()
  await user.keyboard('{Escape}')
  await waitFor(() =>
    expect(
      screen.queryByRole('dialog', { name: 'How to get ChatGPT Session' })
    ).not.toBeInTheDocument()
  )
  await waitFor(() => expect(help).toHaveFocus())
  expect(screen.getByRole('dialog', { name: 'GPT Plus' })).toBeVisible()
})

test.each([9, 999])(
  'an unavailable resumed region lets the buyer choose a valid region (%i)',
  (regionId) => {
    const dialog = renderPlan(product, regionId)
    expect(dialog.getByRole('radiogroup', { name: 'Region' })).toBeVisible()
    expect(
      dialog.getByRole('radio', { name: 'United States' })
    ).toHaveAttribute('aria-checked', 'true')
    expect(
      dialog.getByRole('button', { name: 'Continue to contact details' })
    ).toBeEnabled()
    expect(
      dialog.queryByRole('button', { name: 'Create order' })
    ).not.toBeInTheDocument()
  }
)
