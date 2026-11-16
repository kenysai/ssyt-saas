import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, type CandidateListItem } from '../api'
import { TrashPage } from './TrashPage'

const row = { id: 7, name: '张三', phone: '13800000000', current_status: '待审', analysis_status: 'none', ai_match_score: 0, job_title: null, base_city: '', deleted_at: '2026-10-01T00:00:00Z', has_active_duplicate: false, reserve_tags: null } as unknown as CandidateListItem

const apiError = (body: object) => Object.assign(new Error('Request failed'), { response: { status: 409, data: { success: false, error: body } } })

beforeEach(() => {
  useAuthStore.setState({ permissions: ['recruit:view', 'recruit:edit'], user: { user_id: 'u', name: 'u', roles: [] } })
  vi.spyOn(candidateApi, 'trash').mockResolvedValue({ success: true, data: { items: [row], total: 1, page: 1, page_size: 20 } } as never)
})
afterEach(() => vi.restoreAllMocks())

async function restoreFirstRow() {
  renderWithProviders(<TrashPage />)
  await userEvent.click(await screen.findByRole('button', { name: '还原 张三' }))
  await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '还原' }))
}

// The name of an antd dialog is its title; jsdom hands every antd control the same id, so the title is looked up
// inside the dialog rather than through the dialog's name.
const dialogTitleIn = async (title: string) => (await screen.findByText(title)).closest('[role="dialog"]') as HTMLElement

describe('TrashPage restore conflict', () => {
  it('names the holder of the phone number when the server does', async () => {
    vi.spyOn(candidateApi, 'restore').mockRejectedValue(
      apiError({ code: 'RECRUIT_PHONE_TAKEN', message: '手机号已被占用', details: { conflict: { id: 9, name: '李四', phone: '13800000000' } } }),
    )
    await restoreFirstRow()
    const dialog = await dialogTitleIn('还原冲突')
    expect(within(dialog).getByText('手机号 13800000000 已被候选人「李四」(ID=9) 占用')).toBeInTheDocument()
  })

  it('shows the generic wording, and nothing undefined, when the holder is outside the data scope and the server sends no details', async () => {
    vi.spyOn(candidateApi, 'restore').mockRejectedValue(apiError({ code: 'RECRUIT_PHONE_TAKEN', message: '还原失败：该手机号已被占用' }))
    await restoreFirstRow()
    const dialog = await dialogTitleIn('还原冲突')
    expect(within(dialog).getByText('该手机号已被占用')).toBeInTheDocument()
    expect(dialog.textContent).not.toMatch(/undefined|null|ID=/)
  })
})
