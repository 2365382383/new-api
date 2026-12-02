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
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { PerformanceExclusionRules } from '../performance-exclusion-rules'

const defaultRules = '[{"status_code":400,"message":"","enabled":true}]'

function renderRules(value = defaultRules) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <PerformanceExclusionRules value={value} />
    </QueryClientProvider>
  )
  return userEvent.setup()
}

afterEach(() => vi.restoreAllMocks())

describe('performance exclusion rules', () => {
  it('saves the status code and error detail as separate fields', async () => {
    const request = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = renderRules()
    expect(
      screen.getByRole('region', { name: 'Success rate exclusion rules' })
    ).toHaveAttribute('tabindex', '0')
    await user.click(screen.getByRole('button', { name: 'Add rule' }))
    const dialog = screen.getByRole('dialog', { name: 'Add exclusion rule' })
    await user.type(within(dialog).getByLabelText('HTTP status code'), '502')
    await user.type(
      within(dialog).getByLabelText('Error detail contains'),
      'The request could not be processed'
    )
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() =>
      expect(request).toHaveBeenCalledWith('/api/option/', {
        key: 'PerfMetricsExclusionRules',
        value: JSON.stringify([
          { status_code: 400, message: '', enabled: true },
          {
            status_code: 502,
            message: 'The request could not be processed',
            enabled: true,
          },
        ]),
      })
    )
    expect(
      await screen.findByText('The request could not be processed')
    ).toBeVisible()
  })

  it('rejects an invalid status before saving', async () => {
    const request = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = renderRules()
    await user.click(screen.getByRole('button', { name: 'Add rule' }))
    const dialog = screen.getByRole('dialog', { name: 'Add exclusion rule' })
    await user.type(within(dialog).getByLabelText('HTTP status code'), '200')
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    expect(
      await within(dialog).findByText('Enter a status code from 400 to 599')
    ).toBeVisible()
    expect(request).not.toHaveBeenCalled()
  })

  it('shows when a broader enabled rule already matches the detail', async () => {
    const user = renderRules()
    await user.click(screen.getByRole('button', { name: 'Add rule' }))
    const dialog = screen.getByRole('dialog', { name: 'Add exclusion rule' })
    await user.type(within(dialog).getByLabelText('HTTP status code'), '400')
    await user.type(
      within(dialog).getByLabelText('Error detail contains'),
      'filtered'
    )
    expect(
      within(dialog).getByText(
        'An enabled rule already excludes every error with this status code.'
      )
    ).toBeVisible()
  })

  it('edits an existing rule and saves an empty detail as all errors', async () => {
    const request = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = renderRules(
      '[{"status_code":502,"message":"old","enabled":true}]'
    )
    await user.click(screen.getByRole('button', { name: 'Edit 1' }))
    const dialog = screen.getByRole('dialog', { name: 'Edit exclusion rule' })
    await user.clear(within(dialog).getByLabelText('Error detail contains'))
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() =>
      expect(request).toHaveBeenCalledWith('/api/option/', {
        key: 'PerfMetricsExclusionRules',
        value: JSON.stringify([
          { status_code: 502, message: '', enabled: true },
        ]),
      })
    )
    expect(await screen.findByText('All errors')).toBeVisible()
  })

  it('persists disabling and deleting a rule', async () => {
    const request = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = renderRules()
    await user.click(screen.getByRole('switch', { name: 'Enable rule 1' }))
    await waitFor(() =>
      expect(request).toHaveBeenLastCalledWith('/api/option/', {
        key: 'PerfMetricsExclusionRules',
        value: JSON.stringify([
          { status_code: 400, message: '', enabled: false },
        ]),
      })
    )
    await user.click(screen.getByRole('button', { name: 'Delete 1' }))
    await waitFor(() =>
      expect(request).toHaveBeenLastCalledWith('/api/option/', {
        key: 'PerfMetricsExclusionRules',
        value: '[]',
      })
    )
    expect(await screen.findByText('No exclusion rules')).toBeVisible()
  })

  it('retains the visible rule when a save fails', async () => {
    vi.spyOn(api, 'put').mockResolvedValue({
      data: { success: false, message: 'failed' },
    })
    const user = renderRules()
    await user.click(screen.getByRole('button', { name: 'Delete 1' }))
    expect(await screen.findByText('All errors')).toBeVisible()
    expect(screen.getByRole('switch', { name: 'Enable rule 1' })).toBeChecked()
  })
})
