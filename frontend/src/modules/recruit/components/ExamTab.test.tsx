import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import type { CandidateDetail } from '../api'
import { examApi, type ExamStreamEvent, type ExamView } from '../examApi'
import { exam, grade, graded, inProgress, sent, submitted } from '../examTestData'
import { ExamTab } from './ExamTab'

const ok = <T,>(data: T) => ({ success: true as const, data })
const refused = (status: number, code: string, details?: unknown) => Promise.reject({ response: { status, data: { error: { code, message: 'server words', details } } } })

const candidate = { id: 7, name: '张三', job_title: '后端工程师', resume_text: '这是一份足够长的简历正文，'.repeat(10), interview_question_bank: [] } as unknown as CandidateDetail & { interview_question_bank?: unknown }

let writeText: ReturnType<typeof vi.fn>
beforeEach(() => {
  writeText = vi.fn().mockResolvedValue(undefined)
  Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
})
afterEach(() => vi.restoreAllMocks())

const show = (exams: ExamView[], props: Partial<{ canEdit: boolean; candidate: typeof candidate }> = {}) => {
  const list = vi.spyOn(examApi, 'list').mockResolvedValue(ok(exams))
  renderWithProviders(<ExamTab candidate={props.candidate ?? candidate} canEdit={props.canEdit ?? true} />)
  return list
}

// a stream that sends the frames the server sends, then ends
const streaming = (frames: ExamStreamEvent[]) => (_c: number, ...rest: unknown[]) => {
  const onEvent = rest[rest.length - 2] as (e: ExamStreamEvent) => void
  frames.forEach(onEvent)
  return Promise.resolve()
}

describe('ExamTab: the list', () => {
  it('says there is no exam yet', async () => {
    show([])
    expect(await screen.findByText(/还没有笔试/)).toBeInTheDocument()
    expect(screen.getByText('笔试 · 共 0 套')).toBeInTheDocument()
  })

  it('shows every exam as a card and the form that has a paper made', async () => {
    show([graded({ id: 1 }), sent({ id: 2 })])
    expect(await screen.findAllByTestId('exam-card')).toHaveLength(2)
    expect(screen.getByText('笔试 · 共 2 套')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'AI 出题' })).toBeInTheDocument()
  })

  it('has no form and no buttons that change anything for a viewer who may not edit', async () => {
    show([graded()], { canEdit: false })
    await screen.findByTestId('exam-card')
    expect(screen.queryByRole('button', { name: 'AI 出题' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '重新判卷' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '作废' })).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '详情' }))
    expect(screen.queryByRole('button', { name: /加入面试题/ })).not.toBeInTheDocument()
  })

  it('shows a failure with a retry, not a crash, when the list cannot be read', async () => {
    const list = vi.spyOn(examApi, 'list').mockRejectedValue(new Error('Network Error'))
    renderWithProviders(<ExamTab candidate={candidate} canEdit />)
    expect(await screen.findByRole('button', { name: '重试' })).toBeInTheDocument()
    list.mockResolvedValue(ok([sent()]))
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByTestId('exam-card')).toBeInTheDocument()
  })

  it('shows a failure for a body that is not a list', async () => {
    vi.spyOn(examApi, 'list').mockResolvedValue({ success: true, data: { not: 'a list' } } as never)
    renderWithProviders(<ExamTab candidate={candidate} canEdit />)
    expect(await screen.findByRole('button', { name: '重试' })).toBeInTheDocument()
  })

  it('warns that a resume this short may not give a paper', async () => {
    show([], { candidate: { ...candidate, resume_text: '太短' } as typeof candidate })
    expect(await screen.findByText(/简历正文太短/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'AI 出题' })).toBeEnabled() // the server decides
  })

  it('opens a card to its questions, with the answers and the result once handed in', async () => {
    show([graded()])
    await screen.findByTestId('exam-card')
    expect(screen.queryByTestId('exam-result')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '详情' }))
    expect(screen.getByTestId('exam-result')).toBeInTheDocument()
    expect(screen.getAllByTestId('exam-detail-question')).toHaveLength(4)
    await userEvent.click(screen.getByRole('button', { name: '收起' }))
    expect(screen.queryByTestId('exam-result')).not.toBeInTheDocument()
  })

  it('shows the reference answers of a draft, but no answers and no result', async () => {
    show([exam()])
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: '详情' }))
    expect(screen.getAllByTestId('exam-detail-question')).toHaveLength(4)
    expect(screen.queryByTestId('exam-result')).not.toBeInTheDocument()
    expect(screen.queryByText('候选人作答')).not.toBeInTheDocument()
  })
})

