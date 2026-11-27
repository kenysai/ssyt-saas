import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, onboardingApi, type OnboardingItem, type OnboardingOverview } from '../api'
import { presetDateTo } from '../offerUtils'
import { OnboardingOverviewPage } from './OnboardingOverviewPage'

// The page sends the user to the employee form; the router is not what is being tested, the destination is.
const nav = vi.hoisted(() => ({ to: vi.fn() }))
vi.mock('react-router-dom', async (importOriginal) => {
  const actual = await importOriginal<typeof import('react-router-dom')>()
  return { ...actual, useNavigate: () => nav.to }
})

const ok = <T,>(data: T) => ({ success: true as const, data })

const item = (id: number, extra: Partial<OnboardingItem> = {}): OnboardingItem => ({
  candidate_id: id, name: `候选人${id}`, job_title: '后端工程师', project_team_name: '平台组', offer_status: '已接受', onboard_date: '2026-11-16', days_until_onboard: 12,
  risk: 'later', offer_signed_date: '2026-10-22', owner_name: 'HR 小李', updated_at: '2026-10-22T08:00:00Z', ...extra,
})
const overview = (items: OnboardingItem[], extra: Partial<OnboardingOverview> = {}): OnboardingOverview => ({
  items, total: items.length, page: 1, page_size: 100, total_count: 9, overdue_count: 2, within7_count: 3, pending_date_count: 4, job_options: [], project_team_options: [], ...extra,
})

beforeEach(() => {
  // jsdom has no layout; give the grid a size so it renders its rows.
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1600)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1600)
})
afterEach(() => vi.restoreAllMocks())

const show = (data: OnboardingOverview = overview([item(1), item(2, { risk: 'overdue', days_until_onboard: -3 })])) => {
  const spy = vi.spyOn(onboardingApi, 'list').mockResolvedValue(ok(data) as never)
  renderWithProviders(<OnboardingOverviewPage />)
  return spy
}
const lastParams = (spy: ReturnType<typeof show>) => spy.mock.calls[spy.mock.calls.length - 1][0]
const rowOf = async (text: string) => (await screen.findByText(text)).closest('tr') as HTMLElement

