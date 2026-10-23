import { afterEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '@/api/client'
import { candidateEmployeeApi } from './api'

afterEach(() => vi.restoreAllMocks())

describe('candidateEmployeeApi', () => {
  it('uses the candidate endpoints', async () => {
    const get = vi.spyOn(apiClient, 'get').mockResolvedValue({ success: true, data: null })
    const post = vi.spyOn(apiClient, 'post').mockResolvedValue({ success: true, data: null })
    const del = vi.spyOn(apiClient, 'delete').mockResolvedValue({ success: true, data: null })
    await candidateEmployeeApi.link(4)
    await candidateEmployeeApi.draft(4)
    await candidateEmployeeApi.create(4, { name: '张三', confirm_duplicates: true, mark_onboarded: false, write_salary: false })
    await candidateEmployeeApi.join(4, { employee_id: 12, mark_onboarded: true })
    await candidateEmployeeApi.unlink(4)
    expect(get.mock.calls).toEqual([['/api/candidates/4/employee-link'], ['/api/candidates/4/employee-draft']])
    expect(post.mock.calls).toEqual([
      ['/api/candidates/4/create-employee', { name: '张三', confirm_duplicates: true, mark_onboarded: false, write_salary: false }],
      ['/api/candidates/4/link-employee', { employee_id: 12, mark_onboarded: true }],
    ])
    expect(del.mock.calls).toEqual([['/api/candidates/4/employee-link']])
  })
})
