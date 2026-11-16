import { afterEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { employeeApi, type EmployeeOption } from '@/modules/employee/api'
import { interviewApi, type Interview, type ParseLinkResult } from '../api'
import { InterviewFormDialog } from './InterviewFormDialog'

const interview = (over: Partial<Interview> = {}): Interview => ({
  id: 9, candidate_id: 5, round_number: 2, appointment_time: new Date(2026, 9, 14, 10, 0).toISOString(), interviewer_name: '王成龙',
  result: '待面试', technical_feedback: 'old text', meeting_link: 'https://meeting.tencent.com/dm/abc', meeting_platform: '腾讯会议',
  job_id: 7, job_title: 'Java', project_team_name: 'T', recorded_by_user_id: 'u1', recorded_by_name: 'HR', created_at: '2026-10-01T00:00:00Z',
  updated_at: '2026-10-01T00:00:00Z', has_feedback_token: false, feedback_token_expiry: null, feedback_submitted_at: null, ...over,
})

const EMPLOYEES: EmployeeOption[] = [
  { id: 1, name: '王成龙', employee_no: 'EMP001', position: '架构师', status: 'active', department_ids: [], department_name: '' },
  { id: 2, name: '林冠中', employee_no: 'EMP002', position: '高级工程师', status: 'active', department_ids: [], department_name: '' },
  { id: 3, name: '赵云', employee_no: 'EMP003', position: '技术总监', status: 'active', department_ids: [], department_name: '' },
]

type Mode = 'schedule' | 'edit' | 'result'
const show = (mode: Mode, i?: Interview, options: EmployeeOption[] = EMPLOYEES) => {
  vi.spyOn(employeeApi, 'options').mockResolvedValue({ success: true, data: options })
  const onClose = vi.fn()
  renderWithProviders(<InterviewFormDialog candidateId={5} mode={mode} interview={i} nextRound={3} onClose={onClose} />)
  return { onClose }
}
const save = () => userEvent.click(screen.getByRole('button', { name: '保存' }))
const interviewerInput = () => screen.getByRole('combobox', { name: /面试官/ })
// antd draws the clickable option in the popup and keeps a hidden copy in the combobox's own listbox, so the option
// is taken the way the conventions describe: by the title the popup draws it with.
const pickOption = async (label: string) => {
  const item = await waitFor(() => {
    const node = document.querySelector(`.ant-select-item-option[title="${label}"]`)
    if (!node) throw new Error(`option ${label} not open`)
    return node as HTMLElement
  })
  await userEvent.click(item)
}
const pickInterviewer = async (search: string, optionLabel: string) => {
  const input = interviewerInput()
  await userEvent.click(input)
  await userEvent.clear(input)
  await userEvent.type(input, search)
  await pickOption(optionLabel)
}
const setTime = (value: string) => fireEvent.change(screen.getByLabelText('面试时间'), { target: { value } })

afterEach(() => vi.restoreAllMocks())

describe('InterviewFormDialog: scheduling', () => {
  it('opens at the next round, now, with the result locked to "to interview"', () => {
    show('schedule')
    expect(screen.getByRole('dialog', { name: '排第 3 轮面试' })).toBeInTheDocument()
    expect(screen.getByLabelText('面试轮次')).toHaveValue(3)
    expect(screen.getByLabelText('面试时间')).not.toHaveValue('')
    expect(screen.getByText('当前模式：排面试（结果会先标记为「待面试」）')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '通过' })).not.toBeInTheDocument()
    expect(screen.queryByRole('textbox', { name: /技术反馈评语/ })).not.toBeInTheDocument()
  })

  it('follows the round typed in the title', () => {
    show('schedule')
    fireEvent.change(screen.getByLabelText('面试轮次'), { target: { value: '5' } })
    expect(screen.getByRole('dialog', { name: '排第 5 轮面试' })).toBeInTheDocument()
  })

  it('sends a new interview with the result 待面试 and no next step', async () => {
    const create = vi.spyOn(interviewApi, 'create').mockResolvedValue({ success: true, data: interview() })
    const { onClose } = show('schedule')
    await pickInterviewer('王成龙', '王成龙 (EMP001)')
    setTime('2026-10-20T14:00')
    await save()
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1))
    const [candidateId, body] = create.mock.calls[0]
    expect(candidateId).toBe(5)
    expect(body).toEqual({
      round_number: 3, appointment_time: new Date('2026-10-20T14:00').toISOString(), interviewer_name: '王成龙',
      meeting_link: null, meeting_platform: null, result: '待面试',
    })
    await waitFor(() => expect(onClose).toHaveBeenCalled())
  })

  it('does not send without an interviewer or without a time, and says which is missing', async () => {
    const create = vi.spyOn(interviewApi, 'create')
    show('schedule')
    await save()
    expect(await screen.findByText('请填写面试官姓名')).toBeInTheDocument()
    await pickInterviewer('王', '王成龙 (EMP001)')
    setTime('')
    await save()
    expect(await screen.findByText('请填写面试时间')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  it('shows what the server refused, by the wording of its code, and stays open', async () => {
    vi.spyOn(interviewApi, 'create').mockRejectedValue({ response: { status: 400, data: { error: { code: 'RECRUIT_POOL_NO_INTERVIEW', message: 'x' } } } })
    const { onClose } = show('schedule')
    await pickInterviewer('王', '王成龙 (EMP001)')
    await save()
    expect(await screen.findByText('该候选人在储备人才库中，请先从储备库激活到岗位')).toBeInTheDocument()
    expect(onClose).not.toHaveBeenCalled()
  })

  it('takes a link from the pasted text, and keeps the link already there', async () => {
    const create = vi.spyOn(interviewApi, 'create').mockResolvedValue({ success: true, data: interview() })
    show('schedule')
    fireEvent.change(screen.getByRole('textbox', { name: '会议链接 / 邀请文本' }), { target: { value: '会议：https://meeting.tencent.com/dm/skip，请准时' } })
    expect(screen.getByRole('link', { name: 'https://meeting.tencent.com/dm/skip' })).toBeInTheDocument()
    fireEvent.change(screen.getByRole('textbox', { name: '会议链接 / 邀请文本' }), { target: { value: 'https://other.example/x' } })
    expect(screen.getByRole('link', { name: 'https://meeting.tencent.com/dm/skip' })).toBeInTheDocument() // not replaced
    await pickInterviewer('王', '王成龙 (EMP001)')
    await save()
    await waitFor(() => expect(create).toHaveBeenCalled())
    expect(create.mock.calls[0][1]).toMatchObject({ meeting_link: 'https://meeting.tencent.com/dm/skip' })
  })
})

describe('InterviewFormDialog: the invitation parser', () => {
  const found: ParseLinkResult = {
    meeting_link: 'https://meeting.tencent.com/dm/abc', meeting_platform: '腾讯会议', appointment_time: '2026-10-15T14:00:00+08:00', raw_time_hint: '2026-10-15 14:00', scrape_error: '',
  }

  it('fills in the link, the platform and the time, and says what it found', async () => {
    const parse = vi.spyOn(interviewApi, 'parseLink').mockResolvedValue({ success: true, data: found })
    show('schedule')
    fireEvent.change(screen.getByRole('textbox', { name: '会议链接 / 邀请文本' }), { target: { value: '邀请文本 2026-10-15 14:00' } })
    await userEvent.click(screen.getByRole('button', { name: '一键解析' }))
    await waitFor(() => expect(parse).toHaveBeenCalledWith('邀请文本 2026-10-15 14:00'))
    expect(await screen.findByText(/已识别：链接 \/ 平台 \/ 面试时间\s+\(原文：“2026-10-15 14:00”\)/)).toBeInTheDocument()
    expect(screen.getByText('腾讯会议')).toBeInTheDocument()
    // 14:00 in Beijing, shown on the viewer's own clock
    const at = new Date('2026-10-15T14:00:00+08:00')
    const p2 = (n: number) => String(n).padStart(2, '0')
    expect(screen.getByLabelText('面试时间')).toHaveValue(`${at.getFullYear()}-${p2(at.getMonth() + 1)}-${p2(at.getDate())}T${p2(at.getHours())}:${p2(at.getMinutes())}`)
  })

  it('asks for text first', async () => {
    const parse = vi.spyOn(interviewApi, 'parseLink')
    show('schedule')
    await userEvent.click(screen.getByRole('button', { name: '一键解析' }))
    expect(await screen.findByText('请粘贴会议邀请文本或链接')).toBeInTheDocument()
    expect(parse).not.toHaveBeenCalled()
  })

  it('says when nothing was recognized', async () => {
    vi.spyOn(interviewApi, 'parseLink').mockResolvedValue({ success: true, data: { meeting_link: '', meeting_platform: '', appointment_time: null, raw_time_hint: '', scrape_error: '' } })
    show('schedule')
    fireEvent.change(screen.getByRole('textbox', { name: '会议链接 / 邀请文本' }), { target: { value: 'hello' } })
    await userEvent.click(screen.getByRole('button', { name: '一键解析' }))
    expect(await screen.findByText('未识别到有效字段，请手动填写')).toBeInTheDocument()
  })

  it('says when a link was found but no time', async () => {
    vi.spyOn(interviewApi, 'parseLink').mockResolvedValue({
      success: true,
      data: { meeting_link: 'https://zoom.us/j/1', meeting_platform: 'Zoom', appointment_time: null, raw_time_hint: '', scrape_error: '未在文本中识别到面试时间，请粘贴完整的会议邀请文本（含时间），或手动填写面试时间。' },
    })
    show('schedule')
    fireEvent.change(screen.getByRole('textbox', { name: '会议链接 / 邀请文本' }), { target: { value: 'https://zoom.us/j/1' } })
    await userEvent.click(screen.getByRole('button', { name: '一键解析' }))
    expect(await screen.findByText(/已识别：链接 \/ 平台 .*未在文本中识别到面试时间/)).toBeInTheDocument()
  })

  it('shows the reason when parsing failed', async () => {
    vi.spyOn(interviewApi, 'parseLink').mockRejectedValue({ response: { status: 400, data: { error: { code: 'RECRUIT_MEETING_TEXT_REQUIRED', message: 'x' } } } })
    show('schedule')
    fireEvent.change(screen.getByRole('textbox', { name: '会议链接 / 邀请文本' }), { target: { value: 'x' } })
    await userEvent.click(screen.getByRole('button', { name: '一键解析' }))
    expect(await screen.findByRole('status')).toHaveTextContent('请粘贴会议邀请文本或链接')
  })

  it('clears the link and the platform', async () => {
    show('edit', interview())
    expect(screen.getByRole('link', { name: 'https://meeting.tencent.com/dm/abc' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '清除链接' }))
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
    expect(screen.queryByText('腾讯会议')).not.toBeInTheDocument()
  })
})

describe('InterviewFormDialog: the interviewer employee picker', () => {
  it('filters employees by name or employee number and stores the selected employee name, with no linked account field', async () => {
    const create = vi.spyOn(interviewApi, 'create').mockResolvedValue({ success: true, data: interview() })
    show('schedule')
    await waitFor(() => expect(employeeApi.options).toHaveBeenCalled())
    expect(screen.queryByRole('combobox', { name: '关联账号' })).not.toBeInTheDocument()
    await pickInterviewer('EMP002', '林冠中 (EMP002)')
    await save()
    await waitFor(() => expect(create).toHaveBeenCalled())
    expect(create.mock.calls[0][1]).toMatchObject({ interviewer_name: '林冠中' })
    expect(create.mock.calls[0][1]).not.toHaveProperty('interviewer_user_id')
  })

  it('keeps an interviewer who is no longer in the active employee options when editing', async () => {
    show('edit', interview({ interviewer_name: '已离职面试官' }))
    await waitFor(() => expect(employeeApi.options).toHaveBeenCalled())
    expect(interviewerInput()).toHaveValue('已离职面试官')
  })
})

describe('InterviewFormDialog: editing a waiting interview', () => {
  it('opens with what the interview has, and sends it as it is: still waiting, no next step, no feedback text', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: interview() })
    show('edit', interview())
    expect(screen.getByRole('dialog', { name: '编辑待面试' })).toBeInTheDocument()
    expect(screen.getByLabelText('面试轮次')).toHaveValue(2)
    expect(screen.getByLabelText('面试时间')).toHaveValue('2026-10-14T10:00')
    await waitFor(() => expect(interviewerInput()).toHaveValue('王成龙 (EMP001)'))
    expect(screen.queryByRole('button', { name: '通过' })).not.toBeInTheDocument()
    await pickInterviewer('赵云', '赵云 (EMP003)')
    await save()
    await waitFor(() => expect(update).toHaveBeenCalledTimes(1))
    const [candidateId, id, body] = update.mock.calls[0]
    expect([candidateId, id]).toEqual([5, 9])
    expect(body).toEqual({
      round_number: 2, appointment_time: new Date(2026, 9, 14, 10, 0).toISOString(), interviewer_name: '赵云',
      meeting_link: 'https://meeting.tencent.com/dm/abc', meeting_platform: '腾讯会议', result: '待面试',
    })
  })
})

