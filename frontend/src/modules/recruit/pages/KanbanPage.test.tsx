import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { DragEndEvent } from '@dnd-kit/core'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, interviewApi, jobApi, teamApi, type CandidateListItem, type Job, type ProjectTeam } from '../api'
import { KanbanPage } from './KanbanPage'

// The drag itself needs real pointer geometry, which jsdom has not: the page's DndContext is let through as it is and its
// props are kept, so that a test can end a drag the way dnd-kit would. (The real drag is in the end-to-end test.)
const dnd = vi.hoisted(() => ({ props: null as null | { onDragEnd: (e: DragEndEvent) => void } }))
vi.mock('@dnd-kit/core', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@dnd-kit/core')>()
  return {
    ...actual,
    DndContext: (props: React.ComponentProps<typeof actual.DndContext>) => {
      dnd.props = props as never
      return <actual.DndContext {...props} />
    },
  }
})
const drop = (id: number, over: string | null) => dnd.props!.onDragEnd({ active: { id }, over: over == null ? null : { id: over } } as unknown as DragEndEvent)

let seq = 0
const cand = (over: Partial<CandidateListItem> = {}): CandidateListItem =>
  ({
    id: ++seq, name: `候选人${seq}`, phone: `1380000${String(seq).padStart(4, '0')}`, current_status: '待审', ai_match_score: 50, job_id: 7, job_title: 'Java', project_team_id: 1,
    project_team_name: '蚂蚁CMS', base_city: '杭州', expected_salary: '30K', interview_count: 0, ...over,
  }) as CandidateListItem

const team = (id: number, name: string): ProjectTeam => ({ id, name }) as ProjectTeam
const job = (id: number, title: string, teamId: number): Job => ({ id, title, project_team_id: teamId, status: '招聘中' }) as Job

const list = (items: CandidateListItem[], total = items.length) => vi.spyOn(candidateApi, 'list').mockResolvedValue({ success: true, data: { items, total, page: 1, page_size: 500 } })

beforeEach(() => {
  seq = 0
  useAuthStore.setState({ user: { user_id: 'me', name: 'Me', roles: ['admin'] }, permissions: [] })
  dnd.props = null
  vi.spyOn(teamApi, 'list').mockResolvedValue({ success: true, data: [team(1, '蚂蚁CMS'), team(2, '巴西支付')] })
  vi.spyOn(jobApi, 'list').mockResolvedValue({ success: true, data: [job(7, 'Java', 1), job(8, 'Go', 2)] })
  vi.spyOn(candidateApi, 'creatorOptions').mockResolvedValue({ success: true, data: [{ id: 'u1', name: '李HR' }] })
  vi.spyOn(candidateApi, 'get').mockResolvedValue({ success: true, data: { id: 1, name: '候选人1', stability_assessment: '', project_team_stability_template: [], candidate_scope: 'pipeline' } as never })
  vi.spyOn(candidateApi, 'timeline').mockResolvedValue({ success: true, data: [] })
  vi.spyOn(interviewApi, 'list').mockResolvedValue({ success: true, data: [] })
})
afterEach(() => {
  useAuthStore.setState({ user: null, permissions: [] })
  vi.restoreAllMocks()
})

const column = (status: string) => screen.getByRole('region', { name: status })
const namesIn = (status: string) => within(column(status)).queryAllByTestId('kanban-card').map((c) => c.textContent?.match(/候选人\d/)?.[0])