describe('OnboardingOverviewPage', () => {
  it('asks for the first page with the defaults: nearest start first, no filter', async () => {
    const spy = show()
    await screen.findByText('候选人1')
    expect(spy).toHaveBeenCalledWith({ keyword: '', risk: 'all', sort: 'date_asc', date_to: undefined, page: 1, page_size: 20 })
  })

  it('shows the four figures of the whole, which the filters do not change', async () => {
    show()
    await screen.findByText('候选人1')
    expect(screen.getByText(/当前待入职总人数/).textContent).toContain('9')
    expect(screen.getByText(/^已逾期:/).textContent).toContain('2')
    expect(screen.getByText(/临期（未来 7 天入职）/).textContent).toContain('3')
    expect(screen.getByText(/^日期待确认:/).textContent).toContain('4')
  })

  it('says what the scope of the list is', async () => {
    show()
    await screen.findByText('候选人1')
    await userEvent.hover(screen.getByTestId('info-hint'))
    expect(await screen.findByText(/当前存量口径/)).toBeInTheDocument()
  })

  it('shows each person with the start day and how near it is, the risk and the owner', async () => {
    show()
    const first = await rowOf('候选人1')
    expect(within(first).getByText('2026-11-16')).toBeInTheDocument()
    expect(within(first).getByText('距入职 12 天')).toBeInTheDocument()
    expect(within(first).getByText('正常')).toBeInTheDocument()
    expect(within(first).getByText('HR 小李')).toBeInTheDocument()
    expect(within(first).getByText('已接受')).toBeInTheDocument()
    const second = await rowOf('候选人2')
    expect(within(second).getByText('已逾期 3 天')).toBeInTheDocument()
    expect(within(second).getByText('已逾期')).toBeInTheDocument()
  })

  it('shows "to be confirmed" for a person with no date, and "—" for what is missing', async () => {
    show(overview([item(1, { onboard_date: null, days_until_onboard: null, risk: 'no-date', offer_status: null, job_title: null, project_team_name: null, owner_name: null, offer_signed_date: null })]))
    const r = await rowOf('候选人1')
    expect(within(r).getAllByText('待确认').length).toBeGreaterThanOrEqual(3) // the date, the risk and the day the offer was sent
    expect(within(r).getByText('日期待确认')).toBeInTheDocument()
    expect(within(r).getAllByText('—').length).toBeGreaterThanOrEqual(4)
  })

  it('searches by the keyword once Enter is pressed, from the first page', async () => {
    const spy = show()
    await screen.findByText('候选人1')
    await userEvent.type(screen.getByPlaceholderText('搜索姓名或岗位'), '张{Enter}')
    await waitFor(() => expect(lastParams(spy)).toMatchObject({ keyword: '张', page: 1 }))
  })

  it('filters by risk', async () => {
    const spy = show()
    await screen.findByText('候选人1')
    await userEvent.click(screen.getByRole('combobox', { name: '风险状态' }))
    await userEvent.click(await screen.findByText('日期待确认', { selector: '.ant-select-item-option-content' }))
    await waitFor(() => expect(lastParams(spy)).toMatchObject({ risk: 'no-date' }))
  })

  it('takes a quick date filter as "up to that many days from today (Beijing)", warns what it hides, and can be taken off', async () => {
    const spy = show()
    await screen.findByText('候选人1')
    await userEvent.click(screen.getByRole('button', { name: '14 天内' }))
    await waitFor(() => expect(lastParams(spy).date_to).toBe(presetDateTo(14)))
    expect(await screen.findByText(/日期范围筛选已暂不显示 4 位“待确认”人员/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '清空日期范围' }))
    await waitFor(() => expect(lastParams(spy).date_to).toBeUndefined())
    expect(screen.queryByText(/日期范围筛选已暂不显示/)).not.toBeInTheDocument()
  })

  it('takes the quick date filter off when it is pressed again', async () => {
    const spy = show()
    await screen.findByText('候选人1')
    await userEvent.click(screen.getByRole('button', { name: '30 天内' }))
    await waitFor(() => expect(lastParams(spy).date_to).toBe(presetDateTo(30)))
    await userEvent.click(screen.getByRole('button', { name: '30 天内' }))
    await waitFor(() => expect(lastParams(spy).date_to).toBeUndefined())
  })

  it('clears every filter at once', async () => {
    const spy = show()
    await screen.findByText('候选人1')
    await userEvent.type(screen.getByPlaceholderText('搜索姓名或岗位'), '张{Enter}')
    await userEvent.click(screen.getByRole('button', { name: '临期' }))
    await waitFor(() => expect(lastParams(spy)).toMatchObject({ keyword: '张', date_to: presetDateTo(7) }))
    await userEvent.click(screen.getByRole('button', { name: '清除这些筛选' }))
    await waitFor(() => expect(lastParams(spy)).toMatchObject({ keyword: '', risk: 'all', sort: 'date_asc', date_to: undefined }))
    expect(screen.getByPlaceholderText('搜索姓名或岗位')).toHaveValue('')
  })

  it('sorts by the start date, the day the candidate signed and the last update, the server doing the sorting', async () => {
    const spy = show()
    await screen.findByText('候选人1')
    await userEvent.click(screen.getByRole('columnheader', { name: /约定入职日期/ }))
    await waitFor(() => expect(lastParams(spy).sort).toBe('date_desc'))
    await userEvent.click(screen.getByRole('columnheader', { name: /Offer 签收日期/ }))
    await waitFor(() => expect(lastParams(spy).sort).toBe('offer_signed_asc'))
    await userEvent.click(screen.getByRole('columnheader', { name: /最后更新时间/ }))
    await waitFor(() => expect(lastParams(spy).sort).toBe('updated_asc'))
  })

  it('opens the read-only details of a person, with what they cannot see here said', async () => {
    show()
    await userEvent.click(await screen.findByRole('button', { name: '候选人1' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('候选人1 · 概览详情')).toBeInTheDocument()
    expect(within(dialog).getByText('平台组')).toBeInTheDocument()
    expect(within(dialog).getByText('距入职 12 天')).toBeInTheDocument()
    expect(within(dialog).getByText(/未因本概览扩大权限/)).toBeInTheDocument()
    await userEvent.click(within(dialog).getAllByRole('button', { name: '关闭' })[0])
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('says nobody is waiting when the list is empty', async () => {
    show(overview([], { total_count: 0, overdue_count: 0, within7_count: 0, pending_date_count: 0 }))
    expect(await screen.findByText('没有符合条件的待入职人员')).toBeInTheDocument()
  })

  it('refreshes', async () => {
    const spy = show()
    await screen.findByText('候选人1')
    const calls = spy.mock.calls.length
    await userEvent.click(screen.getByRole('button', { name: '刷新' }))
    await waitFor(() => expect(spy.mock.calls.length).toBeGreaterThan(calls))
  })

  it.each([
    ['a 404', (s: ReturnType<typeof vi.spyOn>) => s.mockRejectedValue(Object.assign(new Error('x'), { response: { status: 404, data: 'page not found' } }))],
    ['an error envelope', (s: ReturnType<typeof vi.spyOn>) => s.mockResolvedValue({ success: false, error: { code: 'X', message: 'x' } })],
    ['a body of another shape', (s: ReturnType<typeof vi.spyOn>) => s.mockResolvedValue({ success: true, data: { unexpected: true } })],
  ])('shows a failure with a retry, not a crash, on %s', async (_name, arrange) => {
    const spy = vi.spyOn(onboardingApi, 'list')
    arrange(spy as never)
    renderWithProviders(<OnboardingOverviewPage />)
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
    spy.mockResolvedValue(ok(overview([item(1)])) as never)
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('候选人1')).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByText(/加载失败/)).not.toBeInTheDocument())
  })
})

