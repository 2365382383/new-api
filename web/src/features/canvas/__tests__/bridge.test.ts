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

import { describe, expect, it, vi, afterEach } from 'vitest'

import { canvasEndpoint, createCanvasBridge } from '../bridge'

vi.mock('@/lib/auth-session', () => ({
  getFreshAuthHeaders: async () => ({
    Authorization: 'Bearer session-canary',
    'Content-Type': 'application/json',
  }),
}))

afterEach(() => vi.unstubAllGlobals())

type BridgeMessageHandler = (event: MessageEvent) => void

function createMessagePort(send: ReturnType<typeof vi.fn>) {
  const state: {
    handler: BridgeMessageHandler | null
  } = { handler: null }
  const port = {
    postMessage: send,
    start: vi.fn(),
    close: vi.fn(),
    addEventListener: vi.fn(
      (type: string, listener: EventListenerOrEventListenerObject) => {
        if (type === 'message' && typeof listener === 'function') {
          state.handler = listener as unknown as BridgeMessageHandler
        }
      }
    ),
    removeEventListener: vi.fn(
      (type: string, listener: EventListenerOrEventListenerObject) => {
        if (
          type === 'message' &&
          typeof listener === 'function' &&
          state.handler === (listener as unknown as BridgeMessageHandler)
        ) {
          state.handler = null
        }
      }
    ),
  } as unknown as MessagePort
  const receive = (event: MessageEvent) => {
    if (!state.handler) {
      throw new Error('Canvas message handler is not installed')
    }
    return state.handler(event)
  }
  return { port, receive }
}