describe('KanbanPage: what it shows', () => {
  it('asks for the five stages, lightly, up to 500 of them', async () => {
    const get = list([])
    renderWithProviders(<KanbanPage />)
    await waitFor(() => expect(get).toHaveBeenCalledWith({ status_in: '待审,待约面,面试中,待录用,淘汰', light: true, page_size: 500, creator_ids: '' }))
  })

  it('has a column for every stage with the number of cards, and a hint in an empty one', async () => {
    list([cand({ current_status: '面试中' }), cand({ current_status: '面试中' }), cand({ current_status: '待录用' })])
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')
    expect(namesIn('待审')).toEqual([])
    expect(within(column('待审')).getByText('将候选人卡片拖到此处')).toBeInTheDocument()
    expect(within(column('面试中')).getByText('2')).toBeInTheDocument()
    expect(namesIn('面试中')).toEqual(['候选人1', '候选人2'])
    expect(namesIn('待录用')).toEqual(['候选人3'])
  })

  it('shows the name, score, vacancy, base and team, phone, salary and recorded rounds on a card', async () => {
    list([cand({ name: '张三', ai_match_score: 87, job_title: 'Java', base_city: '杭州', project_team_name: '蚂蚁CMS', phone: '13812345678', expected_salary: '30K', interview_count: 2 })])
    renderWithProviders(<KanbanPage />)
    const card = await screen.findByTestId('kanban-card')
    for (const text of ['张三', '87', 'Java', '杭州', '蚂蚁CMS', '13812345678', '30K', '已录入 2 轮面试']) expect(within(card).getByText(text)).toBeInTheDocument()
  })

  it('says "no vacancy" and "salary not given", and shows no rounds line without interviews', async () => {
    list([cand({ job_title: null, job_id: null, expected_salary: '', interview_count: 0 })])
    renderWithProviders(<KanbanPage />)
    const card = await screen.findByTestId('kanban-card')
    expect(within(card).getByText('未关联职位')).toBeInTheDocument()
    expect(within(card).getByText('期望薪资未填')).toBeInTheDocument()
    expect(within(card).queryByText(/已录入/)).not.toBeInTheDocument()
  })

  it('orders "to review" by the AI score', async () => {
    list([cand({ ai_match_score: 10 }), cand({ ai_match_score: 90 }), cand({ ai_match_score: 50 })])
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')
    expect(namesIn('待审')).toEqual(['候选人2', '候选人3', '候选人1'])
  })

  it('says only the latest 500 are shown when there are more, and not otherwise', async () => {
    list([cand()], 501)
    const { unmount } = renderWithProviders(<KanbanPage />)
    expect(await screen.findByText('仅显示最近 500 位候选人')).toBeInTheDocument()
    unmount()
    list([cand()], 500)
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')
    expect(screen.queryByText(/仅显示最近/)).not.toBeInTheDocument()
  })

  it('says it could not load, and tries again on request', async () => {
    const get = vi.spyOn(candidateApi, 'list').mockRejectedValueOnce({ response: { status: 500 } }).mockResolvedValue({ success: true, data: { items: [cand()], total: 1, page: 1, page_size: 500 } })
    renderWithProviders(<KanbanPage />)
    expect(await screen.findByText('加载失败，服务器没有返回预期的数据，请稍后重试')).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: '待审' })).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findAllByTestId('kanban-card')).toHaveLength(1)
    expect(get).toHaveBeenCalledTimes(2)
  })

  it('does not take an answer that is not a page for an empty board', async () => {
    vi.spyOn(candidateApi, 'list').mockResolvedValue({ success: true, data: { oops: 1 } as never })
    renderWithProviders(<KanbanPage />)
    expect(await screen.findByText('加载失败，服务器没有返回预期的数据，请稍后重试')).toBeInTheDocument()
  })

  it('refreshes on request', async () => {
    const get = list([])
    renderWithProviders(<KanbanPage />)
    await waitFor(() => expect(get).toHaveBeenCalledTimes(1))
    await userEvent.click(screen.getByRole('button', { name: '刷新' }))
    await waitFor(() => expect(get).toHaveBeenCalledTimes(2))
  })
})

describe('KanbanPage: filters', () => {
  const people = () => [
    cand({ name: '张三', job_id: 7, project_team_id: 1 }),
    cand({ name: '李四', job_id: 8, project_team_id: 2, phone: '13999990000' }),
  ]
  const names = () => screen.queryAllByTestId('kanban-card').map((c) => c.textContent?.match(/张三|李四/)?.[0])
  // an antd select's items that take the click carry their text; the role="option" nodes are a hidden
  // screen-reader copy, and a select already opened keeps its list in the document (hidden, `-hidden`) for good.
  const pickOption = async (name: string) => userEvent.click(await screen.findByText(name, { selector: '.ant-select-item-option-content' }))
  const openOptions = () =>
    Array.from(document.querySelectorAll('.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-item-option-content')).map((e) => e.textContent)

  it('narrows to a team and offers only that team\'s vacancies', async () => {
    list(people())
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')
    await userEvent.click(screen.getByRole('combobox', { name: '项目组' }))
    await pickOption('巴西支付')
    expect(names()).toEqual(['李四'])
    await userEvent.click(screen.getByRole('combobox', { name: '岗位' }))
    expect(openOptions()).toEqual(['全部岗位', 'Go'])
  })

  it('narrows to a vacancy', async () => {
    list(people())
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')
    await userEvent.click(screen.getByRole('combobox', { name: '岗位' }))
    await pickOption('Java')
    expect(names()).toEqual(['张三'])
  })

  it('searches the name and the phone number as typed, and clears all with one button', async () => {
    list(people())
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')
    const clear = screen.getByRole('button', { name: '清除筛选' })
    expect(clear).toBeDisabled()
    await userEvent.type(screen.getByRole('textbox', { name: '按姓名 / 手机号搜索' }), '李')
    expect(names()).toEqual(['李四'])
    await userEvent.clear(screen.getByRole('textbox', { name: '按姓名 / 手机号搜索' }))
    await userEvent.type(screen.getByRole('textbox', { name: '按姓名 / 手机号搜索' }), '9999')
    expect(names()).toEqual(['李四'])
    expect(clear).toBeEnabled()
    await userEvent.click(clear)
    expect(names()).toEqual(['张三', '李四'])
  })

  it('asks the server again for the chosen HR users', async () => {
    const get = list([])
    renderWithProviders(<KanbanPage />)
    await pickCreator('李HR')
    await waitFor(() => expect(get).toHaveBeenLastCalledWith(expect.objectContaining({ creator_ids: 'u1' })))
  })
})

