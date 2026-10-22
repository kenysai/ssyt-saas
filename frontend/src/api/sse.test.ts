import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { postSSE, SSEHttpError, type StreamEvent } from './sse'
import * as client from './client'

const enc = new TextEncoder()

// A response whose body arrives in the given chunks (each a string, or raw bytes), the way a network delivers it.
function streamResponse(chunks: (string | Uint8Array)[], init: ResponseInit = { status: 200 }): Response {
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const c of chunks) controller.enqueue(typeof c === 'string' ? enc.encode(c) : c)
      controller.close()
    },
  })
  return new Response(body, { ...init, headers: { 'Content-Type': 'text/event-stream' } })
}

const frame = (e: object) => `data: ${JSON.stringify(e)}\n\n`

async function collect(chunks: (string | Uint8Array)[]): Promise<StreamEvent[]> {
  vi.spyOn(globalThis, 'fetch').mockResolvedValue(streamResponse(chunks))
  const events: StreamEvent[] = []
  await postSSE('/api/x', undefined, (e) => events.push(e))
  return events
}

beforeEach(() => localStorage.setItem('access_token', 'tok-1'))
afterEach(() => vi.restoreAllMocks())

describe('postSSE frames', () => {
  it('delivers every frame in order', async () => {
    const events = await collect([frame({ stage: 'open' }) + frame({ stage: 'delta', text: 'a' }), frame({ stage: 'done' })])
    expect(events.map((e) => e.stage)).toEqual(['open', 'delta', 'done'])
    expect(events[1].text).toBe('a')
  })

  it('puts a frame back together that arrives in several chunks, even cut inside a multi-byte character', async () => {
    const bytes = enc.encode(frame({ stage: 'delta', text: '简历清洗' }))
    const cut = bytes.indexOf(0xe7) + 1 // inside the first character
    const events = await collect([bytes.slice(0, cut), bytes.slice(cut, cut + 7), bytes.slice(cut + 7)])
    expect(events).toEqual([{ stage: 'delta', text: '简历清洗' }])
  })

  it('splits two frames that arrive in one chunk and keeps the part of the third that is not complete yet', async () => {
    const third = frame({ stage: 'saved' })
    const events = await collect([frame({ stage: 'a' }) + frame({ stage: 'b' }) + third.slice(0, 9), third.slice(9)])
    expect(events.map((e) => e.stage)).toEqual(['a', 'b', 'saved'])
  })

  it('ignores the heartbeat comments and frames that are not events', async () => {
    const events = await collect([
      ': ping\n\n', frame({ stage: 'open' }), ': ping\n\n', 'data: not json\n\n', 'data:\n\n', 'data: {"no":"stage"}\n\n', 'data: [1]\n\n', frame({ stage: 'done' }),
    ])
    expect(events.map((e) => e.stage)).toEqual(['open', 'done'])
  })

  it('reads CRLF line ends, also when the pair is split between two chunks', async () => {
    const events = await collect(['data: {"stage":"a"}\r\n\r', '\ndata: {"stage":"b"}\r\n\r\n'])
    expect(events.map((e) => e.stage)).toEqual(['a', 'b'])
  })

  it('delivers a last frame the server did not end with a blank line', async () => {
    const events = await collect([frame({ stage: 'open' }), 'data: {"stage":"done"}'])
    expect(events.map((e) => e.stage)).toEqual(['open', 'done'])
  })

  it('accepts "data:" without the space after the colon', async () => {
    expect(await collect(['data:{"stage":"open"}\n\n'])).toEqual([{ stage: 'open' }])
  })
})

describe('postSSE request', () => {
  it('sends JSON with the bearer token for an object body, and no body when there is none', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async () => streamResponse([frame({ stage: 'done' })]))
    await postSSE('/api/a', { x: 1 }, () => {})
    await postSSE('/api/b', undefined, () => {})
    const [, a] = fetchSpy.mock.calls[0]
    const [, b] = fetchSpy.mock.calls[1]
    expect(fetchSpy.mock.calls[0][0]).toBe('/api/a')
    expect(a?.method).toBe('POST')
    expect(a?.body).toBe('{"x":1}')
    expect(a?.headers).toMatchObject({ Authorization: 'Bearer tok-1', 'Content-Type': 'application/json' })
    expect(b?.body).toBeUndefined()
    expect(b?.headers).not.toHaveProperty('Content-Type')
  })

  it('sends a FormData as it is, without a Content-Type (the browser adds the multipart boundary)', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async () => streamResponse([]))
    const form = new FormData()
    form.append('file', new Blob(['x']), 'a.txt')
    await postSSE('/api/upload', form, () => {})
    const init = fetchSpy.mock.calls[0][1]
    expect(init?.body).toBe(form)
    expect(init?.headers).not.toHaveProperty('Content-Type')
  })

  it('sends no Authorization header when nobody is signed in', async () => {
    localStorage.removeItem('access_token')
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async () => streamResponse([]))
    await postSSE('/api/x', undefined, () => {})
    expect(fetchSpy.mock.calls[0][1]?.headers).not.toHaveProperty('Authorization')
  })
})

