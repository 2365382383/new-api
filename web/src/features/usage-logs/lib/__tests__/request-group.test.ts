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
import { expect, test } from 'vitest'

import { getLogGroup } from '../format'

test('prefers the routed group over a historical auto entry group', () => {
  const log = {
    group: 'auto',
    other: JSON.stringify({
      admin_info: {
        request_policy: [
          {
            attempt: 1,
            channel_id: 121,
            group: 'GPT-FastUltra-企业',
            elapsed_ms: 95,
            decision: {
              action: 'retry',
              reason: 'retry_status_matched',
              source: 'global',
            },
          },
        ],
      },
    }),
  }

  expect(getLogGroup(log)).toBe('GPT-FastUltra-企业')
})

test('falls back to the stored entry group without routing evidence', () => {
  expect(getLogGroup({ group: 'default', other: '' })).toBe('default')
})