// "Entered by" is an antd multiple select: its combobox input ignores pointer events, the clickable part is
// the select around it, and the items that take the click carry their text (the role="option" copies are for
// screen readers and do nothing). A multiple select keeps its list open, so the next pick starts by closing it.
const creatorInput = () => screen.getByRole('combobox', { name: '所属 HR' })
const pickCreator = async (name: string) => {
  await userEvent.keyboard('{Escape}')
  const input = creatorInput()
  if (input.getAttribute('aria-expanded') !== 'true') await userEvent.click(input.closest('.ant-select') as HTMLElement)
  await userEvent.click(await screen.findByText(name, { selector: '.ant-select-item-option-content' }))
}

describe('KanbanPage: moving a card', () => {
  const deferred = <T,>() => {
    let resolve!: (v: T) => void
    let reject!: (e: unknown) => void
    const promise = new Promise<T>((res, rej) => { resolve = res; reject = rej })
    return { promise, resolve, reject }
  }

  it('shows the card in its new column at once, asks the server, and does not ask for the board again', async () => {
    const get = list([cand({ current_status: '待审' }), cand({ current_status: '待审' })])
    const gate = deferred<{ success: true; data: never }>()
    const move = vi.spyOn(candidateApi, 'changeStatus').mockReturnValue(gate.promise as never)
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')
    drop(1, '待录用')
    await waitFor(() => expect(namesIn('待录用')).toEqual(['候选人1'])) // before the server has answered
    expect(namesIn('待审')).toEqual(['候选人2'])
    expect(move).toHaveBeenCalledWith(1, { status: '待录用' })
    gate.resolve({ success: true, data: {} as never })
    await waitFor(() => expect(namesIn('待录用')).toEqual(['候选人1']))
    expect(get).toHaveBeenCalledTimes(1)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument() // pending offer: no record opens
  })

  it('asks why first when a card is dropped on 淘汰, and does not move it until a reason is given', async () => {
    list([cand({ current_status: '待审', name: '候选人1' })])
    const move = vi.spyOn(candidateApi, 'changeStatus')
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')

    drop(1, '淘汰')
    // the server refuses a move to 淘汰 without a reason, so the card has not moved and nothing was sent
    const dialog = await screen.findByRole('dialog')
    await waitFor(() => expect(namesIn('待审')).toEqual(['候选人1']))
    expect(namesIn('淘汰')).toEqual([])
    expect(move).not.toHaveBeenCalled()

    // "other" is the one reason that also wants a note
    await userEvent.click(within(dialog).getByRole('button', { name: '其他' }))
    await userEvent.type(within(dialog).getByLabelText('补充说明'), '团队解散')
    await userEvent.click(within(dialog).getByRole('button', { name: '确认淘汰' }))
    await waitFor(() => expect(move).toHaveBeenCalledWith(1, { status: '淘汰', reason: '其他', note: '团队解散' }))
  })

  it.each(['待约面', '面试中'])('opens the record on the interviews after a move to %s', async (stage) => {
    list([cand({ current_status: '待审', name: '候选人1' })])
    vi.spyOn(candidateApi, 'changeStatus').mockResolvedValue({ success: true, data: {} as never })
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')
    drop(1, stage)
    expect(await screen.findByRole('dialog', { name: '候选人详情 - 候选人1' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: '面试记录' })).toHaveAttribute('aria-selected', 'true')
  })

  it('puts the card back and says why when the server refuses', async () => {
    list([cand({ current_status: '待审' })])
    vi.spyOn(candidateApi, 'changeStatus').mockRejectedValue({ response: { status: 404, data: { error: { code: 'RECRUIT_CANDIDATE_NOT_FOUND', message: 'x' } } } })
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')
    drop(1, '面试中')
    expect(await screen.findByText('移动失败：候选人不存在')).toBeInTheDocument()
    expect(namesIn('待审')).toEqual(['候选人1'])
    expect(namesIn('面试中')).toEqual([])
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('takes the card back on the board it was dragged on, even when the HR filter was changed while the server was thinking', async () => {
    const gate = deferred<never>()
    vi.spyOn(candidateApi, 'changeStatus').mockReturnValue(gate.promise as never)
    let all = 0
    const get = vi.spyOn(candidateApi, 'list').mockImplementation(async (params) => {
      if (params?.creator_ids) return { success: true, data: { items: [], total: 0, page: 1, page_size: 500 } }
      if (++all > 1) return new Promise(() => {}) // asking for the whole board again: no answer, so that only the cache shows
      return { success: true, data: { items: [cand({ current_status: '待审' })], total: 1, page: 1, page_size: 500 } }
    })
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')
    drop(1, '面试中')
    await waitFor(() => expect(namesIn('面试中')).toEqual(['候选人1']))
    await pickCreator('李HR') // the filter changes while the request is out
    await waitFor(() => expect(get).toHaveBeenLastCalledWith(expect.objectContaining({ creator_ids: 'u1' })))
    gate.reject({ response: { status: 404, data: { error: { code: 'RECRUIT_CANDIDATE_NOT_FOUND', message: 'x' } } } })
    expect(await screen.findByText('移动失败：候选人不存在')).toBeInTheDocument()
    await pickCreator('李HR') // back to the whole board, shown from its cache
    await waitFor(() => expect(get).toHaveBeenCalledTimes(3))
    expect(namesIn('待审')).toEqual(['候选人1'])
    expect(namesIn('面试中')).toEqual([])
  })

  it('asks to try again when the failure has no reason of its own', async () => {
    list([cand()])
    vi.spyOn(candidateApi, 'changeStatus').mockRejectedValue(new Error('Network Error'))
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')
    drop(1, '面试中')
    expect(await screen.findByText('移动失败：请重试')).toBeInTheDocument()
  })

  it('moves nobody for a drop on the same column, outside the columns, or on something that is not a stage', async () => {
    list([cand({ current_status: '待审' })])
    const move = vi.spyOn(candidateApi, 'changeStatus')
    renderWithProviders(<KanbanPage />)
    await screen.findAllByTestId('kanban-card')
    await act(async () => {
      drop(1, '待审')
      drop(1, null)
      drop(1, '淘汰') // a stage that is not on the board
      drop(999, '面试中') // a card that is not on the board
    })
    expect(move).not.toHaveBeenCalled()
    expect(namesIn('待审')).toEqual(['候选人1'])
  })

  it('opens the record on a click', async () => {
    list([cand({ name: '候选人1' })])
    renderWithProviders(<KanbanPage />)
    await userEvent.click(await screen.findByTestId('kanban-card'))
    expect(await screen.findByRole('dialog', { name: '候选人详情 - 候选人1' })).toBeInTheDocument()
  })

  it('cannot be moved by someone who may only view, but the card still opens the record', async () => {
    useAuthStore.setState({ user: { user_id: 'v', name: 'V', roles: ['viewer'] }, permissions: ['recruit:view'] })
    list([cand({ current_status: '待审', name: '候选人1' })])
    const move = vi.spyOn(candidateApi, 'changeStatus')
    renderWithProviders(<KanbanPage />)
    const card = await screen.findByTestId('kanban-card')
    expect(card).toHaveAttribute('aria-disabled', 'true')
    await act(async () => { drop(1, '面试中') })
    expect(move).not.toHaveBeenCalled()
    expect(namesIn('待审')).toEqual(['候选人1'])
    await userEvent.click(card)
    expect(await screen.findByRole('dialog', { name: '候选人详情 - 候选人1' })).toBeInTheDocument()
  })
})
