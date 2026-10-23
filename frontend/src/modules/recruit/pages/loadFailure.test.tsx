import type { ReactElement } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { archiveApi, candidateApi, jobApi, poolApi, teamApi } from '../api'
import { CandidateListPage } from './CandidateListPage'
import { JobListPage } from './JobListPage'
import { ProjectTeamListPage } from './ProjectTeamListPage'
import { ResumeArchivePage } from './ResumeArchivePage'
import { TalentPoolPage } from './TalentPoolPage'
import { TrashPage } from './TrashPage'

// What a page meets when the server is an old build without the new routes (404), answers with an error envelope,
// or answers with a body of another shape than the page expects: it must show a failure with a retry, not crash,
// since a crash in a page takes the whole application down.
const notFound = () => Object.assign(new Error('Request failed with status code 404'), { response: { status: 404, data: 'page not found' } })

type Spy = MockInstance<(...args: never[]) => unknown>
type Failure = { name: string; arrange: (spy: Spy) => void }
const failures: Failure[] = [
  { name: 'a 404', arrange: (s) => s.mockRejectedValue(notFound()) },
  { name: 'an error envelope', arrange: (s) => s.mockResolvedValue({ success: false, error: { code: 'X', message: 'x' } }) },
  { name: 'a body of another shape', arrange: (s) => s.mockResolvedValue({ success: true, data: { unexpected: true } }) },
  { name: 'an empty body', arrange: (s) => s.mockResolvedValue(undefined) },
]

const ok = <T,>(data: T) => ({ success: true, data }) as never
const emptyPage = ok({ items: [], total: 0, page: 1, page_size: 20 })
const spyOf = (fn: unknown) => vi.mocked(fn as () => unknown) as unknown as Spy

beforeEach(() => {
  useAuthStore.setState({ permissions: ['recruit:view', 'recruit:edit', 'recruit:manage-jobs', 'recruit:archive-view'], user: { user_id: 'u', name: 'u', roles: [] } })
  vi.spyOn(candidateApi, 'list').mockResolvedValue(emptyPage)
  vi.spyOn(candidateApi, 'trash').mockResolvedValue(emptyPage)
  vi.spyOn(candidateApi, 'creatorOptions').mockResolvedValue(ok([]))
  vi.spyOn(jobApi, 'list').mockResolvedValue(ok([]))
  vi.spyOn(teamApi, 'list').mockResolvedValue(ok([]))
  vi.spyOn(poolApi, 'list').mockResolvedValue(emptyPage)
  vi.spyOn(poolApi, 'stats').mockResolvedValue(ok({ total: 0, monthly_new: 0, monthly_activated: 0 }))
  vi.spyOn(archiveApi, 'list').mockResolvedValue(emptyPage)
  vi.spyOn(archiveApi, 'stats').mockResolvedValue(ok({ total: 0, by_sheet: [], batches: [] }))
})
afterEach(() => vi.restoreAllMocks())

const pages: { name: string; page: () => ReactElement; main: () => Spy; good: unknown }[] = [
  { name: 'CandidateListPage', page: () => <CandidateListPage />, main: () => spyOf(candidateApi.list), good: emptyPage },
  { name: 'TrashPage', page: () => <TrashPage />, main: () => spyOf(candidateApi.trash), good: emptyPage },
  { name: 'JobListPage', page: () => <JobListPage />, main: () => spyOf(jobApi.list), good: ok([]) },
  { name: 'ProjectTeamListPage', page: () => <ProjectTeamListPage />, main: () => spyOf(teamApi.list), good: ok([]) },
  { name: 'TalentPoolPage', page: () => <TalentPoolPage />, main: () => spyOf(poolApi.list), good: emptyPage },
  { name: 'ResumeArchivePage', page: () => <ResumeArchivePage />, main: () => spyOf(archiveApi.list), good: emptyPage },
]

describe.each(pages)('$name when its data cannot be loaded', ({ page, main, good }) => {
  it.each(failures)('shows a failure with a retry, not a crash, on $name', async ({ arrange }) => {
    arrange(main())
    renderWithProviders(page())
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
    const retry = screen.getByRole('button', { name: '重试' })
    // the retry asks again, and the failure goes when the server answers properly this time
    main().mockResolvedValue(good)
    await userEvent.click(retry)
    await waitFor(() => expect(screen.queryByText(/加载失败/)).not.toBeInTheDocument())
  })
})

describe('the lists a page only uses for its filters', () => {
  it.each(failures)('CandidateListPage still shows its table when the vacancies and the teams come back as $name', async ({ arrange }) => {
    arrange(spyOf(jobApi.list))
    arrange(spyOf(teamApi.list))
    renderWithProviders(<CandidateListPage />)
    expect(await screen.findByText('暂无候选人')).toBeInTheDocument()
  })

  it('JobListPage does not claim there is no team when the teams could not be loaded', async () => {
    vi.mocked(teamApi.list).mockRejectedValue(notFound())
    renderWithProviders(<JobListPage />)
    await waitFor(() => expect(teamApi.list).toHaveBeenCalled())
    expect(await screen.findByText(/暂无职位/)).toBeInTheDocument()
    expect(screen.queryByText(/请先创建项目组|还没有项目组/)).not.toBeInTheDocument()
  })
})
