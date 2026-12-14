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

import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { afterEach, expect, test, vi } from 'vitest'

import en from '@/i18n/locales/en.json'
import zh from '@/i18n/locales/zh.json'

import { ShopContactInfo } from '../components/shop-contact-info'

const i18n = createInstance()
const originalClipboard = Object.getOwnPropertyDescriptor(
  navigator,
  'clipboard'
)

afterEach(() => {
  if (originalClipboard) {
    Object.defineProperty(navigator, 'clipboard', originalClipboard)
  } else {
    Reflect.deleteProperty(navigator, 'clipboard')
  }
})

async function renderContactInfo(language: 'en' | 'zh') {
  await i18n.use(initReactI18next).init({
    lng: language,
    fallbackLng: false,
    nsSeparator: false,
    resources: { en, zh },
    interpolation: { escapeValue: false },
  })
  render(
    <I18nextProvider i18n={i18n}>
      <ShopContactInfo />
    </I18nextProvider>
  )
}

test('each outlined contact has a button that copies only its own value', async () => {
  const user = userEvent.setup()
  const writeText = vi.spyOn(navigator.clipboard, 'writeText')
  await renderContactInfo('en')

  const contacts = [
    {
      text: screen.getByText('QQ / WeChat: 2825305047'),
      button: 'Copy QQ / WeChat',
      value: '2825305047',
    },
    {
      text: screen.getByRole('link', { name: '@QLHazyCoder' }),
      button: 'Copy Telegram',
      value: '@QLHazyCoder',
    },
    {
      text: screen.getByRole('link', { name: '2825305047@qq.com' }),
      button: 'Copy Email',
      value: '2825305047@qq.com',
    },
  ]

  expect(screen.getAllByRole('button')).toHaveLength(3)
  const outlines = contacts.map(({ text }) =>
    text.closest<HTMLElement>('[data-slot="badge"][data-variant="outline"]')
  )
  expect(new Set(outlines).size).toBe(3)

  for (const [index, { button, value }] of contacts.entries()) {
    const outline = outlines[index]
    if (!outline) throw new Error(`Missing outline for ${button}`)
    const copy = within(outline).getByRole('button', { name: button })
    copy.focus()
    await user.keyboard('{Enter}')
    await waitFor(() => expect(writeText).toHaveBeenLastCalledWith(value))
    expect(within(outline).getByRole('button', { name: 'Copied' })).toBe(copy)
  }
})

test('contact links and copy labels follow the selected interface language', async () => {
  await renderContactInfo('zh')

  expect(screen.getByText('联系方式：')).toBeVisible()
  expect(screen.getByText('QQ / 微信: 2825305047')).toBeVisible()
  expect(screen.getByRole('link', { name: '@QLHazyCoder' })).toHaveAttribute(
    'href',
    'https://t.me/QLHazyCoder'
  )
  expect(
    screen.getByRole('link', { name: '2825305047@qq.com' })
  ).toHaveAttribute('href', 'mailto:2825305047@qq.com')

  for (const name of ['复制QQ / 微信', '复制Telegram', '复制邮箱']) {
    expect(screen.getByRole('button', { name })).toBeVisible()
  }

  await act(() => i18n.changeLanguage('en'))
  expect(screen.getByText('Contact details:')).toBeVisible()
  expect(screen.getByText('QQ / WeChat: 2825305047')).toBeVisible()
  expect(screen.getByRole('link', { name: '2825305047@qq.com' })).toBeVisible()

  for (const name of ['Copy QQ / WeChat', 'Copy Telegram', 'Copy Email']) {
    expect(screen.getByRole('button', { name })).toBeVisible()
  }
})
