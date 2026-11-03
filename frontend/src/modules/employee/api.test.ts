import { afterEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '@/api/client'
import { employeeApi } from './api'

afterEach(() => vi.restoreAllMocks())

describe('employeeApi.uploadDisciplineAttachment', () => {
  it('posts the file as multipart form data, named so the JSON default header does not turn it into JSON', async () => {
    const post = vi.spyOn(apiClient, 'post').mockResolvedValue({ success: true })
    const file = new File(['%PDF-'], 'a.pdf', { type: 'application/pdf' })
    await employeeApi.uploadDisciplineAttachment(7, 3, file)
    const [url, body, config] = post.mock.calls[0]
    expect(url).toBe('/api/employees/7/discipline-records/3/attachments')
    expect(body).toBeInstanceOf(FormData)
    expect((body as FormData).get('file')).toBe(file)
    expect(config?.headers).toMatchObject({ 'Content-Type': 'multipart/form-data' })
  })
})