describe('OnboardingOverviewPage: acting on a person', () => {
  beforeEach(() => {
    useAuthStore.setState({ user: { user_id: 'me', name: 'Me', roles: ['admin'] }, permissions: [] })
    nav.to.mockClear()
  })
  afterEach(() => useAuthStore.setState({ user: null, permissions: [] }))

  it('starts someone through the employee form made from their accepted offer', async () => {
    show()
    const row = await rowOf('候选人1')
    await userEvent.click(within(row).getByRole('button', { name: '入职' }))
    expect(nav.to).toHaveBeenCalledWith('/employees?from_candidate=1')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument() // clicking the row's button did not open the overview
  })

  it('cannot start someone who has no accepted offer', async () => {
    show(overview([item(1, { offer_status: null })]))
    const row = await rowOf('候选人1')
    expect(within(row).getByRole('button', { name: '入职' })).toBeDisabled()
  })

  it('rejects with a required reason, and leaves the talent pool box out', async () => {
    const move = vi.spyOn(candidateApi, 'changeStatus').mockResolvedValue(ok({}) as never)
    show()
    const row = await rowOf('候选人1')
    await userEvent.click(within(row).getByRole('button', { name: '淘汰' }))
    const dialog = await screen.findByRole('dialog')
    // someone waiting to start cannot go into the talent pool, so the box that would send them there is not shown
    expect(within(dialog).queryByText(/同时存入储备人才库/)).not.toBeInTheDocument()
    const confirm = within(dialog).getByRole('button', { name: '确认淘汰' })
    expect(confirm).toBeDisabled()
    await userEvent.click(within(dialog).getByRole('button', { name: '其他' }))
    await userEvent.type(within(dialog).getByLabelText('补充说明'), '没来报到')
    await userEvent.click(confirm)
    await waitFor(() => expect(move).toHaveBeenCalledWith(1, { status: '淘汰', reason: '其他', note: '没来报到' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('keeps the dialog open when the server refuses, so the reason is not lost', async () => {
    vi.spyOn(candidateApi, 'changeStatus').mockRejectedValue({ response: { status: 404, data: { error: { code: 'RECRUIT_CANDIDATE_NOT_FOUND', message: 'x' } } } })
    show()
    const row = await rowOf('候选人1')
    await userEvent.click(within(row).getByRole('button', { name: '淘汰' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(within(dialog).getByRole('button', { name: '其他' }))
    await userEvent.type(within(dialog).getByLabelText('补充说明'), '没来报到')
    await userEvent.click(within(dialog).getByRole('button', { name: '确认淘汰' }))
    await waitFor(() => expect(candidateApi.changeStatus).toHaveBeenCalled())
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  it('shows no actions to someone who may only view', async () => {
    useAuthStore.setState({ user: { user_id: 'v', name: 'V', roles: ['viewer'] }, permissions: ['recruit:view'] })
    show()
    await screen.findByText('候选人1')
    expect(screen.queryByRole('button', { name: '入职' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '淘汰' })).not.toBeInTheDocument()
  })
})
