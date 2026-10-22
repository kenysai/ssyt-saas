import { afterEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '@/api/client'
import { batchApi, candidateApi, recruitSettingsApi } from './api'
import { apiErrorBody } from './utils'

afterEach(() => vi.restoreAllMocks())

describe('candidateApi.downloadResume', () => {
  it('hands the bytes to the browser as a download under the stored file name, with the token on the request', async () => {
    const get = vi.spyOn(apiClient, 'get').mockResolvedValue(new Blob(['pdf']) as never)
    URL.createObjectURL = vi.fn(() => 'blob:x')
    URL.revokeObjectURL = vi.fn()
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      expect(this.download).toBe('张三.pdf')
      expect(this.href).toBe('blob:x')
    })
    await candidateApi.downloadResume(4, '张三.pdf')
    expect(get).toHaveBeenCalledWith('/api/candidates/4/resume-file', expect.objectContaining({ responseType: 'blob' }))
    expect(click).toHaveBeenCalledOnce()
    expect(document.querySelector('a[download]')).toBeNull() // the helper link is removed again
  })

  it('names the file after the candidate when no name is stored', async () => {
    vi.spyOn(apiClient, 'get').mockResolvedValue(new Blob(['x']) as never)
    URL.createObjectURL = vi.fn(() => 'blob:x')
    const names: string[] = []
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) { names.push(this.download) })
    await candidateApi.downloadResume(9, null)
    expect(names).toEqual(['resume-9'])
  })

  it('turns the error answer (which a blob request hands over as a Blob) back into the error envelope, so its code can be worded', async () => {
    const body = new Blob([JSON.stringify({ success: false, error: { code: 'RECRUIT_RESUME_FILE_NOT_FOUND', message: 'x' } })])
    vi.spyOn(apiClient, 'get').mockRejectedValue(Object.assign(new Error('x'), { response: { status: 404, data: body } }))
    const err = await candidateApi.downloadResume(4, 'a.pdf').catch((e: unknown) => e)
    expect(apiErrorBody(err)?.code).toBe('RECRUIT_RESUME_FILE_NOT_FOUND')
  })

  it('does not throw while reading an error body that is not JSON', async () => {
    vi.spyOn(apiClient, 'get').mockRejectedValue(Object.assign(new Error('x'), { response: { status: 502, data: new Blob(['<html>bad gateway</html>']) } }))
    const err = await candidateApi.downloadResume(4, 'a.pdf').catch((e: unknown) => e)
    expect(apiErrorBody(err)).toBeUndefined()
  })
})

describe('the calls of the intake', () => {
  it('sends a batch as one long multipart request (no 10 second limit) and polls its progress by task id', async () => {
    const post = vi.spyOn(apiClient, 'post').mockResolvedValue({ success: true, data: {} } as never)
    const get = vi.spyOn(apiClient, 'get').mockResolvedValue({ success: true, data: {} } as never)
    const form = new FormData()
    await batchApi.upload(form)
    expect(post).toHaveBeenCalledWith('/api/resume/batch-upload', form, expect.objectContaining({ timeout: expect.any(Number) }))
    expect((post.mock.calls[0][2] as { timeout: number }).timeout).toBeGreaterThan(60_000)
    // the default JSON content type of apiClient would make axios send the form as a JSON object without the files
    expect((post.mock.calls[0][2] as { headers: Record<string, string> }).headers['Content-Type']).toBe('multipart/form-data')
    await batchApi.progress('abc123')
    expect(get).toHaveBeenCalledWith('/api/resume/batch-progress/abc123')
  })

  it('reads, saves and resets a setting by its key', async () => {
    const put = vi.spyOn(apiClient, 'put').mockResolvedValue({ success: true, data: {} } as never)
    const del = vi.spyOn(apiClient, 'delete').mockResolvedValue({ success: true, data: {} } as never)
    const get = vi.spyOn(apiClient, 'get').mockResolvedValue({ success: true, data: {} } as never)
    await recruitSettingsApi.get()
    await recruitSettingsApi.set('ai_vision_model', 'v-1')
    await recruitSettingsApi.reset('ai_vision_model')
    expect(get).toHaveBeenCalledWith('/api/recruit/settings')
    expect(put).toHaveBeenCalledWith('/api/recruit/settings/ai_vision_model', { value: 'v-1' })
    expect(del).toHaveBeenCalledWith('/api/recruit/settings/ai_vision_model')
  })

  it('reanalyzes by a POST without a body', async () => {
    const post = vi.spyOn(apiClient, 'post').mockResolvedValue({ success: true, data: {} } as never)
    await candidateApi.reanalyze(4)
    expect(post).toHaveBeenCalledWith('/api/candidates/4/reanalyze')
  })
})

// What axios really does with a FormData body, through its own request transform and not a mock: the unit tests above
// only see the arguments, which is how a body that went out as JSON went unnoticed.
describe('the batch upload through axios', () => {
  it('keeps the files in the request body instead of turning the form into JSON', async () => {
    let sent: unknown
    const adapter = (config: { data: unknown; headers: { get: (n: string) => unknown } }) => {
      sent = config.data
      return Promise.resolve({ data: { success: true, data: {} }, status: 201, statusText: 'Created', headers: {}, config })
    }
    const form = new FormData()
    form.append('job_id', '7')
    form.append('files', new File(['x'], 'a.pdf'))
    // a client with the defaults of apiClient and a recording adapter
    const { default: axios } = await import('axios')
    const client = axios.create({ headers: { 'Content-Type': 'application/json' }, adapter: adapter as never })
    await client.post('/x', form, { headers: { 'Content-Type': 'multipart/form-data' } })
    expect(sent).toBeInstanceOf(FormData)
    // and the default without the named type is what went wrong
    await client.post('/x', form)
    expect(typeof sent).toBe('string')
  })
})
