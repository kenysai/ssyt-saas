import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useQuery } from '@tanstack/react-query'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { candidateApi, poolApi, type Job, type PoolCandidate } from '../api'
import type { PoolMatcher } from '../poolMatch'
import { FindFromPoolDialog } from './FindFromPoolDialog'

const ok = <T,>(data: T) => ({ success: true, data }) as never
const page = (items: PoolCandidate[]) => ok({ items, total: items.length, page: 1, page_size: 500 })
const apiError = (status: number, code: string) => Object.assign(new Error('Request failed'), { response: { status, data: { success: false, error: { code, message: 'x' } } } })

const job = { id: 3, title: '后端工程师', department: '研发', project_team_id: 1, project_team_name: '蚂蚁CMS', base_location: '无锡', job_description: '3 年以上 Go 经验，本科', status: '招聘中', headcount: 2, salary_min: 20, salary_max: 30 } as unknown as Job

const person = (id: number, over: Partial<PoolCandidate>) =>
  ({ id, name: `人${id}`, phone: `1380000000${id}`, base_city: '无锡', reserve_direction: '后端', reserve_reason: '暂无编制', reserve_tags: ['Go'], years_of_experience: 5, expected_salary: '25K', education: { highest_degree: '本科' }, created_by_name: '王HR', candidate_scope: 'pool', ...over }) as unknown as PoolCandidate

const strong = person(1, { name: '强匹配者' })
const middling = person(2, { name: '一般者', reserve_direction: '前端', base_city: '北京', reserve_tags: ['React'] })
const unknown = person(3, { name: '待确认者', reserve_direction: null, base_city: '未知', reserve_tags: [], years_of_experience: 0, expected_salary: '', education: null })

beforeEach(() => {
  vi.spyOn(poolApi, 'list').mockResolvedValue(page([unknown, middling, strong]))
})
afterEach(() => vi.restoreAllMocks())

const open = (props: Partial<Parameters<typeof FindFromPoolDialog>[0]> = {}) => {
  const onClose = vi.fn()
  renderWithProviders(<FindFromPoolDialog job={job} onClose={onClose} {...props} />)
  return { onClose }
}
const names = () => screen.getAllByRole('checkbox').map((c) => document.querySelector(`label[for="${c.id}"]`)?.textContent?.replace('选择 ', ''))

