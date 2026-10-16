import { afterEach, describe, expect, it } from 'vitest'
import type { InternalAxiosRequestConfig } from 'axios'
import { apiClient } from '@/api/client'
import { auditApi } from './api'

// The real apiClient (interceptors included) with the network replaced by an adapter.
const original = apiClient.defaults.adapter
afterEach(() => { apiClient.defaults.adapter = original })

function answer(headers: Record<string, string>, seen?: (c: InternalAxiosRequestConfig) => void) {
  apiClient.defaults.adapter = async (config) => {
    seen?.(config as InternalAxiosRequestConfig)
    return { data: new Blob(['id,occurred_at\n1,2026-10-16']), status: 200, statusText: 'OK', headers, config }
  }
}

describe('auditApi.exportCsv', () => {
  it('reads the truncation header even though apiClient hands back only the body', async () => {
    answer({ 'x-audit-truncated': 'true' })
    const res = await auditApi.exportCsv({ from: 'a', to: 'b' })
    expect(res.truncated).toBe(true)
    expect(await res.blob.text()).toContain('id,occurred_at')
  })

  it('is not truncated without the header, asks for a blob and sends the filter', async () => {
    let seen: InternalAxiosRequestConfig | undefined
    answer({}, (c) => { seen = c })
    const res = await auditApi.exportCsv({ from: 'a', to: 'b', category: 'auth' })
    expect(res.truncated).toBe(false)
    expect(seen?.url).toBe('/api/audit/export')
    expect(seen?.responseType).toBe('blob')
    expect(seen?.params).toEqual({ from: 'a', to: 'b', category: 'auth' })
  })

  it('does not carry a truncation from one export to the next', async () => {
    answer({ 'x-audit-truncated': 'true' })
    expect((await auditApi.exportCsv({})).truncated).toBe(true)
    answer({})
    expect((await auditApi.exportCsv({})).truncated).toBe(false)
  })
})

describe('auditApi.get', () => {
  it('passes occurred_at so the server reads one partition', async () => {
    let seen: InternalAxiosRequestConfig | undefined
    apiClient.defaults.adapter = async (config) => {
      seen = config as InternalAxiosRequestConfig
      return { data: { success: true, data: {} }, status: 200, statusText: 'OK', headers: {}, config }
    }
    await auditApi.get(7, '2026-10-16T08:30:15.123456Z')
    expect(seen?.url).toBe('/api/audit/events/7')
    expect(seen?.params).toEqual({ occurred_at: '2026-10-16T08:30:15.123456Z' })
  })
})
