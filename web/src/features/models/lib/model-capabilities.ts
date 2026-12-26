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

// This is an editing template, not a runtime fallback. Runtime defaults stay in
// the backend channel-protocol implementations.
export const IMAGE_CAPABILITY_TEMPLATE = JSON.stringify(
  {
    size_mode: 'aspect_ratio_resolution',
    sizes: [],
    aspect_ratios: [
      'auto',
      '1:1',
      '2:3',
      '3:2',
      '3:4',
      '4:3',
      '4:5',
      '5:4',
      '9:16',
      '16:9',
      '21:9',
    ],
    resolutions: ['1K', '2K', '4K'],
    qualities: ['auto', 'low', 'medium', 'high'],
    output_formats: ['png', 'jpeg', 'webp'],
    default_aspect_ratio: '1:1',
    default_resolution: '1K',
    default_quality: 'auto',
    default_output_format: 'png',
    supports_editing: true,
    supports_moderation: true,
    supports_output_compression: true,
    max_images: 10,
  },
  null,
  2
)

export const VIDEO_CAPABILITY_TEMPLATE = JSON.stringify(
  {
    operations: {
      generate: {
        prompt_required: true,
        parameters: {
          duration: { required: true, values: [8] },
          resolution: { required: true, values: ['720p'] },
          aspect_ratio: { values: ['16:9', '9:16'] },
        },
      },
    },
  },
  null,
  2
)

export const capabilityModules = ['image', 'video'] as const
export type CapabilityModule = (typeof capabilityModules)[number]

export function capabilityModuleText(raw: string, module: CapabilityModule) {
  try {
    const value = JSON.parse(raw)[module]
    return value === undefined ? '' : JSON.stringify(value, null, 2)
  } catch {
    return ''
  }
}