describe('FindFromPoolDialog', () => {
  it('lists the pool by rule score, the best first and the ones that cannot be scored last, and says it is not AI', async () => {
    open()
    await screen.findByText('强匹配者')
    expect(names()).toEqual(['强匹配者', '一般者', '待确认者'])
    expect(screen.getByText(/规则匹配不是 AI 评分/)).toBeInTheDocument()
    const strongRow = screen.getByText('强匹配者').closest('tr')!
    expect(within(strongRow).getByText('100')).toBeInTheDocument()
    expect(within(strongRow).getByText('强匹配')).toBeInTheDocument()
    const unknownRow = screen.getByText('待确认者').closest('tr')!
    expect(within(unknownRow).getByText('待计算')).toBeInTheDocument()
    expect(within(unknownRow).getByText(/待确认 · 不扣分/)).toBeInTheDocument()
  })

  it('reads the whole pool in the light form, newest first', async () => {
    open()
    await screen.findByText('强匹配者')
    expect(poolApi.list).toHaveBeenCalledWith({ light: true, page: 1, page_size: 500, sort: 'reserved_desc' })
  })

  it('filters by the keyword, the direction and the city', async () => {
    open()
    await screen.findByText('强匹配者')
    await userEvent.type(screen.getByPlaceholderText('姓名 / 方向 / 技能'), 'react')
    expect(names()).toEqual(['一般者'])
    await userEvent.click(screen.getByRole('button', { name: '清空筛选' }))
    expect(names()).toHaveLength(3)

    await userEvent.click(screen.getByRole('combobox', { name: '城市' }))
    await userEvent.click(await screen.findByText('北京', { selector: '.ant-select-item-option-content' }))
    expect(names()).toEqual(['一般者'])
  })

  it('tells that nobody fits the filters, and that the pool itself is empty', async () => {
    open()
    await screen.findByText('强匹配者')
    await userEvent.type(screen.getByPlaceholderText('姓名 / 方向 / 技能'), '没有这个人')
    expect(await screen.findByText('没有符合当前条件的储备人才')).toBeInTheDocument()
    expect(screen.getByText(/尝试放宽/)).toBeInTheDocument()
  })

  it('says so when the pool has nobody the viewer may see', async () => {
    vi.mocked(poolApi.list).mockResolvedValue(page([]))
    open()
    expect(await screen.findByText('当前数据权限范围内暂无可激活的储备人才。')).toBeInTheDocument()
  })

  it('shows a failure with a retry when the pool cannot be read, and the list when the retry works', async () => {
    vi.mocked(poolApi.list).mockRejectedValueOnce(new Error('boom'))
    open()
    expect(await screen.findByText('储备候选人加载失败')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('强匹配者')).toBeInTheDocument()
  })

  it('cannot go on before somebody is chosen', async () => {
    open()
    await screen.findByText('强匹配者')
    expect(screen.getByRole('button', { name: /下一步/ })).toBeDisabled()
    await userEvent.click(screen.getByRole('checkbox', { name: '选择 强匹配者' }))
    expect(screen.getByRole('button', { name: /下一步/ })).toBeEnabled()
    expect(screen.getByText('已选 1 人 · 批量上限 20')).toBeInTheDocument()
  })

  it('refuses the twenty-first person and says why', async () => {
    const many = Array.from({ length: 22 }, (_, i) => person(100 + i, { name: `批量${100 + i}` }))
    vi.mocked(poolApi.list).mockResolvedValue(page(many))
    open()
    await screen.findByText('批量100')
    for (const p of many.slice(0, 20)) await userEvent.click(screen.getByRole('checkbox', { name: `选择 ${p.name}` }))
    expect(screen.getByText('已选 20 人 · 批量上限 20')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('checkbox', { name: '选择 批量120' }))
    expect(await screen.findByText('本次最多选择 20 人。')).toBeInTheDocument()
    expect(screen.getByText('已选 20 人 · 批量上限 20')).toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: '选择 批量120' })).not.toBeChecked()
  })

  it('takes the first twenty of the shown ones with "select all shown", and says the rest were left', async () => {
    const many = Array.from({ length: 22 }, (_, i) => person(100 + i, { name: `批量${100 + i}` }))
    vi.mocked(poolApi.list).mockResolvedValue(page(many))
    open()
    await screen.findByText('批量100')
    await userEvent.click(screen.getByRole('button', { name: '全选当前结果' }))
    expect(await screen.findByText('当前结果 22 人；已按上限选择前 20 人，其余未选。')).toBeInTheDocument()
    expect(screen.getByText('已选 20 人 · 批量上限 20')).toBeInTheDocument()
  })

  async function chooseAndSubmit(...people: string[]) {
    await screen.findByText(people[0])
    for (const n of people) await userEvent.click(screen.getByRole('checkbox', { name: `选择 ${n}` }))
    await userEvent.click(screen.getByRole('button', { name: /下一步/ }))
    expect(await screen.findByText(/确认将 \d+ 位储备人才激活至“后端工程师”/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '确认并提交' }))
  }

  it('activates one person after the other, and a failure does not stop the rest', async () => {
    const recommend = vi.spyOn(candidateApi, 'recommend')
      .mockResolvedValueOnce(ok({}))
      .mockRejectedValueOnce(apiError(400, 'RECRUIT_RECOMMEND_NOT_ALLOWED'))
      .mockResolvedValueOnce(ok({}))
    open()
    await chooseAndSubmit('强匹配者', '一般者', '待确认者')
    expect(await screen.findByText('处理完成 · 已返回 3 位候选人的独立结果')).toBeInTheDocument()
    // in the order of the pool as it was read, each with its own request
    expect(recommend.mock.calls).toEqual([[3, { job_id: 3 }], [2, { job_id: 3 }], [1, { job_id: 3 }]])
    const results = screen.getAllByTestId('activation-result')
    expect(within(results[0]).getByText('待确认者')).toBeInTheDocument()
    expect(within(results[0]).getByText('成功')).toBeInTheDocument()
    expect(within(results[1]).getByText('一般者')).toBeInTheDocument()
    expect(within(results[1]).getByText('已被处理')).toBeInTheDocument()
    expect(within(results[2]).getByText('强匹配者')).toBeInTheDocument()
    expect(within(results[2]).getByText('成功')).toBeInTheDocument()
  })

  it('sorts what became of each person by the error code, whatever the wording of the server', async () => {
    vi.spyOn(candidateApi, 'recommend')
      .mockRejectedValueOnce(apiError(404, 'RECRUIT_CANDIDATE_NOT_FOUND'))
      .mockRejectedValueOnce(apiError(409, 'RECRUIT_TARGET_JOB_CLOSED'))
      .mockRejectedValueOnce(apiError(500, 'INTERNAL_ERROR'))
    open()
    await chooseAndSubmit('强匹配者', '一般者', '待确认者')
    const results = await screen.findAllByTestId('activation-result')
    expect(within(results[0]).getByText('已不在可见范围')).toBeInTheDocument()
    expect(within(results[1]).getByText('职位已结束')).toBeInTheDocument()
    expect(within(results[1]).getByText(/目标职位已结束招聘/)).toBeInTheDocument()
    expect(within(results[2]).getByText('失败')).toBeInTheDocument()
  })

  it('refreshes the candidates, the vacancies and the project teams after an activation worked, and not after none did', async () => {
    const refetched = { jobs: vi.fn().mockResolvedValue(ok([])), teams: vi.fn().mockResolvedValue(ok([])) }
    function Probe() {
      useQuery({ queryKey: ['jobs'], queryFn: refetched.jobs })
      useQuery({ queryKey: ['project-teams'], queryFn: refetched.teams })
      return null
    }
    vi.spyOn(candidateApi, 'recommend').mockResolvedValueOnce(ok({})).mockRejectedValueOnce(apiError(400, 'RECRUIT_RECOMMEND_NOT_ALLOWED'))
    renderWithProviders(<><Probe /><FindFromPoolDialog job={job} onClose={vi.fn()} /></>)
    await waitFor(() => expect(refetched.jobs).toHaveBeenCalledTimes(1))
    await chooseAndSubmit('强匹配者')
    await screen.findByText('处理完成 · 已返回 1 位候选人的独立结果')
    await waitFor(() => expect(refetched.jobs).toHaveBeenCalledTimes(2))
    expect(refetched.teams).toHaveBeenCalledTimes(2)
  })

  it('does not refresh the vacancies when nobody could be activated', async () => {
    const jobs = vi.fn().mockResolvedValue(ok([]))
    function Probe() {
      useQuery({ queryKey: ['jobs'], queryFn: jobs })
      return null
    }
    vi.spyOn(candidateApi, 'recommend').mockRejectedValue(apiError(400, 'RECRUIT_RECOMMEND_NOT_ALLOWED'))
    renderWithProviders(<><Probe /><FindFromPoolDialog job={job} onClose={vi.fn()} /></>)
    await waitFor(() => expect(jobs).toHaveBeenCalledTimes(1))
    await chooseAndSubmit('强匹配者')
    await screen.findByText('处理完成 · 已返回 1 位候选人的独立结果')
    expect(jobs).toHaveBeenCalledTimes(1)
  })

  it('cannot be closed while the activations run', async () => {
    let release: () => void = () => undefined
    vi.spyOn(candidateApi, 'recommend').mockReturnValue(new Promise((resolve) => { release = () => resolve(ok({})) }) as never)
    const { onClose } = open()
    await chooseAndSubmit('强匹配者')
    expect(await screen.findByRole('status')).toHaveTextContent('正在逐项激活储备人才')
    expect(screen.getByRole('button', { name: '关闭' })).toBeDisabled()
    await userEvent.keyboard('{Escape}')
    expect(onClose).not.toHaveBeenCalled()
    release()
    expect(await screen.findByText('处理完成 · 已返回 1 位候选人的独立结果')).toBeInTheDocument()
  })

  it('goes back from the confirmation without sending anything', async () => {
    const recommend = vi.spyOn(candidateApi, 'recommend')
    open()
    await screen.findByText('强匹配者')
    await userEvent.click(screen.getByRole('checkbox', { name: '选择 强匹配者' }))
    await userEvent.click(screen.getByRole('button', { name: /下一步/ }))
    await userEvent.click(await screen.findByRole('button', { name: '返回调整' }))
    expect(await screen.findByRole('checkbox', { name: '选择 强匹配者' })).toBeChecked()
    expect(recommend).not.toHaveBeenCalled()
  })

  it('goes on with another choice after the result, from a fresh read of the pool', async () => {
    vi.spyOn(candidateApi, 'recommend').mockResolvedValue(ok({}))
    open()
    await chooseAndSubmit('强匹配者')
    await screen.findByText('处理完成 · 已返回 1 位候选人的独立结果')
    vi.mocked(poolApi.list).mockClear()
    await userEvent.click(screen.getByRole('button', { name: '继续从储备池找人' }))
    await waitFor(() => expect(poolApi.list).toHaveBeenCalled())
    expect(await screen.findByText('已选 0 人 · 批量上限 20')).toBeInTheDocument()
  })

  it('takes another way of matching in place of the rules', async () => {
    const reverse: PoolMatcher = { match: (c) => ({ score: c.id === 3 ? 99 : 10, missing: [] }) }
    open({ matcher: reverse })
    await screen.findByText('强匹配者')
    expect(names()).toEqual(['待确认者', '一般者', '强匹配者']) // the first by the other matcher, the others tied: as read
  })
})
