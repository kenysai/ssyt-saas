import { afterEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '@/api/client'
import * as sse from '@/api/sse'
import { examApi, examPublicApi, examSettingsApi } from './examApi'

afterEach(() => vi.restoreAllMocks())

const spyAll = () => ({
  get: vi.spyOn(apiClient, 'get').mockResolvedValue({ success: true, data: null }),
  post: vi.spyOn(apiClient, 'post').mockResolvedValue({ success: true, data: null }),
  put: vi.spyOn(apiClient, 'put').mockResolvedValue({ success: true, data: null }),
  del: vi.spyOn(apiClient, 'delete').mockResolvedValue({ success: true, data: null }),
})

describe('the HR exam calls', () => {
  it('go to the exams of the candidate', async () => {
    const api = spyAll()
    await examApi.list(7)
    await examApi.send(7, 3)
    await examApi.send(7, 3, true)
    await examApi.review(7, 3, { questions: { 3: { got: 5 }, 4: null }, recommendation: '谨慎' })
    await examApi.remove(7, 3)
    expect(api.get).toHaveBeenCalledWith('/api/candidates/7/exams')
    expect(api.post.mock.calls).toEqual([['/api/candidates/7/exams/3/send', {}], ['/api/candidates/7/exams/3/send', { force: true }]])
    expect(api.put).toHaveBeenCalledWith('/api/candidates/7/exams/3/review', { questions: { 3: { got: 5 }, 4: null }, recommendation: '谨慎' })
    expect(api.del).toHaveBeenCalledWith('/api/candidates/7/exams/3')
  })

  it('go to the interview questions of the candidate, the removal by index with the question in the body', async () => {
    const api = spyAll()
    await examApi.addInterviewQuestion(7, '问题', '笔试')
    await examApi.removeInterviewQuestion(7, 2, '问题')
    expect(api.post).toHaveBeenCalledWith('/api/candidates/7/interview-questions', { question: '问题', source: '笔试' })
    expect(api.del).toHaveBeenCalledWith('/api/candidates/7/interview-questions/2', { data: { question: '问题' } })
  })

  it('stream the making and the grading of a paper', async () => {
    const stream = vi.spyOn(sse, 'postSSE').mockResolvedValue(undefined)
    const onEvent = vi.fn()
    const ctl = new AbortController()
    await examApi.generateStream(7, { difficulty: '高级' }, onEvent, ctl.signal)
    await examApi.gradeStream(7, 3, onEvent, ctl.signal)
    expect(stream.mock.calls[0]).toEqual(['/api/candidates/7/exams/generate', { difficulty: '高级' }, onEvent, ctl.signal])
    expect(stream.mock.calls[1]).toEqual(['/api/candidates/7/exams/3/grade', undefined, onEvent, ctl.signal])
  })
})

describe('the public exam link calls', () => {
  it('encode the token in the path, and never put an answer in an address', async () => {
    const api = spyAll()
    await examPublicApi.view('a/b?c')
    await examPublicApi.start('TOK')
    await examPublicApi.save('TOK', { answers: { 1: 'A' }, seq: 2, switch_count: 0, paste_count: 0, fullscreen_exits: 0, integrity: { pastes: [], switch_seconds: 0 } })
    await examPublicApi.submit('TOK', { answers: { 1: 'A' }, auto_submitted: false, switch_count: 0, paste_count: 0, fullscreen_exits: 0, integrity: { pastes: [], switch_seconds: 0 } })
    expect(api.get).toHaveBeenCalledWith('/api/exam-link/a%2Fb%3Fc')
    expect(api.post.mock.calls.map((c) => c[0])).toEqual(['/api/exam-link/TOK/start', '/api/exam-link/TOK/submit'])
    expect(api.put.mock.calls.map((c) => c[0])).toEqual(['/api/exam-link/TOK/answers'])
    for (const [url] of [...api.get.mock.calls, ...api.post.mock.calls, ...api.put.mock.calls]) expect(String(url)).not.toContain('answers=')
  })
})

describe('the exam settings calls', () => {
  it('write and reset one key of the recruitment settings', async () => {
    const api = spyAll()
    await examSettingsApi.set('exam_grader_mode', '1')
    await examSettingsApi.reset('exam_grader_mode')
    expect(api.put).toHaveBeenCalledWith('/api/recruit/settings/exam_grader_mode', { value: '1' })
    expect(api.del).toHaveBeenCalledWith('/api/recruit/settings/exam_grader_mode')
  })
})
