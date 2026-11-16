import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { poolApi } from '../api'
import { PoolEditDialog } from './PoolEditDialog'

const ok = <T,>(data: T) => ({ success: true, data }) as never
const apiError = (status: number, body: object) => Object.assign(new Error('Request failed'), { response: { status, data: { success: false, error: body } } })

const candidate = { id: 4, name: '张三', reserve_reason: '薪资未谈拢', reserve_direction: '前端', reserve_tags: ['React', 'Vue'], reserve_note: '沟通顺畅' }

afterEach(() => vi.restoreAllMocks())

const open = (over: Partial<typeof candidate> = {}) => {
  const onClose = vi.fn()
  const onSaved = vi.fn()
  renderWithProviders(<PoolEditDialog candidate={{ ...candidate, ...over } as never} onClose={onClose} onSaved={onSaved} />)
  return { onClose, onSaved }
}

describe('PoolEditDialog', () => {
  it('starts with what is stored and cannot save before anything changes', () => {
    open()
    expect(screen.getByLabelText(/^标签/)).toHaveValue('React, Vue')
    expect(screen.getByLabelText(/^备注/)).toHaveValue('沟通顺畅')
    expect(screen.getByRole('button', { name: '保存' })).toBeDisabled()
  })

  it('sends only the field that changed, and says it is saved', async () => {
    const edit = vi.spyOn(poolApi, 'edit').mockResolvedValue(ok({}))
    const { onClose, onSaved } = open()
    await userEvent.type(screen.getByLabelText(/^备注/), '，下季度再联系')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(edit).toHaveBeenCalledWith(4, { note: '沟通顺畅，下季度再联系' }))
    expect(await screen.findByText('储备信息已更新')).toBeInTheDocument()
    expect(onSaved).toHaveBeenCalled()
    expect(onClose).toHaveBeenCalled()
  })

  it('sends the tags as a list, and null for a field that was emptied (the server clears it)', async () => {
    const edit = vi.spyOn(poolApi, 'edit').mockResolvedValue(ok({}))
    open()
    const tags = screen.getByLabelText(/^标签/)
    await userEvent.clear(tags)
    await userEvent.type(tags, 'Go，K8s')
    await userEvent.clear(screen.getByLabelText(/^备注/))
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(edit).toHaveBeenCalledWith(4, { tags: ['Go', 'K8s'], note: null }))
  })

  it('keeps the dialog open and words the error by its code (not by the server text)', async () => {
    vi.spyOn(poolApi, 'edit').mockRejectedValue(apiError(400, { code: 'RECRUIT_NOT_IN_POOL', message: 'server wording' }))
    const { onClose } = open()
    await userEvent.type(screen.getByLabelText(/^备注/), '!')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('该候选人不在储备人才库中')).toBeInTheDocument()
    expect(onClose).not.toHaveBeenCalled()
    expect(screen.queryByText('server wording')).not.toBeInTheDocument()
  })

  it('names the field that is too long', async () => {
    vi.spyOn(poolApi, 'edit').mockRejectedValue(apiError(400, { code: 'RECRUIT_FIELD_TOO_LONG', message: 'x', details: { field: 'reserve_note', max: 2000 } }))
    open()
    await userEvent.type(screen.getByLabelText(/^备注/), '!')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText(/2000/)).toBeInTheDocument()
  })

  it('keeps a direction stored by an older version selectable', () => {
    open({ reserve_direction: '嵌入式' })
    // antd's combobox input carries no text: what the select shows sits next to it, inside the same select
    expect(screen.getByRole('combobox', { name: '方向' }).closest('.ant-select')).toHaveTextContent('嵌入式')
  })
})
