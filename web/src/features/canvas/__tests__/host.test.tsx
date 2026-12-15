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

import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { ThemeProvider, useTheme } from '@/context/theme-provider'
import { useAuthStore } from '@/stores/auth-store'

import { Canvas } from '..'

type FakeCanvasPort = {
  listeners: Map<string, Set<(event: MessageEvent) => void>>
  dispatchMessage: (event: MessageEvent) => void
  addEventListener: ReturnType<typeof vi.fn>
  removeEventListener: ReturnType<typeof vi.fn>
  start: ReturnType<typeof vi.fn>
  close: ReturnType<typeof vi.fn>
  postMessage: ReturnType<typeof vi.fn>
}

const channels: Array<{ port1: FakeCanvasPort; port2: object }> = []

function signIn(id: number) {
  useAuthStore.getState().auth.setBundle({
    access_token: `session-secret-${id}`,
    access_expires_at: 9999999999,
    token_type: 'Bearer',
    user: { id, username: 'canvas-user', role: 1 },
    session: {
      sid: `session-${id}`,
      current: true,
      login_method: 'password',
      ip: '',
      user_agent: '',
      created_at: 1,
      last_active_at: 1,
      expires_at: 9999999999,
    },
  })
}

beforeEach(() => {
  channels.length = 0
  vi.stubGlobal(
    'MessageChannel',
    class {
      port1: FakeCanvasPort
      port2 = {}

      constructor() {
        const listeners = new Map<string, Set<(event: MessageEvent) => void>>()
        this.port1 = {
          listeners,
          addEventListener: vi.fn((type, listener) => {
            if (typeof listener !== 'function') return
            const handlers = listeners.get(type) ?? new Set()
            handlers.add(listener as (event: MessageEvent) => void)
            listeners.set(type, handlers)
          }),
          removeEventListener: vi.fn((type, listener) => {
            if (typeof listener === 'function') {
              listeners
                .get(type)
                ?.delete(listener as (event: MessageEvent) => void)
            }
          }),
          dispatchMessage: (event) => {
            for (const listener of listeners.get('message') ?? []) {
              listener(event)
            }
          },
          start: vi.fn(),
          close: vi.fn(),
          postMessage: vi.fn(),
        }
        channels.push(this)
      }
    }
  )
  signIn(1)
})
afterEach(() => {
  cleanup()
  useAuthStore.getState().auth.reset()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('Canvas host lifecycle', () => {
  it('does not mount the canvas iframe on narrow screens', () => {
    const matchMedia = window.matchMedia.bind(window)
    vi.spyOn(window, 'matchMedia').mockImplementation((query) => {
      const media = matchMedia(query)
      return {
        ...media,
        matches: query === '(max-width: 767px)' || media.matches,
      }
    })

    render(<Canvas />)

    expect(
      screen.getByText('Use a wider screen to open Infinite Canvas.')
    ).toBeVisible()
    expect(screen.queryByTitle('Infinite Canvas')).toBeNull()
    expect(channels).toHaveLength(0)
  })

  it('sends the resolved host theme during the canvas handshake', () => {
    function ThemeControl() {
      const { setTheme } = useTheme()
      return (
        <button type='button' onClick={() => setTheme('light')}>
          Use light theme
        </button>
      )
    }
    render(
      <ThemeProvider defaultTheme='dark' storageKey='canvas-host-theme-test'>
        <Canvas />
        <ThemeControl />
      </ThemeProvider>
    )
    const frame = screen.getByTitle('Infinite Canvas') as HTMLIFrameElement
    const frameWindow = frame.contentWindow
    if (!frameWindow) throw new Error('Iframe window is unavailable')
    const postMessage = vi.spyOn(frameWindow, 'postMessage')
    fireEvent.load(frame)
    const initialization = postMessage.mock.calls.at(-1)?.[0] as {
      theme: string
      nonce: string
    }
    expect(initialization.theme).toBe('dark')
    const port = channels.at(-1)?.port1
    act(() => {
      port?.dispatchMessage(
        new MessageEvent('message', {
          data: { type: 'ready', nonce: initialization.nonce },
        })
      )
    })
    fireEvent.click(screen.getByRole('button', { name: 'Use light theme' }))
    expect(port?.postMessage).toHaveBeenCalledWith({
      type: 'theme',
      theme: 'light',
    })
    expect(screen.getByTitle('Infinite Canvas')).toBe(frame)
    expect(channels).toHaveLength(1)
    window.localStorage.removeItem('canvas-host-theme-test')
  })

  it('opens the canvas when the connected child renders after 30 seconds', () => {
    vi.useFakeTimers()
    render(<Canvas />)
    const frame = screen.getByTitle('Infinite Canvas') as HTMLIFrameElement
    const frameWindow = frame.contentWindow
    if (!frameWindow) throw new Error('Iframe window is unavailable')
    const postMessage = vi.spyOn(frameWindow, 'postMessage')
    fireEvent.load(frame)
    const initialization = postMessage.mock.calls.at(-1)?.[0] as {
      nonce: string
    }
    const port = channels.at(-1)?.port1
    expect(port).toBeDefined()
    act(() => {
      port?.dispatchMessage(
        new MessageEvent('message', {
          data: { type: 'ready', nonce: initialization.nonce },
        })
      )
      vi.advanceTimersByTime(60_000)
    })
    expect(frame.getAttribute('aria-busy')).toBe('true')
    expect(frame.classList.contains('invisible')).toBe(true)
    act(() => {
      port?.dispatchMessage(
        new MessageEvent('message', { data: { type: 'loaded' } })
      )
    })
    expect(frame.getAttribute('aria-busy')).toBe('false')
    expect(frame.classList.contains('invisible')).toBe(false)
    expect(screen.queryByText('Loading...')).toBeNull()
  })

  it('shows an error and a retry action when the child reports a startup failure', () => {
    render(<Canvas />)
    const frame = screen.getByTitle('Infinite Canvas') as HTMLIFrameElement
    const frameWindow = frame.contentWindow
    if (!frameWindow) throw new Error('Iframe window is unavailable')
    const postMessage = vi.spyOn(frameWindow, 'postMessage')
    fireEvent.load(frame)
    const initialization = postMessage.mock.calls.at(-1)?.[0] as {
      nonce: string
    }
    const port = channels.at(-1)?.port1
    expect(port).toBeDefined()
    act(() => {
      port?.dispatchMessage(
        new MessageEvent('message', {
          data: { type: 'ready', nonce: initialization.nonce },
        })
      )
      port?.dispatchMessage(
        new MessageEvent('message', { data: { type: 'fatal' } })
      )
    })
    expect(screen.getByText('Unable to open canvas')).toBeVisible()
    expect(port?.close).toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
    expect(screen.queryByText('Unable to open canvas')).toBeNull()
    expect(screen.getByText('Loading...')).toBeVisible()
  })
  it('restricts the iframe and closes the former account channel on account switch', () => {
    render(<Canvas />)
    const frame = screen.getByTitle('Infinite Canvas') as HTMLIFrameElement
    expect(frame.getAttribute('sandbox')).toBe(
      'allow-scripts allow-forms allow-downloads'
    )
    const frameURL = new URL(frame.src)
    expect(frameURL.pathname).toBe('/canvas-app/index.html')
    expect(frameURL.searchParams.get('v')).toBeTruthy()
    expect(frameURL.hash).toBe('#/canvas')
    fireEvent.load(frame)
    const active = channels.at(-1)
    expect(active).toBeDefined()
    act(() => signIn(2))
    expect(active?.port1.close).toHaveBeenCalled()
    expect(screen.getByTitle('Infinite Canvas')).not.toBe(frame)
    expect(document.body.textContent).not.toContain('session-secret')
  })
  it('restarts a stalled canvas when the user retries while it is loading', () => {
    vi.useFakeTimers()
    render(<Canvas />)
    const frame = screen.getByTitle('Infinite Canvas')
    fireEvent.load(frame)
    const port = channels.at(-1)?.port1
    expect(port).toBeDefined()

    act(() => vi.advanceTimersByTime(60_000))
    expect(screen.getByText('Loading...')).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }))

    expect(port?.close).toHaveBeenCalled()
    const nextFrame = screen.getByTitle('Infinite Canvas')
    expect(nextFrame).not.toBe(frame)
    expect(nextFrame.getAttribute('aria-busy')).toBe('true')
  })
})
