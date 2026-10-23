import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, type TimelineItem } from '../api'
import { CandidateTimeline } from './CandidateTimeline'

const ev = (id: number, over: Partial<TimelineItem>): TimelineItem => ({
  id, candidate_id: 1, event_type: '沟通备注', content: `event ${id}`, from_value: null, to_value: null,
  operator_user_id: null, operator_name: null, created_at: new Date().toISOString(), ...over,
})

const events: TimelineItem[] = [
  ev(1, { content: 'my note', operator_user_id: 'me', operator_name: 'Me' }),
  ev(2, { content: 'their note', operator_user_id: 'other', operator_name: 'Other' }),
  ev(3, { content: 'system note', operator_user_id: null }),
  ev(4, { event_type: '状态变更', content: '', from_value: '待审', to_value: '待约面', operator_user_id: 'me', operator_name: 'Me' }),
  ev(5, { event_type: 'Offer已发出', content: 'sent', operator_user_id: 'me' }),
]

const as = (roles: string[]) => useAuthStore.setState({ user: { user_id: 'me', name: 'Me', roles } })

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ user: null })
})

const show = (canEdit = true) => {
  vi.spyOn(candidateApi, 'timeline').mockResolvedValue({ success: true, data: events })
  renderWithProviders(<CandidateTimeline candidateId={1} canEdit={canEdit} />)
}
const row = async (text: string) => (await screen.findByText(text)).closest('[data-testid="timeline-event"]') as HTMLElement

describe('CandidateTimeline', () => {
  it('offers delete on your own notes only, and on every note to an administrator', async () => {
    as(['hr'])
    show()
    expect(within(await row('my note')).getByRole('button', { name: '删除' })).toBeInTheDocument()
    expect(within(await row('their note')).queryByRole('button', { name: '删除' })).not.toBeInTheDocument()
    expect(within(await row('system note')).queryByRole('button', { name: '删除' })).not.toBeInTheDocument()
  })

  it('lets an administrator delete anyone\'s note, but never a system event', async () => {
    as(['admin'])
    show()
    expect(within(await row('their note')).getByRole('button', { name: '删除' })).toBeInTheDocument()
    expect(within(await row('system note')).getByRole('button', { name: '删除' })).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: '删除' })).toHaveLength(3) // the three notes, not the status change or the offer
  })

  it('shows no way to write or delete for someone who may only view', async () => {
    as(['admin'])
    show(false)
    await row('my note')
    expect(screen.queryByRole('button', { name: '删除' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '保存备注' })).not.toBeInTheDocument()
  })

  it('shows a status change as from -> to, and an event type it does not know by its own name', async () => {
    as(['hr'])
    show()
    const status = (await screen.findAllByTestId('timeline-event'))[3]
    expect(within(status).getByText('待审')).toBeInTheDocument()
    expect(within(status).getByText('待约面')).toBeInTheDocument()
    expect(await screen.findByText('Offer已发出')).toBeInTheDocument()
  })

  it('saves a note with the button and with Ctrl+Enter, and not an empty one', async () => {
    as(['hr'])
    show()
    const add = vi.spyOn(candidateApi, 'addNote').mockResolvedValue({ success: true, data: events[0] })
    await row('my note')
    const save = screen.getByRole('button', { name: '保存备注' })
    expect(save).toBeDisabled()
    const box = screen.getByLabelText('备注')
    await userEvent.type(box, '   ')
    expect(save).toBeDisabled()
    await userEvent.clear(box)
    await userEvent.type(box, ' first ')
    await userEvent.click(save)
    await waitFor(() => expect(add).toHaveBeenCalledWith(1, 'first'))
    await userEvent.type(box, 'second{Control>}{Enter}{/Control}')
    await waitFor(() => expect(add).toHaveBeenCalledWith(1, 'second'))
  })

  it('asks before deleting a note, then deletes it', async () => {
    as(['hr'])
    show()
    const del = vi.spyOn(candidateApi, 'removeNote').mockResolvedValue({ success: true, data: null })
    await userEvent.click(within(await row('my note')).getByRole('button', { name: '删除' }))
    expect(del).not.toHaveBeenCalled()
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: '删除' }))
    await waitFor(() => expect(del).toHaveBeenCalledWith(1, 1))
  })

  it('words the interviewer\'s answer by its own name, not as a note, and shows what it says', async () => {
    as(['hr'])
    vi.spyOn(candidateApi, 'timeline').mockResolvedValue({
      success: true,
      data: [ev(7, { event_type: '面试官反馈已提交', content: '第 1 轮 · 王成龙 · 已通过反馈链接提交评价（建议：通过）', operator_user_id: null })],
    })
    renderWithProviders(<CandidateTimeline candidateId={1} canEdit />)
    const event = await row('第 1 轮 · 王成龙 · 已通过反馈链接提交评价（建议：通过）')
    expect(within(event).getByText('面试官反馈已提交')).toBeInTheDocument()
    expect(within(event).queryByRole('button', { name: '删除' })).not.toBeInTheDocument() // a system event, never deleted by hand
  })

  it('words the three exam events by their own names and icons, as system events that are never deleted by hand', async () => {
    as(['hr'])
    vi.spyOn(candidateApi, 'timeline').mockResolvedValue({
      success: true,
      data: [
        ev(8, { event_type: '笔试链接已发送', content: '笔试链接已生成（中级，8 题）', operator_user_id: 'me' }),
        ev(9, { event_type: '笔试已交卷', content: '候选人已通过笔试链接交卷', operator_user_id: null }),
        ev(10, { event_type: '笔试已判卷', content: '笔试判卷完成：72 分 · 推荐进面', operator_user_id: 'me' }),
      ],
    })
    renderWithProviders(<CandidateTimeline candidateId={1} canEdit />)
    for (const [label, content] of [['笔试链接已发送', '笔试链接已生成（中级，8 题）'], ['笔试已交卷', '候选人已通过笔试链接交卷'], ['笔试已判卷', '笔试判卷完成：72 分 · 推荐进面']]) {
      const event = await row(content)
      expect(within(event).getByText(label)).toBeInTheDocument()
      expect(within(event).queryByRole('button', { name: '删除' })).not.toBeInTheDocument()
    }
  })
})
