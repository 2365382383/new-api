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

import { act, cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'

import { ShopSessionGuideDemo } from '../components/session-guide-demo'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (message: string) => message }),
}))

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.restoreAllMocks()
})

test('the JSON demonstration advances and replay starts it again', () => {
  vi.useFakeTimers()
  vi.spyOn(window, 'matchMedia').mockImplementation((query) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: () => undefined,
    removeListener: () => undefined,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => false,
  }))
  const view = render(<ShopSessionGuideDemo key='first' step={1} />)
  expect(screen.getByText('Open Session in a new tab')).toBeInTheDocument()
  act(() => vi.advanceTimersByTime(1700))
  expect(screen.getByText('application/json')).toBeInTheDocument()
  view.rerender(<ShopSessionGuideDemo key='replay' step={1} />)
  expect(screen.getByText('Open Session in a new tab')).toBeInTheDocument()
})