describe('Canvas bridge operations', () => {
  it('rejects arbitrary targets and path traversal', () => {
    expect(() =>
      canvasEndpoint('proxy', {
        url: 'https://other.test',
        Authorization: 'secret',
      })
    ).toThrow()
    expect(() =>
      canvasEndpoint('assets.content', { id: '../other-user' })
    ).toThrow()
    expect(() =>
      canvasEndpoint('state.get', { namespace: 'users', key: 'admin' })
    ).toThrow()
  })
  it('constructs the image edit form and keeps auth out of the payload', () => {
    const target = canvasEndpoint('images.edit', {
      group: 'images',
      form: [
        ['model', 'image-model'],
        ['image', new Blob(['image'], { type: 'image/png' }), 'ref.png'],
      ],
    })
    expect(target.path).toBe('/v1/images/edits')
    expect(target.group).toBe('images')
    expect(target.body).toBeInstanceOf(FormData)
    expect((target.body as FormData).get('model')).toBe('image-model')
    expect(target).not.toHaveProperty('Authorization')
  })
  it('publishes only an owner-scoped asset identifier', () => {
    const target = canvasEndpoint('assets.publish_image', { id: 'image:one' })
    expect(target.path).toBe('/assets/image%3Aone/public-url')
    expect(
      canvasEndpoint('assets.publish_video', { id: 'video:one' })
    ).toMatchObject({
      path: '/assets/video%3Aone/public-url',
      method: 'POST',
    })
    expect(
      canvasEndpoint('assets.publish_audio', { id: 'audio:one' })
    ).toMatchObject({
      path: '/assets/audio%3Aone/public-url',
      method: 'POST',
    })
    expect(target.method).toBe('POST')
    expect(target).not.toHaveProperty('body')
    expect(target).not.toHaveProperty('Authorization')
  })
  it('routes only validated WebP preview uploads to the owner-scoped asset endpoint', () => {
    const blob = new Blob(['preview'], { type: 'image/webp' })
    expect(canvasEndpoint('assets.preview', { id: 'image:one' })).toEqual({
      path: '/assets/image%3Aone/preview',
      method: 'GET',
    })
    expect(
      canvasEndpoint('assets.upload_preview', { id: 'image:one', blob })
    ).toEqual({
      path: '/assets/image%3Aone/preview',
      method: 'PUT',
      body: blob,
    })
    expect(() =>
      canvasEndpoint('assets.upload_preview', { id: '../one', blob })
    ).toThrow()
    expect(() =>
      canvasEndpoint('assets.upload_preview', {
        id: 'image:one',
        blob: new Blob(['png'], { type: 'image/png' }),
      })
    ).toThrow()
  })
  it('reads video capabilities through the fixed model API for the selected group', () => {
    const target = canvasEndpoint('models.video-capability', {
      model: 'maker/video',
      group: '视频&参考',
    })
    const url = new URL(target.path, 'https://example.test')
    expect(url.pathname).toBe('/api/user/model-capabilities')
    expect(Object.fromEntries(url.searchParams)).toEqual({
      model: 'maker/video',
      group: '视频&参考',
      protocol: 'openai_video',
    })
    expect(target).toMatchObject({ method: 'GET', rootPath: true })
    expect(target).not.toHaveProperty('publicRequest')
  })
  it('maps the bundled prompt catalog to a public same-origin path', () => {
    const target = canvasEndpoint('prompts.catalog', {})
    expect(target.path).toBe('/prompt-catalog/data/catalog.json')
    expect(target.method).toBe('GET')
    expect(target.rootPath).toBe(true)
    expect(target.publicRequest).toBe(true)
  })
  it('streams bytes with backpressure and never sends session auth to the child', async () => {
    const first = new TextEncoder().encode('中文🙂')
    const channel: { receive?: (event: MessageEvent) => void } = {}
    const replies: Array<{ type: string; id: string; data?: ArrayBuffer }> = []
    const send = vi.fn((message: { type: string; id: string }) => {
      replies.push(message)
      if (message.type === 'chunk') {
        queueMicrotask(
          () =>
            void channel.receive?.({
              data: { type: 'ack', id: message.id },
            } as MessageEvent)
        )
      }
    })
    const { port, receive } = createMessagePort(send)
    channel.receive = receive
    const fetcher = vi.fn().mockResolvedValue(
      new Response(first, {
        headers: { 'Content-Type': 'text/event-stream' },
      })
    )
    vi.stubGlobal('fetch', fetcher)
    const dispose = createCanvasBridge(port, vi.fn())
    await receive({
      data: {
        type: 'request',
        protocol: 1,
        id: 'request-1',
        operation: 'responses.create',
        payload: { body: { model: 'model', input: '中文' } },
      },
    } as MessageEvent)
    await vi.waitFor(() =>
      expect(replies.some((reply) => reply.type === 'end')).toBe(true)
    )
    expect(fetcher).toHaveBeenCalledOnce()
    expect(fetcher.mock.calls[0][0]).toBe('/api/canvas/v1/responses')
    expect(fetcher.mock.calls[0][1].headers.get('Authorization')).toBe(
      'Bearer session-canary'
    )
    expect(JSON.stringify(replies)).not.toContain('session-canary')
    const chunks = replies as Array<{ type: string; data?: ArrayBuffer }>
    expect(
      new TextDecoder().decode(
        chunks.find((reply) => reply.type === 'chunk')?.data
      )
    ).toBe('中文🙂')
    expect(chunks.at(-1)?.type).toBe('end')
    await receive({
      data: {
        type: 'request',
        protocol: 1,
        id: 'request-1',
        operation: 'responses.create',
        payload: {},
      },
    } as MessageEvent)
    expect(fetcher).toHaveBeenCalledOnce()
    dispose()
    expect(port.close).toHaveBeenCalledOnce()
  })

  it('loads the public prompt catalog without session credentials', async () => {
    const channel: { receive?: (event: MessageEvent) => void } = {}
    const send = vi.fn((message: { type: string; id: string }) => {
      if (message.type === 'chunk') {
        queueMicrotask(
          () =>
            void channel.receive?.({
              data: { type: 'ack', id: message.id },
            } as MessageEvent)
        )
      }
    })
    const fetcher = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ items: [], total: 0 }), {
        headers: { 'Content-Type': 'application/json' },
      })
    )
    vi.stubGlobal('fetch', fetcher)
    const { port, receive } = createMessagePort(send)
    channel.receive = receive
    const dispose = createCanvasBridge(port, vi.fn())
    await receive({
      data: {
        type: 'request',
        protocol: 1,
        id: 'prompts-1',
        operation: 'prompts.catalog',
        payload: {},
      },
    } as MessageEvent)
    await vi.waitFor(() =>
      expect(send).toHaveBeenCalledWith({ type: 'end', id: 'prompts-1' })
    )
    expect(fetcher).toHaveBeenCalledOnce()
    expect(fetcher.mock.calls[0][0]).toBe('/prompt-catalog/data/catalog.json')
    expect(fetcher.mock.calls[0][1].credentials).toBe('omit')
    expect(fetcher.mock.calls[0][1].headers.get('Authorization')).toBeNull()
    dispose()
  })

  it('queues media reads above the transport concurrency limit', async () => {
    const replies: Array<{ type: string; id: string }> = []
    const fetchGates: Array<() => void> = []
    let activeFetches = 0
    let peakFetches = 0
    const fetcher = vi.fn(async () => {
      activeFetches += 1
      peakFetches = Math.max(peakFetches, activeFetches)
      await new Promise<void>((resolve) => {
        fetchGates.push(() => {
          activeFetches -= 1
          resolve()
        })
      })
      return new Response(null, { status: 204 })
    })
    vi.stubGlobal('fetch', fetcher)
    const send = vi.fn((message: { type: string; id: string }) => {
      replies.push(message)
    })
    const { port, receive } = createMessagePort(send)
    const dispose = createCanvasBridge(port, vi.fn())
    const requestCount = 24

    await Promise.all(
      Array.from({ length: requestCount }, (_, index) =>
        receive({
          data: {
            type: 'request',
            protocol: 1,
            id: `asset-${index}`,
            operation: 'assets.content',
            payload: { id: `image:asset-${index}` },
          },
        } as MessageEvent)
      )
    )

    await vi.waitFor(() => expect(fetcher).toHaveBeenCalledTimes(16))
    expect(activeFetches).toBe(16)
    while (fetcher.mock.calls.length < requestCount) {
      const running = fetchGates.splice(0)
      const nextCallCount = Math.min(
        requestCount,
        fetcher.mock.calls.length + running.length
      )
      running.forEach((release) => release())
      await vi.waitFor(() =>
        expect(fetcher).toHaveBeenCalledTimes(nextCallCount)
      )
    }
    fetchGates.splice(0).forEach((release) => release())
    await vi.waitFor(() =>
      expect(replies.filter((reply) => reply.type === 'end')).toHaveLength(
        requestCount
      )
    )

    expect(peakFetches).toBe(16)
    expect(replies.filter((reply) => reply.type === 'error')).toHaveLength(0)
    dispose()
  })

  it('ignores late stream messages after the child cancels a response body', async () => {
    vi.resetModules()
    vi.spyOn(document, 'referrer', 'get').mockReturnValue(
      'https://console.test/canvas'
    )
    const child =
      await import('../../../../../infinite-canvas/web/src/embedded/bridge')
    const send = vi.fn()
    const port = {
      postMessage: send,
      start: vi.fn(),
      onmessage: null,
    } as unknown as MessagePort
    window.dispatchEvent(
      new MessageEvent('message', {
        source: window.parent,
        origin: 'https://console.test',
        data: { type: 'canvas:init', protocol: 1, nonce: 'test' },
        ports: [port],
      })
    )
    await child.ready
    const result = child.canvasRequest('assets.content', { id: 'image:one' })
    await vi.waitFor(() =>
      expect(send).toHaveBeenCalledWith(
        expect.objectContaining({ type: 'request' })
      )
    )
    const request = send.mock.calls.find(
      ([message]) => message.type === 'request'
    )?.[0]
    const receive = (data: unknown) =>
      port.onmessage?.call(port, { data } as MessageEvent)
    receive({ type: 'response', id: request.id, status: 200, headers: {} })
    const response = await result
    if (!response.body) throw new Error('Expected a response body')
    await response.body.cancel()
    expect(send).toHaveBeenCalledWith({ type: 'cancel', id: request.id })
    expect(() => receive({ type: 'end', id: request.id })).not.toThrow()
  })
})
