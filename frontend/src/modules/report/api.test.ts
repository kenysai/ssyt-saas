import { beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('@/api/client', () => ({
  apiClient: { get: vi.fn() },
  apiBaseURL: '',
  refreshAccessToken: vi.fn(),
}))

import { apiClient } from '@/api/client'
import { reportApi } from './api'

const get = vi.mocked(apiClient.get)

describe('reportApi.getAllPages', () => {
  beforeEach(() => get.mockReset())

  it('fetches a single page when total_pages is 1', async () => {
    get.mockResolvedValueOnce({ success: true, data: { items: [1, 2], total_pages: 1 } })
    expect(await reportApi.getAllPages<number>('/x')).toEqual([1, 2])
    expect(get).toHaveBeenCalledTimes(1)
    expect(get.mock.calls[0][1]).toEqual({ params: { page: 1, page_size: 100 } })
  })

  it('fetches every remaining page and keeps order', async () => {
    for (const page of [1, 2, 3]) {
      get.mockResolvedValueOnce({ success: true, data: { items: [page * 10, page * 10 + 1], total_pages: 3 } })
    }
    expect(await reportApi.getAllPages<number>('/x', { month: '2026-01' })).toEqual([10, 11, 20, 21, 30, 31])
    expect(get).toHaveBeenCalledTimes(3)
    expect(get.mock.calls[2][1]).toEqual({ params: { month: '2026-01', page: 3, page_size: 100 } })
  })
})
