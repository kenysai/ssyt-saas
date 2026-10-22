import { apiBaseURL, refreshAccessToken } from './client'

// One frame of a server-sent event stream the recruitment API writes: `data: {json}`, every frame with a `stage`.
// The shapes of the stages of each stream are described next to the calls that use them (modules/recruit/api.ts).
export interface StreamEvent {
  stage: string
  [key: string]: unknown
}

// A request that was refused before the stream opened (a 400, 403, 409, 413 ...): it carries the response the same
// way an axios error does, so the code of the server's error envelope is read by the one helper that words errors
// (errorMessage) whichever way the call was made. Its own text is never shown to anybody.
export class SSEHttpError extends Error {
  response: { status: number; data: unknown }

  constructor(status: number, data: unknown) {
    super(`SSE request failed: ${status}`)
    this.name = 'SSEHttpError'
    this.response = { status, data }
  }
}

// The payload of one frame: its `data:` lines joined, parsed. A comment frame (": ping" heartbeat), a frame without
// data and a frame that is not JSON give undefined - none of them is an event.
function eventOf(frame: string): StreamEvent | undefined {
  const data = frame
    .split('\n')
    .filter((line) => line.startsWith('data:'))
    .map((line) => line.slice(5).replace(/^ /, ''))
    .join('\n')
  if (!data.trim()) return undefined
  try {
    const event: unknown = JSON.parse(data)
    return event && typeof event === 'object' && typeof (event as StreamEvent).stage === 'string' ? (event as StreamEvent) : undefined
  } catch {
    return undefined
  }
}

// POSTs and reads the answer as a stream of events, calling onEvent for each frame as it arrives. fetch, not axios:
// the answer is read while it is being written, and EventSource cannot POST. Like apiClient it sends the bearer token
// and, on a 401, refreshes it and sends the request once more. A FormData body goes as multipart (the browser sets the
// boundary, so no Content-Type is given); any other body is JSON. The returned promise settles when the stream
// ends; it rejects with an SSEHttpError when the server refused the request before the stream, with the network's
// own error when the connection failed, and with an AbortError when the signal was aborted.
export async function postSSE<E extends StreamEvent = StreamEvent>(
  path: string,
  body: FormData | object | undefined,
  onEvent: (event: E) => void,
  signal?: AbortSignal,
): Promise<void> {
  const send = (token: string | null) => {
    const headers: Record<string, string> = { Accept: 'text/event-stream' }
    let payload: BodyInit | undefined
    if (body instanceof FormData) {
      payload = body
    } else if (body !== undefined) {
      headers['Content-Type'] = 'application/json'
      payload = JSON.stringify(body)
    }
    if (token) headers.Authorization = `Bearer ${token}`
    return fetch(`${apiBaseURL}${path}`, { method: 'POST', headers, body: payload, signal })
  }

  let res = await send(localStorage.getItem('access_token'))
  if (res.status === 401) {
    const refreshed = await refreshAccessToken()
    if (refreshed) res = await send(refreshed)
  }
  if (!res.ok || !res.body) {
    throw new SSEHttpError(res.status, await res.json().catch(() => null))
  }

  const reader = res.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  const deliver = (frame: string) => {
    const event = eventOf(frame)
    if (event) onEvent(event as E)
  }
  try {
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      // Frames end in a blank line. A "\r\n" that is cut between two chunks is whole again after the next one.
      buffer = (buffer + decoder.decode(value, { stream: true })).replace(/\r\n/g, '\n')
      const frames = buffer.split('\n\n')
      buffer = frames.pop() ?? ''
      frames.forEach(deliver)
    }
    buffer += decoder.decode()
    // A last frame the server did not end with a blank line still counts.
    if (buffer.trim()) deliver(buffer.replace(/\r\n/g, '\n'))
  } catch (err) {
    reader.cancel().catch(() => undefined)
    throw err
  }
}