describe('ExamTab: writing a paper', () => {
  it('sends the form to the stream, shows the stages, and reads the list again when it is done', async () => {
    const list = show([])
    const gen = vi.spyOn(examApi, 'generateStream').mockImplementation(
      streaming([{ stage: 'open', candidate_id: 7 }, { stage: 'calling', model: 'm1' }, { stage: 'delta', text: '{"q":', total_len: 5 }, { stage: 'saved', exam_id: 11, question_count: 4, total_score: 100 }]) as never,
    )
    await screen.findByText(/还没有笔试/)
    await userEvent.click(screen.getByRole('button', { name: 'AI 出题' }))
    await waitFor(() => expect(gen).toHaveBeenCalled())
    expect(gen.mock.calls[0][0]).toBe(7)
    expect(gen.mock.calls[0][1]).toEqual({ difficulty: '中级', single_choice: 3, multiple_choice: 0, short_answer: 4, code: 1, time_limit_minutes: 0 })
    await waitFor(() => expect(list.mock.calls.length).toBeGreaterThan(1))
    expect(await screen.findByText(/笔试题已生成/)).toBeInTheDocument()
  })

  it('shows the stage the stream is at while it runs', async () => {
    show([])
    let release: () => void = () => undefined
    vi.spyOn(examApi, 'generateStream').mockImplementation(((_c: number, _r: unknown, onEvent: (e: ExamStreamEvent) => void) => {
      onEvent({ stage: 'open' })
      onEvent({ stage: 'calling', model: 'm1' })
      onEvent({ stage: 'delta', text: 'abc', total_len: 3 })
      return new Promise<void>((resolve) => { release = resolve })
    }) as never)
    await screen.findByText(/还没有笔试/)
    await userEvent.click(screen.getByRole('button', { name: 'AI 出题' }))
    expect(await screen.findByText('AI 正在出题')).toBeInTheDocument() // the last frame was a delta
    expect(await screen.findByRole('button', { name: '出题中...' })).toBeDisabled()
    expect(screen.getByTestId('exam-stream-text')).toHaveTextContent('abc')
    release()
  })

  it('shows the failure in words when the stream ends in an error frame', async () => {
    show([])
    vi.spyOn(examApi, 'generateStream').mockImplementation(streaming([{ stage: 'open' }, { stage: 'error', code: 'RECRUIT_AI_FAILED', msg: 'server words' }]) as never)
    await screen.findByText(/还没有笔试/)
    await userEvent.click(screen.getByRole('button', { name: 'AI 出题' }))
    const stream = await screen.findByTestId('exam-stream')
    expect(within(stream).getByRole('alert')).toBeInTheDocument()
    expect(screen.queryByText(/笔试题已生成/)).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'AI 出题' })).toBeEnabled() // can be tried again
  })

  it('says why a request the server refused before the stream was refused', async () => {
    show([])
    vi.spyOn(examApi, 'generateStream').mockRejectedValue({ response: { status: 400, data: { error: { code: 'RECRUIT_EXAM_NO_RESUME' } } } })
    await screen.findByText(/还没有笔试/)
    await userEvent.click(screen.getByRole('button', { name: 'AI 出题' }))
    expect(await screen.findByText('候选人无简历正文，无法出题')).toBeInTheDocument()
  })

  it('says a stream that closed without ending was cut, never a success', async () => {
    show([])
    vi.spyOn(examApi, 'generateStream').mockImplementation(streaming([{ stage: 'open' }, { stage: 'calling', model: 'm1' }]) as never)
    await screen.findByText(/还没有笔试/)
    await userEvent.click(screen.getByRole('button', { name: 'AI 出题' }))
    await waitFor(() => expect(screen.getByTestId('exam-stream')).toBeInTheDocument())
    await waitFor(() => expect(screen.getByTestId('exam-stream').querySelector('[role="alert"]')).not.toBeNull())
    expect(screen.queryByText(/笔试题已生成/)).not.toBeInTheDocument()
  })
})