describe('postSSE failures', () => {
  it('refreshes the token on a 401 and sends the request once more with the new one', async () => {
    const refresh = vi.spyOn(client, 'refreshAccessToken').mockResolvedValue('tok-2')
    const fetchSpy = vi.spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(new Response('{}', { status: 401 }))
      .mockResolvedValueOnce(streamResponse([frame({ stage: 'done' })]))
    const events: StreamEvent[] = []
    await postSSE('/api/x', undefined, (e) => events.push(e))
    expect(refresh).toHaveBeenCalledTimes(1)
    expect(fetchSpy).toHaveBeenCalledTimes(2)
    expect(fetchSpy.mock.calls[1][1]?.headers).toMatchObject({ Authorization: 'Bearer tok-2' })
    expect(events).toEqual([{ stage: 'done' }])
  })

  it('does not retry more than once: a second 401 is the error', async () => {
    vi.spyOn(client, 'refreshAccessToken').mockResolvedValue('tok-2')
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async () => new Response('{"success":false,"error":{"code":"AUTH_REQUIRED"}}', { status: 401 }))
    await expect(postSSE('/api/x', undefined, () => {})).rejects.toMatchObject({ response: { status: 401 } })
    expect(fetchSpy).toHaveBeenCalledTimes(2)
  })

  it('fails with the status of the refusal when there is no refresh token', async () => {
    vi.spyOn(client, 'refreshAccessToken').mockResolvedValue(null)
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response('{}', { status: 401 }))
    await expect(postSSE('/api/x', undefined, () => {})).rejects.toBeInstanceOf(SSEHttpError)
    expect(fetchSpy).toHaveBeenCalledTimes(1)
  })

  it('carries the error envelope of a refusal before the stream, in the shape errorMessage reads from an axios error', async () => {
    const envelope = { success: false, error: { code: 'RECRUIT_FILE_TOO_LARGE', message: 'x', details: { max_mb: 20 } } }
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(JSON.stringify(envelope), { status: 413 }))
    const err = await postSSE('/api/x', undefined, () => {}).catch((e: unknown) => e)
    expect(err).toBeInstanceOf(SSEHttpError)
    expect((err as SSEHttpError).response).toEqual({ status: 413, data: envelope })
  })

  it('still fails with the status when the refusal has no JSON body (a proxy page)', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response('<html>502</html>', { status: 502 }))
    await expect(postSSE('/api/x', undefined, () => {})).rejects.toMatchObject({ response: { status: 502, data: null } })
  })

  it('passes a network failure on', async () => {
    vi.spyOn(globalThis, 'fetch').mockRejectedValue(new TypeError('Failed to fetch'))
    await expect(postSSE('/api/x', undefined, () => {})).rejects.toThrow('Failed to fetch')
  })

  it('rejects when the connection drops in the middle of the stream, after the frames that arrived', async () => {
    let pulls = 0
    const body = new ReadableStream<Uint8Array>({
      pull(controller) {
        // an error raised at once would discard what is queued: the failure comes on the second read
        if (pulls++ === 0) controller.enqueue(enc.encode(frame({ stage: 'open' })))
        else controller.error(new TypeError('network error'))
      },
    })
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(body, { status: 200 }))
    const events: StreamEvent[] = []
    await expect(postSSE('/api/x', undefined, (e) => events.push(e))).rejects.toThrow('network error')
    expect(events.map((e) => e.stage)).toEqual(['open'])
  })

  it('hands the abort signal to fetch', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async () => streamResponse([]))
    const ctl = new AbortController()
    await postSSE('/api/x', undefined, () => {}, ctl.signal)
    expect(fetchSpy.mock.calls[0][1]?.signal).toBe(ctl.signal)
  })
})
