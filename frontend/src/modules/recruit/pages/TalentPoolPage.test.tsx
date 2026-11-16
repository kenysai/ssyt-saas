import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, poolApi, type PoolCandidate } from '../api'
import { TalentPoolPage } from './TalentPoolPage'

const ok = <T,>(data: T) => ({ success: true, data }) as never
const page = (items: PoolCandidate[]) => ok({ items, total: items.length, page: 1, page_size: 20 })
const DAY = 24 * 60 * 60 * 1000

const zhang = {
  id: 7, name: '张三', phone: '13800000001', age: 29, base_city: '无锡', current_status: '面试中', ai_match_score: 88,
  reserve_direction: '前端', reserve_reason: '薪资未谈拢', reserve_tags: ['React', 'Vue', 'TS', 'Node', 'Webpack', 'Vite'], reserve_note: '沟通顺畅，下季度再联系',
  reserved_at: new Date(Date.now() - 3 * DAY).toISOString(), years_of_experience: 5, expected_salary: '25K', education: { highest_degree: '本科' }, created_by_name: '王HR', candidate_scope: 'pool',
} as unknown as PoolCandidate
const li = { ...zhang, id: 8, name: '李四', reserve_direction: '后端', reserve_reason: '暂无编制', reserve_tags: [], reserve_note: null, reserved_at: new Date().toISOString(), education: null, created_by_name: '赵HR' } as unknown as PoolCandidate

const setPermissions = (...permissions: string[]) => useAuthStore.setState({ permissions, user: { user_id: 'u', name: 'u', roles: [] } })

beforeEach(() => {
  setPermissions('recruit:view', 'recruit:edit')
  vi.spyOn(poolApi, 'list').mockResolvedValue(page([zhang, li]))
  vi.spyOn(poolApi, 'stats').mockResolvedValue(ok({ total: 12, monthly_new: 4, monthly_activated: 2 }))
  vi.spyOn(candidateApi, 'creatorOptions').mockResolvedValue(ok([]))
})
afterEach(() => vi.restoreAllMocks())

const lastParams = () => vi.mocked(poolApi.list).mock.calls.at(-1)![0]

