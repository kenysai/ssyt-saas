import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { districtApi, type District } from '@/modules/district/api'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, jobApi, teamApi, type CandidateListItem } from '../api'
import { CandidateListPage } from './CandidateListPage'

const ok = <T,>(data: T) => ({ success: true, data }) as never

// The 省-市 dictionary as the API answers it: a province with its cities under it.
const districts: District[] = [
  { code: '330000', name: '浙江', level: 1, parent_code: null },
  { code: '330100', name: '杭州', level: 2, parent_code: '330000' },
  { code: '330600', name: '绍兴', level: 2, parent_code: '330000' },
]

const row = (over: Partial<CandidateListItem>): CandidateListItem => ({
  id: 1, name: '张三', phone: '138', current_status: '待审', analysis_status: 'done', ai_match_score: 82, job_title: '后端',
  project_team_name: '云图组', base_city: '', district_code: null, expected_salary: '', interview_count: 0,
  created_at: '2026-10-01T00:00:00Z', deleted_at: null, has_active_duplicate: false, analysis_started_at: null, analysis_error: null,
  ai_parsed_info: null, ai_mandatory_check: null, exam_score: null, exam_recommendation: null, ...over,
}) as unknown as CandidateListItem
const page = (items: CandidateListItem[]) => ok({ items, total: items.length, page: 1, page_size: 20 })

beforeEach(() => {
  useAuthStore.setState({ permissions: ['recruit:view'], user: { user_id: 'u', name: 'u', roles: [] } })
  vi.spyOn(districtApi, 'list').mockResolvedValue(ok(districts))
  vi.spyOn(candidateApi, 'creatorOptions').mockResolvedValue(ok([]))
  vi.spyOn(jobApi, 'list').mockResolvedValue(ok([]))
  vi.spyOn(teamApi, 'list').mockResolvedValue(ok([]))
})
afterEach(() => { vi.restoreAllMocks(); useAuthStore.setState({ user: null, permissions: [] }) })

const openFilters = () => userEvent.click(screen.getByRole('button', { name: /筛选/ }))
// The grid row of a candidate, found by the name in its first cell.
const rowOf = async (name: string) => (await screen.findByText(name)).closest('tr') as HTMLElement
// The Base城市 control of the filter row: the 省-市 picker, and the box 其他（手填）opens under it.
const cityPicker = () => screen.getByRole('combobox', { name: 'Base 城市' })
const cityText = () => screen.getByRole('textbox', { name: '其他城市' })
const cityPanel = () => document.querySelector('.ant-cascader-dropdown:not(.ant-select-dropdown-hidden)') as HTMLElement
// Picking a district by name: 浙江 is a province (its cities open beside it), 绍兴 a city under it.
const pickCity = async (...names: string[]) => {
  if (cityPicker().getAttribute('aria-expanded') !== 'true') await userEvent.click(cityPicker())
  for (const name of names) await userEvent.click(await within(cityPanel()).findByTitle(name))
}

describe('CandidateListPage: the city column and the city filter', () => {
  it('shows the district by its 省 / 市 name, and the city typed by hand as it was typed', async () => {
    vi.spyOn(candidateApi, 'list').mockResolvedValue(page([
      row({ id: 1, name: '甲', district_code: '330100', district_name: '浙江 / 杭州' }),
      row({ id: 2, name: '乙', base_city: '火星基地' }),
      row({ id: 3, name: '丙' }),
    ]))
    renderWithProviders(<CandidateListPage />)
    expect(within(await rowOf('甲')).getByText('浙江 / 杭州')).toBeInTheDocument()
    expect(within(await rowOf('乙')).getByText('火星基地')).toBeInTheDocument()
    expect(within(await rowOf('丙')).getAllByText('-').length).toBeGreaterThanOrEqual(1)
  })

  it('asks the server for the district code, a province taking in the cities under it', async () => {
    const list = vi.spyOn(candidateApi, 'list').mockResolvedValue(page([]))
    renderWithProviders(<CandidateListPage />)
    await openFilters()
    await pickCity('浙江')
    await vi.waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ district_code: '330000' })))
    await pickCity('浙江', '绍兴')
    await vi.waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ district_code: '330600' })))
    expect(list.mock.calls.at(-1)![0]).not.toHaveProperty('base_city')
  })

  it('asks by text for a city outside the dictionary, and gives up the text for a district', async () => {
    const list = vi.spyOn(candidateApi, 'list').mockResolvedValue(page([]))
    renderWithProviders(<CandidateListPage />)
    await openFilters()
    await pickCity('其他（手填）')
    await userEvent.type(cityText(), '火星基地')
    await vi.waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ base_city: '火星基地' })))
    expect(list.mock.calls.at(-1)![0]).not.toHaveProperty('district_code')

    // a district is the stronger answer: it replaces the typed text, and it is a code that is sent
    await pickCity('浙江', '杭州')
    await vi.waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ district_code: '330100' })))
    expect(list.mock.calls.at(-1)![0]).not.toHaveProperty('base_city')

    // the clear box of the picker empties the row again: neither side is sent
    await userEvent.click(cityPicker().closest('.ant-select')!.querySelector('.ant-select-clear') as HTMLElement)
    await vi.waitFor(() => expect(list.mock.calls.at(-1)![0].district_code).toBeUndefined())
    expect(list.mock.calls.at(-1)![0].base_city).toBeFalsy()
  })
})