describe('ExamTab: the link', () => {
  it('makes the link, puts it on the clipboard and shows it once', async () => {
    show([exam()])
    const send = vi.spyOn(examApi, 'send').mockResolvedValue(ok({ link: '/public/exam/TOKEN43', expiry: '2099-01-01T00:00:00Z' }))
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: '生成链接' }))
    const box = await screen.findByTestId('exam-link-box')
    expect(send).toHaveBeenCalledWith(7, 11, false)
    expect(within(box).getByLabelText('笔试链接')).toHaveValue(`${window.location.origin}/public/exam/TOKEN43`)
    expect(writeText).toHaveBeenCalledWith(`${window.location.origin}/public/exam/TOKEN43`)
    expect(within(box).getByText(/已生成并复制到剪贴板/)).toBeInTheDocument()
  })

  it('shows the link anyway, and asks for a copy by hand, when the clipboard is refused', async () => {
    writeText.mockRejectedValue(new Error('denied'))
    show([exam()])
    vi.spyOn(examApi, 'send').mockResolvedValue(ok({ link: '/public/exam/TOKEN43', expiry: '2099-01-01T00:00:00Z' }))
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: '生成链接' }))
    const box = await screen.findByTestId('exam-link-box')
    expect(within(box).getByText(/请手动复制/)).toBeInTheDocument()
    expect(within(box).getByLabelText('笔试链接')).toHaveValue(`${window.location.origin}/public/exam/TOKEN43`)
  })

  it('asks before making a new link for a candidate who is answering, and sends force only after the yes', async () => {
    show([inProgress()])
    const send = vi.spyOn(examApi, 'send')
      .mockImplementationOnce(() => refused(409, 'RECRUIT_EXAM_IN_PROGRESS') as never)
      .mockResolvedValue(ok({ link: '/public/exam/NEW', expiry: '2099-01-01T00:00:00Z' }))
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: '复制链接' }))
    const dialog = await screen.findByRole('dialog')
    expect(dialog).toHaveTextContent('候选人正在作答，重新生成链接会让他当前的页面失效')
    expect(send).toHaveBeenCalledTimes(1)
    expect(send).toHaveBeenLastCalledWith(7, 11, false)
    await userEvent.click(within(dialog).getByRole('button', { name: '仍然生成' }))
    await waitFor(() => expect(send).toHaveBeenCalledTimes(2))
    expect(send).toHaveBeenLastCalledWith(7, 11, true)
    expect(await screen.findByTestId('exam-link-box')).toBeInTheDocument()
  })

  it('does not send force when the question is answered with no', async () => {
    show([inProgress()])
    const send = vi.spyOn(examApi, 'send').mockImplementation(() => refused(409, 'RECRUIT_EXAM_IN_PROGRESS') as never)
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: '复制链接' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '取消' }))
    expect(send).toHaveBeenCalledTimes(1)
  })

  it('says why a link was refused: the candidate already handed in', async () => {
    show([sent()])
    vi.spyOn(examApi, 'send').mockImplementation(() => refused(409, 'RECRUIT_EXAM_SEND_SUBMITTED') as never)
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: '复制链接' }))
    expect(await screen.findByText('候选人已交卷，无法再发送')).toBeInTheDocument()
    expect(screen.queryByTestId('exam-link-box')).not.toBeInTheDocument()
  })
})

describe('ExamTab: grading', () => {
  it('grades with the stream, shows its stages, and reads the list again', async () => {
    const list = show([submitted()])
    const g = vi.spyOn(examApi, 'gradeStream').mockImplementation(
      streaming([{ stage: 'open', exam_id: 11 }, { stage: 'objective', score: 20, full: 40 }, { stage: 'calling', model: 'm1' }, { stage: 'saved', exam_id: 11, total_score: 70, recommendation: '推荐进面', grader: 'llm' }]) as never,
    )
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: 'AI 判卷' }))
    await waitFor(() => expect(g).toHaveBeenCalled())
    expect(g.mock.calls[0][0]).toBe(7)
    expect(g.mock.calls[0][1]).toBe(11)
    await waitFor(() => expect(list.mock.calls.length).toBeGreaterThan(1))
    expect(await screen.findByText('判卷完成')).toBeInTheDocument()
  })

  it('shows "grading..." on the card while the stream runs, and the failure when it ends in one', async () => {
    show([submitted()])
    vi.spyOn(examApi, 'gradeStream').mockImplementation(streaming([{ stage: 'open' }, { stage: 'error', code: 'RECRUIT_AI_NOT_CONFIGURED' }]) as never)
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: 'AI 判卷' }))
    const stream = await screen.findByTestId('exam-stream')
    expect(within(stream).getByRole('alert')).toBeInTheDocument()
    expect(screen.queryByText('判卷完成')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'AI 判卷' })).toBeEnabled()
  })

  it('says another grading is running when the server says so', async () => {
    show([submitted()])
    vi.spyOn(examApi, 'gradeStream').mockRejectedValue({ response: { status: 409, data: { error: { code: 'RECRUIT_EXAM_GRADING' } } } })
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: 'AI 判卷' }))
    expect(await screen.findByText('这套笔试正在判卷，请稍后')).toBeInTheDocument()
  })
})

