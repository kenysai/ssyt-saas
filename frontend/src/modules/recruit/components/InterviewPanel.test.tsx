import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { interviewApi, type CandidateDetail, type Interview } from '../api'
import { InterviewPanel } from './InterviewPanel'

const candidate = (over: Partial<CandidateDetail> = {}) =>
  ({ id: 5, name: '张三', job_title: 'PHP', project_team_name: '巴西支付', candidate_scope: 'pipeline', ...over }) as CandidateDetail

let seq = 0
const interview = (over: Partial<Interview> = {}): Interview => {
  seq += 1
  return {
    id: seq, candidate_id: 5, round_number: 1, appointment_time: '2026-10-14T02:00:00Z', interviewer_name: `面试官${seq}`, interviewer_user_id: null, interviewer_user_name: null,
    result: '待面试', technical_feedback: '', meeting_link: null, meeting_platform: null, job_id: 7, job_title: 'Java', project_team_name: '蚂蚁CMS', recorded_by_user_id: 'u1',
    recorded_by_name: 'HR', created_at: '2026-10-01T00:00:00Z', updated_at: '2026-10-01T00:00:00Z', has_feedback_token: false, feedback_token_expiry: null,
    feedback_submitted_at: null, ...over,
  }
}

const list = (items: Interview[]) => vi.spyOn(interviewApi, 'list').mockResolvedValue({ success: true, data: items })
const show = (c = candidate(), canEdit = true) => {
  vi.spyOn(interviewApi, 'interviewerOptions').mockResolvedValue({ success: true, data: [] })
  return renderWithProviders(<InterviewPanel candidate={c} canEdit={canEdit} />)
}

afterEach(() => vi.restoreAllMocks())

