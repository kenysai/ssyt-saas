import { afterEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '@/api/client'
import { offerApi, offerLinkApi, onboardingApi } from './api'

afterEach(() => vi.restoreAllMocks())

const spyAll = () => ({
  get: vi.spyOn(apiClient, 'get').mockResolvedValue({ success: true, data: null }),
  post: vi.spyOn(apiClient, 'post').mockResolvedValue({ success: true, data: null }),
  put: vi.spyOn(apiClient, 'put').mockResolvedValue({ success: true, data: null }),
  del: vi.spyOn(apiClient, 'delete').mockResolvedValue({ success: true, data: null }),
})

describe('the public link calls', () => {
  it('keep the phone digits in the body of every call that has them, never in the address, and use POST for them', async () => {
    const api = spyAll()
    await offerLinkApi.verify('TOK', '9012')
    await offerLinkApi.detail('TOK', '9012')
    await offerLinkApi.accept('TOK', '9012', 'data:image/png;base64,AA')
    await offerLinkApi.decline('TOK', '9012', '地点因素', '太远')
    expect(api.get).not.toHaveBeenCalled()
    expect(api.post.mock.calls).toEqual([
      ['/api/offer-link/TOK/verify', { phone4: '9012' }],
      ['/api/offer-link/TOK/detail', { phone4: '9012' }],
      ['/api/offer-link/TOK/accept', { phone4: '9012', signature_data: 'data:image/png;base64,AA' }],
      ['/api/offer-link/TOK/decline', { phone4: '9012', reason: '地点因素', note: '太远' }],
    ])
    for (const [url] of api.post.mock.calls) expect(url).not.toContain('9012')
  })

  it('asks for the masked number with a plain GET, and encodes the token in the path', async () => {
    const api = spyAll()
    await offerLinkApi.meta('a/b?c')
    expect(api.get).toHaveBeenCalledWith('/api/offer-link/a%2Fb%3Fc/meta')
  })
})

describe('the HR offer calls', () => {
  it('go to the offers of the candidate', async () => {
    const api = spyAll()
    await offerApi.list(7)
    await offerApi.create(7, { company_id: 1 })
    await offerApi.update(7, 3, { position: 'x' })
    await offerApi.remove(7, 3)
    await offerApi.send(7, 3)
    await offerApi.accept(7, 3)
    await offerApi.reject(7, 3, { reason: 'r', note: 'n', move_to_rejected: true })
    await offerApi.withdraw(7, 3)
    await offerApi.generateLink(7, 3)
    expect(api.get).toHaveBeenCalledWith('/api/candidates/7/offers')
    expect(api.put).toHaveBeenCalledWith('/api/candidates/7/offers/3', { position: 'x' })
    expect(api.del).toHaveBeenCalledWith('/api/candidates/7/offers/3')
    expect(api.post.mock.calls.map((c) => c[0])).toEqual([
      '/api/candidates/7/offers', '/api/candidates/7/offers/3/send', '/api/candidates/7/offers/3/accept', '/api/candidates/7/offers/3/reject',
      '/api/candidates/7/offers/3/withdraw', '/api/candidates/7/offers/3/generate-link',
    ])
    expect(api.post).toHaveBeenCalledWith('/api/candidates/7/offers/3/reject', { reason: 'r', note: 'n', move_to_rejected: true })
  })
})

describe('the overview call', () => {
  it('leaves out the filters that are empty', async () => {
    const api = spyAll()
    await onboardingApi.list({ keyword: '', risk: 'all', sort: 'date_asc', date_to: undefined, page: 1, page_size: 20 })
    expect(api.get).toHaveBeenCalledWith('/api/onboarding-overview', { params: { risk: 'all', sort: 'date_asc', page: 1, page_size: 20 } })
  })
})