describe('InterviewFormDialog: recording a result', () => {
  it('starts at "pass" with "continue interviewing", and sends the result, the next step and the feedback', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: interview() })
    show('result', interview())
    expect(screen.getByRole('dialog', { name: '录入面试结果' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '通过' })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('button', { name: /继续面试/ })).toHaveAttribute('aria-pressed', 'true')
    await userEvent.click(screen.getByRole('button', { name: /直接发 offer/ }))
    await userEvent.clear(screen.getByRole('textbox', { name: /技术反馈评语/ }))
    await userEvent.type(screen.getByRole('textbox', { name: /技术反馈评语/ }), 'solid')
    await save()
    await waitFor(() => expect(update).toHaveBeenCalledTimes(1))
    expect(update.mock.calls[0][2]).toMatchObject({ result: '通过', advance_to: 'pending_offer', technical_feedback: 'solid' })
  })

  it('asks for the next step only for a pass, and sends none for any other result', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: interview() })
    show('result', interview())
    await userEvent.click(screen.getByRole('button', { name: '未通过' }))
    expect(screen.queryByText('下一步去向')).not.toBeInTheDocument()
    await save()
    await waitFor(() => expect(update).toHaveBeenCalled())
    expect(update.mock.calls[0][2]).toMatchObject({ result: '未通过' })
    expect(update.mock.calls[0][2]).not.toHaveProperty('advance_to')
  })

  it('explains "no-show" and "on hold"', async () => {
    show('result', interview())
    await userEvent.click(screen.getByRole('button', { name: '爽约' }))
    expect(screen.getByText(/已标记为爽约。候选人状态保持不变/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '待定' }))
    expect(screen.getByText(/候选人阶段不会自动推进/)).toBeInTheDocument()
  })

  it('a recorded pass offers no next step (the server ignores it unless the result changes), and changing the result moves nobody unless one is picked', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: interview() })
    show('result', interview({ result: '通过', technical_feedback: 'ok' }))
    expect(screen.queryByText('下一步去向')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /继续面试/ })).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '未通过' }))
    await save()
    await waitFor(() => expect(update).toHaveBeenCalled())
    expect(update.mock.calls[0][2]).toMatchObject({ result: '未通过', technical_feedback: 'ok' })
    expect(update.mock.calls[0][2]).not.toHaveProperty('advance_to')
  })

  it('offers the next step again only while the chosen result differs from the recorded one', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: interview() })
    show('result', interview({ result: '爽约', technical_feedback: 'ok' }))
    expect(screen.queryByText('下一步去向')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '通过' }))
    expect(screen.getByText('下一步去向')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /继续面试/ })).toHaveAttribute('aria-pressed', 'false')
    await userEvent.click(screen.getByRole('button', { name: /暂不推进/ }))
    await save()
    await waitFor(() => expect(update).toHaveBeenCalled())
    expect(update.mock.calls[0][2]).toMatchObject({ result: '通过', advance_to: 'keep' })
    await userEvent.click(screen.getByRole('button', { name: '爽约' })) // back to the recorded result: the choice is gone
    expect(screen.queryByText('下一步去向')).not.toBeInTheDocument()
  })

  it('lets a result on hold be decided with a next step', async () => {
    const update = vi.spyOn(interviewApi, 'update').mockResolvedValue({ success: true, data: interview() })
    show('result', interview({ result: '待定' }))
    expect(screen.getByRole('button', { name: '通过' })).toHaveAttribute('aria-pressed', 'true')
    await userEvent.click(screen.getByRole('button', { name: /暂不推进/ }))
    await save()
    await waitFor(() => expect(update).toHaveBeenCalled())
    expect(update.mock.calls[0][2]).toMatchObject({ result: '通过', advance_to: 'keep' })
  })

  it('has the dialog\'s own buttons: cancel closes without sending', async () => {
    const update = vi.spyOn(interviewApi, 'update')
    const { onClose } = show('result', interview())
    await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: '取消' }))
    expect(onClose).toHaveBeenCalled()
    expect(update).not.toHaveBeenCalled()
  })
})