describe('ExamTab: withdrawing', () => {
  it('asks first, in rims words, and withdraws on the yes', async () => {
    const list = show([sent()])
    const remove = vi.spyOn(examApi, 'remove').mockResolvedValue(ok(null))
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: '作废' }))
    const dialog = await screen.findByRole('dialog')
    expect(dialog).toHaveTextContent('确认作废这套笔试？')
    expect(dialog).toHaveTextContent('已交卷数据也会移除')
    expect(remove).not.toHaveBeenCalled()
    await userEvent.click(within(dialog).getByRole('button', { name: '作废' }))
    await waitFor(() => expect(remove).toHaveBeenCalledWith(7, 11))
    expect(await screen.findByText('笔试已作废')).toBeInTheDocument()
    await waitFor(() => expect(list.mock.calls.length).toBeGreaterThan(1))
  })

  it('keeps the exam and says so when the server refuses', async () => {
    show([sent()])
    vi.spyOn(examApi, 'remove').mockImplementation(() => refused(404, 'RECRUIT_EXAM_NOT_FOUND') as never)
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: '作废' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '作废' }))
    expect(await screen.findByText('笔试记录不存在')).toBeInTheDocument()
    expect(screen.queryByText('笔试已作废')).not.toBeInTheDocument()
  })

  it('does not withdraw when the question is answered with no', async () => {
    show([sent()])
    const remove = vi.spyOn(examApi, 'remove')
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: '作废' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '取消' }))
    expect(remove).not.toHaveBeenCalled()
  })
})

describe('ExamTab: the review', () => {
  it('opens the review, saves it through the API, shows the recomputed total and reads the list again', async () => {
    const list = show([graded()])
    const review = vi.spyOn(examApi, 'review').mockResolvedValue(ok(graded({ total_score: 80, grade_result: { ...grade, total_score: 80 } })))
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: '人工复核' }))
    const dialog = await screen.findByRole('dialog')
    const box = within(dialog).getByLabelText('第 3 题得分')
    await userEvent.clear(box)
    await userEvent.type(box, '30')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(review).toHaveBeenCalledWith(7, 11, { questions: { 3: { got: 30 } } }))
    expect(await within(dialog).findByTestId('review-saved')).toHaveTextContent('总分 80')
    await waitFor(() => expect(list.mock.calls.length).toBeGreaterThan(1))
  })
})

describe('ExamTab: the follow-up questions', () => {
  const open = async () => {
    await screen.findByTestId('exam-card')
    await userEvent.click(screen.getByRole('button', { name: '详情' }))
  }

  it('adds a follow-up to the interview questions, marked as coming from the exam, and shows it as added', async () => {
    show([graded()])
    const add = vi.spyOn(examApi, 'addInterviewQuestion').mockResolvedValue(ok({ interview_question_bank: [{ question: '追问一：请讲讲你说的缓存策略。', source: '笔试' }] }))
    await open()
    await userEvent.click(screen.getByRole('button', { name: /把这道追问加入面试题：追问一/ }))
    await waitFor(() => expect(add).toHaveBeenCalledWith(7, '追问一：请讲讲你说的缓存策略。', '笔试'))
    expect(await screen.findByRole('button', { name: /从面试题中移除：追问一/ })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /把这道追问加入面试题：追问二/ })).toBeInTheDocument()
  })

  it('removes it by the index the server counts, naming the question it expects there', async () => {
    const withList = { ...candidate, interview_question_bank: [{ question: '别的题', source: '' }, { question: '追问二：线上事故怎么复盘？', source: '笔试' }] } as typeof candidate
    show([graded()], { candidate: withList })
    const remove = vi.spyOn(examApi, 'removeInterviewQuestion').mockResolvedValue(ok({ interview_question_bank: [{ question: '别的题', source: '' }] }))
    await open()
    await userEvent.click(screen.getByRole('button', { name: /从面试题中移除：追问二/ }))
    await waitFor(() => expect(remove).toHaveBeenCalledWith(7, 1, '追问二：线上事故怎么复盘？'))
    expect(await screen.findByRole('button', { name: /把这道追问加入面试题：追问二/ })).toBeInTheDocument()
  })

  it('tells a list that changed meanwhile, and does not claim the question was removed', async () => {
    const withList = { ...candidate, interview_question_bank: [{ question: '追问二：线上事故怎么复盘？', source: '笔试' }] } as typeof candidate
    show([graded()], { candidate: withList })
    vi.spyOn(examApi, 'removeInterviewQuestion').mockImplementation(() => refused(409, 'RECRUIT_INTERVIEW_QUESTION_CHANGED') as never)
    await open()
    await userEvent.click(screen.getByRole('button', { name: /从面试题中移除：追问二/ }))
    expect(await screen.findByText('面试题列表已变化，请刷新后再操作')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /从面试题中移除：追问二/ })).toBeInTheDocument()
  })

  it('says so when adding fails', async () => {
    show([graded()])
    vi.spyOn(examApi, 'addInterviewQuestion').mockRejectedValue(new Error('Network Error'))
    await open()
    await userEvent.click(screen.getByRole('button', { name: /把这道追问加入面试题：追问一/ }))
    expect(await screen.findByText('操作失败，请刷新页面后重试')).toBeInTheDocument()
  })
})
