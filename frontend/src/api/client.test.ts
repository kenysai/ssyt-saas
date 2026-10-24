import axios, { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { apiClient, refreshAccessToken } from './client'

const original = apiClient.defaults.adapter

// The server side of these tests: a request carrying `fresh` is answered, any other is an expired token.
function serverAccepting(fresh: string, onExpired?: (config: InternalAxiosRequestConfig) => void) {
  const seen: string[] = []
  apiClient.defaults.adapter = async (config) => {
    const auth = String(config.headers.Authorization)
    seen.push(`${config.url} ${auth}`)
    if (auth === `Bearer ${fresh}`) return { data: { success: true, data: config.url }, status: 200, statusText: 'OK', headers: {}, config }
    onExpired?.(config)
    throw new AxiosError('expired', 'ERR_BAD_REQUEST', config, null, { data: {}, status: 401, statusText: 'Unauthorized', headers: {}, config })
  }
  return seen
}

const refreshAnswer = (access: string, ms = 10) => () =>
  new Promise((resolve) => setTimeout(() => resolve({ data: { success: true, data: { access_token: access } } }), ms))

beforeEach(() => {
  localStorage.setItem('access_token', 'old')
  localStorage.setItem('refresh_token', 'refresh-1')
  vi.stubGlobal('location', { ...window.location, href: '/' })
})
afterEach(() => {
  apiClient.defaults.adapter = original
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  localStorage.clear()
})

describe('refreshing the access token', () => {
  it('refreshes once when several requests meet the expired token at the same time, and every one is sent again with the new token', async () => {
    const post = vi.spyOn(axios, 'post').mockImplementation(refreshAnswer('new') as never)
    const seen = serverAccepting('new')

    const results = await Promise.all([apiClient.get('/a'), apiClient.get('/b'), apiClient.get('/c')])

    expect(post).toHaveBeenCalledTimes(1)
    expect(post).toHaveBeenCalledWith(expect.stringContaining('/api/auth/refresh'), { refresh_token: 'refresh-1' })
    expect(results).toEqual([{ success: true, data: '/a' }, { success: true, data: '/b' }, { success: true, data: '/c' }])
    expect(seen.filter((s) => s.endsWith('Bearer new')).sort()).toEqual(['/a Bearer new', '/b Bearer new', '/c Bearer new'])
    expect(localStorage.getItem('access_token')).toBe('new')
  })

  it('can refresh again later: one refresh does not stand for all the ones after it', async () => {
    const post = vi.spyOn(axios, 'post').mockImplementationOnce(refreshAnswer('new-1') as never).mockImplementationOnce(refreshAnswer('new-2') as never)
    serverAccepting('new-1')
    await apiClient.get('/a')
    expect(post).toHaveBeenCalledTimes(1)

    serverAccepting('new-2') // the token of the first refresh expires in turn
    await apiClient.get('/b')
    expect(post).toHaveBeenCalledTimes(2)
    expect(localStorage.getItem('access_token')).toBe('new-2')
  })

  it('does not refresh for a request that was sent with a token which another request has replaced meanwhile', async () => {
    const post = vi.spyOn(axios, 'post').mockImplementation(refreshAnswer('never-asked') as never)
    // the request leaves with "old"; before the server answers, a refresh somewhere else has stored "new"
    const seen = serverAccepting('new', () => localStorage.setItem('access_token', 'new'))

    await expect(apiClient.get('/a')).resolves.toEqual({ success: true, data: '/a' })

    expect(post).not.toHaveBeenCalled()
    expect(seen).toEqual(['/a Bearer old', '/a Bearer new'])
  })

  it('fails every waiting request, once, and leaves the session, when the refresh is refused', async () => {
    const post = vi.spyOn(axios, 'post').mockImplementation(() => new Promise((_, reject) => setTimeout(() => reject(new Error('refused')), 10)) as never)
    serverAccepting('never')

    const results = await Promise.allSettled([apiClient.get('/a'), apiClient.get('/b'), apiClient.get('/c')])

    expect(post).toHaveBeenCalledTimes(1)
    expect(results.map((r) => r.status)).toEqual(['rejected', 'rejected', 'rejected'])
    expect(localStorage.getItem('access_token')).toBeNull()
    expect(localStorage.getItem('refresh_token')).toBeNull()
    expect(window.location.href).toBe('/login')
  })

  it('returns null without asking the server when there is no refresh token', async () => {
    localStorage.removeItem('refresh_token')
    const post = vi.spyOn(axios, 'post')
    await expect(refreshAccessToken()).resolves.toBeNull()
    expect(post).not.toHaveBeenCalled()
  })

  it('does not retry a request more than once: a second 401 is the error', async () => {
    vi.spyOn(axios, 'post').mockImplementation(refreshAnswer('still-bad') as never)
    serverAccepting('never-accepted')
    await expect(apiClient.get('/a')).rejects.toMatchObject({ response: { status: 401 } })
  })
})
