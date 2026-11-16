import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { districtApi, type District } from '@/modules/district/api'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, jobApi, teamApi, type CandidateListItem } from '../api'
import { CandidateListPage } from './CandidateListPage'

// The 省-市 dictionary the filter row's city picker reads (a province, and nothing else offered here).
const districts: District[] = [{ code: '330000', name: '浙江', level: 1, parent_code: null }]

const ok = <T,>(data: T) => ({ success: true, data }) as never

// an antd select's pickable items carry their text; the role="option" nodes are a hidden screen-reader copy.
// Only the open popup's items are looked at: a select keeps its list in the document once it has been opened.
const pickOption = async (label: string) =>
  userEvent.click(await screen.findByText(label, { selector: '.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-item-option-content' }))
const row = (over: Partial<CandidateListItem>): CandidateListItem => ({
  id: 1, name: '张三', phone: '138', current_status: '待审', analysis_status: 'done', ai_match_score: 82, job_title: '后端', project_team_name: '云图组', base_city: '无锡', expected_salary: '',
  interview_count: 0, created_at: '2026-10-01T00:00:00Z', deleted_at: null, has_active_duplicate: false, analysis_started_at: null, analysis_error: null,
  ai_parsed_info: null, ai_mandatory_check: null, exam_score: null, exam_recommendation: null, ...over,
}) as unknown as CandidateListItem
const page = (items: CandidateListItem[]) => ok({ items, total: items.length, page: 1, page_size: 20 })

beforeEach(() => {
  useAuthStore.setState({ permissions: ['recruit:view'], user: { user_id: 'u', name: 'u', roles: [] } })
  vi.spyOn(candidateApi, 'creatorOptions').mockResolvedValue(ok([]))
  vi.spyOn(districtApi, 'list').mockResolvedValue(ok(districts))
  vi.spyOn(jobApi, 'list').mockResolvedValue(ok([]))
  vi.spyOn(teamApi, 'list').mockResolvedValue(ok([]))
})
afterEach(() => { vi.restoreAllMocks(); useAuthStore.setState({ user: null, permissions: [] }) })

describe('CandidateListPage written exam column and filter', () => {
  it('shows the best graded score with its recommendation, and a dash for who has none', async () => {
    vi.spyOn(candidateApi, 'list').mockResolvedValue(page([
      row({ id: 1, name: '甲', exam_score: 85, exam_recommendation: '推荐进面' }),
      row({ id: 2, name: '乙', exam_score: 40, exam_recommendation: '不建议' }),
      row({ id: 3, name: '丙' }),
    ]))
    renderWithProviders(<CandidateListPage />)
    expect(await screen.findByRole('columnheader', { name: '笔试' })).toBeInTheDocument()
    expect(await screen.findByText('85')).toBeInTheDocument()
    expect(screen.getByText('推荐进面')).toBeInTheDocument()
    expect(screen.getByText('40')).toBeInTheDocument()
    expect(screen.getByText('不建议')).toBeInTheDocument()
    expect(screen.queryByText('undefined')).not.toBeInTheDocument()
  })

  it('asks the server for the chosen exam result, and "none" for candidates without an exam', async () => {
    const list = vi.spyOn(candidateApi, 'list').mockResolvedValue(page([]))
    renderWithProviders(<CandidateListPage />)
    await userEvent.click(await screen.findByRole('button', { name: '筛选' }))
    // the filter popover's written-exam select, named by the label above it
    const examSelect = () => screen.getByRole('combobox', { name: '笔试结论' })
    await userEvent.click(examSelect())
    await pickOption('谨慎')
    await vi.waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ exam_rec: '谨慎' })))
    await userEvent.click(examSelect())
    await pickOption('未笔试')
    await vi.waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ exam_rec: 'none' })))
  })
})
