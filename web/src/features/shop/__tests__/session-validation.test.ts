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

import { shopSessionError } from '../lib'

test.each([
  '{"accessToken":"synthetic","user":{"email":"buyer@example.test"}}',
  ' \n{"sessionToken":"synthetic","user":{"email":"buyer@example.test"},"extra":{"keep":true}}\n ',
])('accepts a complete Session with either credential', (session) => {
  expect(shopSessionError(session)).toBeUndefined()
})

test.each([
  [' ', 'Enter the complete ChatGPT Session'],
  ['token-only', 'Paste a valid ChatGPT Session JSON object'],
  ['{broken', 'Paste a valid ChatGPT Session JSON object'],
  ['[]', 'Paste a valid ChatGPT Session JSON object'],
  [
    '{"user":{"email":"buyer@example.test"}}',
    'Session is missing accessToken or sessionToken',
  ],
  [
    '{"accessToken":"  ","user":{"email":"buyer@example.test"}}',
    'Session is missing accessToken or sessionToken',
  ],
  [
    '{"accessToken":"\\u0085\\ufeff","user":{"email":"buyer@example.test"}}',
    'Session is missing accessToken or sessionToken',
  ],
  ['{"accessToken":"synthetic"}', 'Session is missing the account email'],
  [
    '{"accessToken":"synthetic","user":{"email":123}}',
    'Session is missing the account email',
  ],
  [
    '{"accessToken":"synthetic","user":{"email":" "}}',
    'Session is missing the account email',
  ],
])('rejects an incomplete Session with a useful reason', (session, error) => {
  expect(shopSessionError(session)).toBe(error)
})

test('uses UTF-16 length for the limit, including supplementary characters', () => {
  const session = `{"accessToken":"synthetic","user":{"email":"buyer@example.test"},"extra":"${'😀'.repeat(50_000)}"}`
  expect(shopSessionError(session)).toBe('ChatGPT Session is too long')
})
