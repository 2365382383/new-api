import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'

import { GlobalSettingsCard } from '../global-settings-card'

test('channel and model policy examples are editable in global settings', async () => {
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <GlobalSettingsCard
        defaultValues={{
          global: {
            pass_through_request_enabled: false,
            thinking_model_blacklist: '[]',
            chat_completions_to_responses_policy: '{}',
          },
          general_setting: {
            ping_interval_enabled: true,
            ping_interval_seconds: 45,
          },
        }}
      />
    </QueryClientProvider>
  )

  const editor = screen.getByRole('textbox', {
    name: 'Policy JSON',
  }) as HTMLTextAreaElement
  expect(
    screen.getByText(
      'This feature is experimental. Configuration format and behavior may change.'
    )
  ).toBeInTheDocument()

  await user.click(
    screen.getByRole('button', { name: 'Fill example (specific channels)' })
  )
  expect(JSON.parse(editor.value)).toEqual({
    enabled: true,
    all_channels: false,
    channel_ids: [1, 2],
    model_patterns: ['^gpt-4o.*$', '^gpt-5.*$'],
  })

  await user.click(
    screen.getByRole('button', { name: 'Fill example (all channels)' })
  )
  expect(JSON.parse(editor.value)).toEqual({
    enabled: true,
    all_channels: true,
    model_patterns: ['^gpt-4o.*$', '^gpt-5.*$'],
  })
})