describe('TalentPoolPage', () => {
  it('shows the three figures of the pool and one row for each person', async () => {
    renderWithProviders(<TalentPoolPage />)
    expect(await screen.findByText('张三')).toBeInTheDocument()
    expect(screen.getByText('李四')).toBeInTheDocument()
    expect(await screen.findByText(/储备总人数/)).toHaveTextContent('储备总人数: 12')
    expect(screen.getByText(/本月新增/)).toHaveTextContent('本月新增: 4')
    expect(screen.getByText(/本月提取至岗位/)).toHaveTextContent('本月提取至岗位: 2')
  })

  it('shows what was put away and for how long, and neither a matching score nor a stage', async () => {
    renderWithProviders(<TalentPoolPage />)
    await screen.findByText('张三')
    expect(screen.getByText('存了 3 天')).toBeInTheDocument()
    expect(screen.getByText('今天存入')).toBeInTheDocument()
    expect(screen.getByText('薪资未谈拢')).toBeInTheDocument()
    expect(screen.getByText('沟通顺畅，下季度再联系')).toBeInTheDocument()
    expect(screen.getByText('本科')).toBeInTheDocument()
    expect(screen.getByText('王HR')).toBeInTheDocument()
    // at most four tags are shown, the rest as a count
    expect(screen.getByText('Node')).toBeInTheDocument()
    expect(screen.queryByText('Webpack')).not.toBeInTheDocument()
    expect(screen.getByText('+2')).toBeInTheDocument()
    // the pool is not the pipeline: no score (88 was the AI score of an earlier analysis), no status column
    expect(screen.queryByText('88')).not.toBeInTheDocument()
    expect(screen.queryByRole('columnheader', { name: /匹配/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('columnheader', { name: /状态/ })).not.toBeInTheDocument()
    expect(screen.queryByText('面试中')).not.toBeInTheDocument()
  })

  it('asks for the pool, newest first, and the oldest first when the saved column is sorted ascending', async () => {
    renderWithProviders(<TalentPoolPage />)
    await screen.findByText('张三')
    expect(lastParams()).toMatchObject({ sort: 'reserved_desc', page: 1, page_size: 20 })
    await userEvent.click(screen.getByRole('columnheader', { name: /入库时长/ }))
    await waitFor(() => expect(lastParams()).toMatchObject({ sort: 'reserved_asc', page: 1 }))
  })

  it('sends the keyword on Enter, and the direction and the reason at once', async () => {
    renderWithProviders(<TalentPoolPage />)
    await screen.findByText('张三')
    await userEvent.type(screen.getByPlaceholderText(/简历全文/), 'k8s{Enter}')
    await waitFor(() => expect(lastParams()).toMatchObject({ keyword: 'k8s' }))

    await userEvent.click(screen.getByRole('combobox', { name: '方向' }))
    await userEvent.click(await screen.findByText('后端', { selector: '.ant-select-item-option-content' }))
    await waitFor(() => expect(lastParams()).toMatchObject({ direction: '后端', keyword: 'k8s' }))

    await userEvent.click(screen.getByRole('combobox', { name: '储备原因' }))
    await userEvent.click(await screen.findByText('暂无编制', { selector: '.ant-select-item-option-content' }))
    await waitFor(() => expect(lastParams()).toMatchObject({ reserve_reason: '暂无编制', direction: '后端' }))
  })

  it('sends the tag, the degree and the years of the "more filters"', async () => {
    renderWithProviders(<TalentPoolPage />)
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    // antd's popover has no `presentation` wrapper: it is found by the first field it holds.
    await userEvent.type(await screen.findByLabelText('标签'), 'Go')
    await userEvent.type(screen.getByLabelText('年限下限'), '3')
    await userEvent.type(screen.getByLabelText('年限上限'), '8')
    await userEvent.click(screen.getByRole('combobox', { name: '学历' }))
    await userEvent.click(await screen.findByText('硕士', { selector: '.ant-select-item-option-content' }))
    await waitFor(() => expect(lastParams()).toMatchObject({ tag: 'Go', years_min: 3, years_max: 8, degree: '硕士' }))
  })

  it('does not send a number of years that is not a whole number', async () => {
    renderWithProviders(<TalentPoolPage />)
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    await userEvent.type(await screen.findByLabelText('年限下限'), 'abc')
    await waitFor(() => expect(poolApi.list).toHaveBeenCalled())
    expect(lastParams().years_min).toBeUndefined()
  })

  it('tells an empty pool from a filter that finds nobody, and clears the filter from there', async () => {
    vi.mocked(poolApi.list).mockResolvedValue(page([]))
    renderWithProviders(<TalentPoolPage />)
    expect(await screen.findByText(/尚无储备人才/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '去上传简历' })).toBeInTheDocument()

    await userEvent.type(screen.getByPlaceholderText(/简历全文/), 'nobody{Enter}')
    expect(await screen.findByText('没有符合条件的储备人才')).toBeInTheDocument()
    expect(screen.queryByText(/尚无储备人才/)).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '清除这些筛选' }))
    await waitFor(() => expect(lastParams()).toMatchObject({ keyword: '' }))
    expect(await screen.findByText(/尚无储备人才/)).toBeInTheDocument()
  })

  it('hides the upload and the remove buttons from who may only view', async () => {
    setPermissions('recruit:view')
    renderWithProviders(<TalentPoolPage />)
    await screen.findByText('张三')
    expect(screen.queryByRole('button', { name: '上传简历存入储备库' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '批量上传简历' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '移出 张三' })).not.toBeInTheDocument()
  })

  it('asks before taking a person out, says the record goes to the recycle bin (and promises no number of days), and removes', async () => {
    const remove = vi.spyOn(candidateApi, 'remove').mockResolvedValue(ok(null))
    renderWithProviders(<TalentPoolPage />)
    await userEvent.click(await screen.findByRole('button', { name: '移出 张三' }))
    const dialog = await screen.findByRole('dialog')
    expect(dialog.textContent).toContain('确认将「张三」移出储备人才库')
    expect(dialog.textContent).toContain('回收站')
    expect(dialog.textContent).not.toContain('30')
    expect(remove).not.toHaveBeenCalled()
    await userEvent.click(within(dialog).getByRole('button', { name: '移出' }))
    await waitFor(() => expect(remove).toHaveBeenCalledWith(7))
  })

  it('keeps the person and words the error when the remove fails', async () => {
    vi.spyOn(candidateApi, 'remove').mockRejectedValue(Object.assign(new Error('x'), { response: { status: 404, data: { success: false, error: { code: 'RECRUIT_CANDIDATE_NOT_FOUND', message: 'server wording' } } } }))
    renderWithProviders(<TalentPoolPage />)
    await userEvent.click(await screen.findByRole('button', { name: '移出 张三' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '移出' }))
    expect(await screen.findByText('候选人不存在')).toBeInTheDocument()
    expect(screen.queryByText('server wording')).not.toBeInTheDocument()
  })

  it('shows a failure with a retry when the list cannot be read', async () => {
    vi.mocked(poolApi.list).mockRejectedValue(Object.assign(new Error('x'), { response: { status: 500, data: 'oops' } }))
    renderWithProviders(<TalentPoolPage />)
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
  })

  it('still shows the list, with dashes for the figures, when the figures cannot be read', async () => {
    vi.mocked(poolApi.stats).mockRejectedValue(Object.assign(new Error('x'), { response: { status: 404, data: 'page not found' } }))
    renderWithProviders(<TalentPoolPage />)
    expect(await screen.findByText('张三')).toBeInTheDocument()
    await waitFor(() => expect(poolApi.stats).toHaveBeenCalled())
    expect(screen.getByText(/储备总人数/)).toHaveTextContent('储备总人数: —')
    expect(screen.queryByText(/加载失败/)).not.toBeInTheDocument()
  })

  it('shows dashes too for figures that came back in another shape', async () => {
    vi.mocked(poolApi.stats).mockResolvedValue(ok({ unexpected: true }))
    renderWithProviders(<TalentPoolPage />)
    expect(await screen.findByText('张三')).toBeInTheDocument()
    expect(screen.getByText(/本月新增/)).toHaveTextContent('本月新增: —')
  })

  it('sends a batch edit read off its own form: what is ticked, and what is filled under it', async () => {
    const edit = vi.spyOn(poolApi, 'edit').mockResolvedValue(ok(null))
    renderWithProviders(<TalentPoolPage />)
    await screen.findByText('张三')
    await userEvent.click(screen.getAllByRole('checkbox')[0]) // every row on the page
    await userEvent.click(screen.getByRole('button', { name: '批量修改储备信息' }))
    const dialog = await screen.findByRole('dialog')
    // 方向 is ticked from the start: the value chosen under it is what the batch carries
    await userEvent.click(within(dialog).getByRole('combobox', { name: '方向' }))
    await userEvent.click(await screen.findByText('后端', { selector: '.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-item-option-content' }))
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(edit).toHaveBeenCalledWith(7, { direction: '后端' }))
    expect(edit).toHaveBeenCalledWith(8, { direction: '后端' })
  })

  it('opens the upload dialog on the pool, not on the pipeline', async () => {
    renderWithProviders(<TalentPoolPage />)
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '上传简历存入储备库' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByRole('button', { name: /存入储备库/, pressed: true })).toBeInTheDocument()
  })
})