describe('InterviewPanel', () => {
  it('counts the interviews and how many are still waiting', async () => {
    const get = list([interview({ result: '待面试' }), interview({ result: '通过', round_number: 2 })])
    show()
    expect(await screen.findByText('面试记录 · 共 2 条')).toBeInTheDocument()
    expect(screen.getByText('1 场待面试')).toBeInTheDocument()
    expect(get).toHaveBeenCalledWith(5)
    expect(screen.getAllByTestId('interview-card')).toHaveLength(2)
  })

  it('invites to schedule the first interview when there is none', async () => {
    list([])
    show()
    expect(await screen.findByText('尚无面试记录。和候选人 / 面试官约好时间后，点击右上角【排面试】登记。')).toBeInTheDocument()
    expect(screen.queryByText(/场待面试/)).not.toBeInTheDocument()
  })

  it('names the vacancy of each group only when there is more than one, newest interview first within a group', async () => {
    list([
      interview({ id: 101, job_id: 7, job_title: 'Java', appointment_time: '2026-10-01T02:00:00Z', interviewer_name: 'A一面' }),
      interview({ id: 102, job_id: 8, job_title: 'Go', project_team_name: '支付', appointment_time: '2026-10-05T02:00:00Z', interviewer_name: 'B' }),
      interview({ id: 103, job_id: 7, job_title: 'Java', appointment_time: '2026-10-09T02:00:00Z', interviewer_name: 'A二面' }),
    ])
    show()
    await screen.findByText('面试记录 · 共 3 条')
    expect(screen.getByText('Java')).toBeInTheDocument()
    expect(screen.getByText('Go')).toBeInTheDocument()
    const order = screen.getAllByTestId('interview-card').map((c) => c.textContent?.match(/A二面|A一面|B(?!\w)/)?.[0])
    expect(order).toEqual(['A二面', 'A一面', 'B']) // the group of the latest interview first, newest first inside it, then the next group
  })

  it('does not name a group when all interviews are for one vacancy', async () => {
    list([interview({ job_title: 'Java' }), interview({ job_title: 'Java' })])
    show()
    await screen.findByText('面试记录 · 共 2 条')
    expect(screen.queryByText('Java')).not.toBeInTheDocument()
  })

  it('says that the list could not be loaded, and tries again on request', async () => {
    const get = vi.spyOn(interviewApi, 'list').mockRejectedValueOnce({ response: { status: 500 } }).mockResolvedValue({ success: true, data: [interview()] })
    show()
    expect(await screen.findByText('加载失败，服务器没有返回预期的数据，请稍后重试')).toBeInTheDocument()
    expect(screen.queryByText(/尚无面试记录/)).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('面试记录 · 共 1 条')).toBeInTheDocument()
    expect(get).toHaveBeenCalledTimes(2)
  })

  it('does not take an answer that is not a list for an empty list', async () => {
    vi.spyOn(interviewApi, 'list').mockResolvedValue({ success: true, data: { not: 'a list' } as never })
    show()
    expect(await screen.findByText('加载失败，服务器没有返回预期的数据，请稍后重试')).toBeInTheDocument()
    expect(screen.queryByText(/尚无面试记录/)).not.toBeInTheDocument()
  })

  it('schedules at one round above the highest, in a dialog', async () => {
    list([interview({ round_number: 1 }), interview({ round_number: 3 })])
    show()
    await userEvent.click(await screen.findByRole('button', { name: '排面试' }))
    expect(await screen.findByRole('dialog', { name: '排第 4 轮面试' })).toBeInTheDocument()
  })

  it('offers no scheduling to someone who may only view', async () => {
    list([interview()])
    show(candidate(), false)
    await screen.findByText('面试记录 · 共 1 条')
    expect(screen.queryByRole('button', { name: '排面试' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '编辑' })).not.toBeInTheDocument()
  })

  it('cannot schedule a candidate in the talent pool, and says why', async () => {
    list([])
    show(candidate({ candidate_scope: 'pool' }))
    expect(await screen.findByText('该候选人在储备人才库中，请先从储备库激活到岗位')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '排面试' })).not.toBeInTheDocument()
  })

  it('opens "edit" for a waiting interview, and the result form for a recorded one and for "record result"', async () => {
    list([interview({ id: 201, result: '待面试', interviewer_name: '等待中' }), interview({ id: 202, result: '通过', interviewer_name: '已通过', round_number: 2 })])
    show()
    await screen.findByText('面试记录 · 共 2 条')
    const card = (name: string) => screen.getAllByTestId('interview-card').find((c) => c.textContent?.includes(name))!

    await userEvent.click(within(card('等待中')).getByRole('button', { name: '编辑' }))
    expect(await screen.findByRole('dialog', { name: '编辑待面试' })).toBeInTheDocument()
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: '取消' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    await userEvent.click(within(card('已通过')).getByRole('button', { name: '编辑' }))
    expect(await screen.findByRole('dialog', { name: '录入面试结果' })).toBeInTheDocument()
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: '取消' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    await userEvent.click(within(card('等待中')).getByRole('button', { name: '录入结果' }))
    expect(await screen.findByRole('dialog', { name: '录入面试结果' })).toBeInTheDocument()
  })

  describe('deleting', () => {
    it('asks first, then deletes and refreshes the list', async () => {
      const get = list([interview({ id: 301, result: '待面试' })])
      const remove = vi.spyOn(interviewApi, 'remove').mockResolvedValue({ success: true, data: null })
      show()
      await userEvent.click(await screen.findByRole('button', { name: '取消该场面试' }))
      const dialog = await screen.findByRole('dialog', { name: '删除面试记录' })
      expect(within(dialog).getByText('确认删除该面试记录？此操作无法撤销。')).toBeInTheDocument()
      expect(remove).not.toHaveBeenCalled()
      await userEvent.click(within(dialog).getByRole('button', { name: '删除' }))
      await waitFor(() => expect(remove).toHaveBeenCalledWith(5, 301))
      expect(await screen.findByText('面试记录已删除')).toBeInTheDocument()
      await waitFor(() => expect(get.mock.calls.length).toBeGreaterThan(1))
    })

    it('leaves the record when the question is cancelled', async () => {
      list([interview({ result: '待面试' })])
      const remove = vi.spyOn(interviewApi, 'remove')
      show()
      await userEvent.click(await screen.findByRole('button', { name: '取消该场面试' }))
      await userEvent.click(within(await screen.findByRole('dialog', { name: '删除面试记录' })).getByRole('button', { name: '取消' }))
      expect(remove).not.toHaveBeenCalled()
    })

    it('shows the reason when the server refuses', async () => {
      list([interview({ result: '待定' })])
      vi.spyOn(interviewApi, 'remove').mockRejectedValue({ response: { status: 400, data: { error: { code: 'RECRUIT_INTERVIEW_LOCKED', message: 'x' } } } })
      show()
      await userEvent.click(await screen.findByRole('button', { name: '删除该记录' }))
      await userEvent.click(within(await screen.findByRole('dialog', { name: '删除面试记录' })).getByRole('button', { name: '删除' }))
      expect(await screen.findByText(/已录入结果（通过 \/ 未通过）的面试不可删除/)).toBeInTheDocument()
    })
  })
})
