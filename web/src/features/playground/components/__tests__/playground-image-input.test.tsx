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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Toaster, toast } from 'sonner'
import { afterEach, expect, test } from 'vitest'

import { DEFAULT_IMAGE_CONFIG } from '../../constants'
import { EMPTY_IMAGE_MODEL_CAPABILITIES } from '../../lib/image-generation-capabilities'
import { PlaygroundImageInput } from '../playground-image-input'

afterEach(() => {
  toast.dismiss()
})

async function attachReferenceImages(count: number) {
  const user = userEvent.setup()
  const { container } = render(
    <>
      <PlaygroundImageInput
        config={DEFAULT_IMAGE_CONFIG}
        capabilities={{
          ...EMPTY_IMAGE_MODEL_CAPABILITIES,
          supports_editing: true,
        }}
        groups={[{ label: 'Default', value: 'default', ratio: 1 }]}
        models={[{ label: 'GPT Image 2', value: DEFAULT_IMAGE_CONFIG.model }]}
        prompt='Edit the reference images'
        onConfigChange={() => undefined}
        onGroupChange={() => undefined}
        onModelChange={() => undefined}
        onPromptChange={() => undefined}
        onSubmit={() => undefined}
      />
      <Toaster />
    </>
  )
  const input = container.querySelector<HTMLInputElement>(
    'input[accept="image/*"]'
  )
  if (!input) throw new Error('Reference image file input is missing')

  const files = Array.from(
    { length: count },
    (_, index) =>
      new File(['reference'], `reference-${index + 1}.png`, {
        type: 'image/png',
      })
  )
  await user.upload(input, files)
}

test('attaches ten reference images and disables upload at the limit', async () => {
  await attachReferenceImages(10)

  expect(await screen.findByAltText('reference-10.png')).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Attach reference image' })
  ).toBeDisabled()
})

test('keeps the first ten reference images and reports an oversized selection', async () => {
  await attachReferenceImages(11)

  expect(
    await screen.findByText('You can attach up to 10 reference images')
  ).toBeVisible()
  expect(
    screen.getAllByRole('button', { name: 'Preview reference image' })
  ).toHaveLength(10)
  expect(screen.queryByAltText('reference-11.png')).not.toBeInTheDocument()
})
