import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, jobApi, poolApi, teamApi, type CandidateListItem } from '../api'
import { CandidateListPage } from './CandidateListPage'
import { TalentPoolPage } from './TalentPoolPage'
import { TrashPage } from './TrashPage'

const rowOf = (id: number) => ({ id, name: `人${id}`, phone: '1', current_status: '待审', analysis_status: 'none', ai_match_score: 0, job_title: null, base_city: '', created_at: '2026-10-01T00:00:00Z', deleted_at: '2026-10-01T00:00:00Z', has_active_duplicate: false }) as unknown as CandidateListItem

// A server with 101 rows and pages of 100: page 2 has 1 row until it is gone, and then it has none (total 100).
function serve(shrinkAfterFirstVisit: boolean) {
  let visitedSecond = false
  return (params: { page?: number }) => {
    const page = params.page ?? 1
    if (page >= 2) {
      const gone = shrinkAfterFirstVisit && visitedSecond
      visitedSecond = true
      return Promise.resolve({ success: true, data: { items: gone ? [] : [rowOf(101)], total: gone ? 100 : 101, page, page_size: 100 } } as never)
    }
    return Promise.resolve({ success: true, data: { items: [rowOf(1)], total: shrinkAfterFirstVisit && visitedSecond ? 100 : 101, page, page_size: 100 } } as never)
  }
}

beforeEach(() => {
  useAuthStore.setState({ permissions: ['recruit:view', 'recruit:edit'], user: { user_id: 'u', name: 'u', roles: [] } })
  vi.spyOn(candidateApi, 'creatorOptions').mockResolvedValue({ success: true, data: [] })
  vi.spyOn(jobApi, 'list').mockResolvedValue({ success: true, data: [] })
  vi.spyOn(teamApi, 'list').mockResolvedValue({ success: true, data: [] })
  vi.spyOn(poolApi, 'stats').mockResolvedValue({ success: true, data: { total: 21, monthly_new: 0, monthly_activated: 0 } })
})
afterEach(() => vi.restoreAllMocks())

const pagesSent = (spy: { mock: { calls: unknown[][] } }) => spy.mock.calls.map((c) => (c[0] as { page: number }).page)

describe.each([
  { name: 'CandidateListPage', api: 'list' as const, page: () => <CandidateListPage /> },
  { name: 'TrashPage', api: 'trash' as const, page: () => <TrashPage /> },
])('$name paging', ({ api, page }) => {
  it('starts at page 1', async () => {
    const spy = vi.spyOn(candidateApi, api).mockImplementation(serve(false))
    renderWithProviders(page())
    await waitFor(() => expect(spy).toHaveBeenCalled())
    expect(pagesSent(spy)).toEqual([1])
  })

  it('steps back to the last page there is when the page it is on has been emptied, and never asks for page 0', async () => {
    const spy = vi.spyOn(candidateApi, api).mockImplementation(serve(true))
    renderWithProviders(page())
    await screen.findByText('人1')
    await userEvent.click(screen.getByRole('button', { name: /next page/i }))
    await screen.findByText('人101')
    // the row of page 2 is gone (deleted, restored, purged) when the list is loaded again
    await userEvent.click(screen.getByRole('button', { name: '刷新' }))
    await waitFor(() => expect(pagesSent(spy).at(-1)).toBe(1))
    expect(pagesSent(spy).every((p) => Number.isInteger(p) && p >= 1 && p <= 1_000_000)).toBe(true)
  })

  it('goes back to page 1 when a filter is applied on a later page', async () => {
    const spy = vi.spyOn(candidateApi, api).mockImplementation(serve(false))
    renderWithProviders(page())
    await screen.findByText('人1')
    await userEvent.click(screen.getByRole('button', { name: /next page/i }))
    await waitFor(() => expect(pagesSent(spy)).toContain(2))
    await userEvent.type(screen.getByPlaceholderText(/搜索/), '张{Enter}')
    await waitFor(() => expect(pagesSent(spy).at(-1)).toBe(1))
    expect(pagesSent(spy).every((p) => p >= 1)).toBe(true)
  })
})

describe('TalentPoolPage paging', () => {
  it('starts at page 1, steps back when the page it is on has been emptied, and goes to page 1 on a new filter', async () => {
    const spy = vi.spyOn(poolApi, 'list').mockImplementation(serve(true) as never)
    renderWithProviders(<TalentPoolPage />)
    await screen.findByText('人1')
    expect(pagesSent(spy)).toEqual([1])
    await userEvent.click(screen.getByRole('button', { name: /next page/i }))
    await screen.findByText('人101')
    await userEvent.click(screen.getByRole('button', { name: '刷新' }))
    await waitFor(() => expect(pagesSent(spy).at(-1)).toBe(1))
    expect(pagesSent(spy).every((p) => Number.isInteger(p) && p >= 1 && p <= 1_000_000)).toBe(true)
  })

  it('goes back to page 1 when a filter is applied on a later page', async () => {
    const spy = vi.spyOn(poolApi, 'list').mockImplementation(serve(false) as never)
    renderWithProviders(<TalentPoolPage />)
    await screen.findByText('人1')
    await userEvent.click(screen.getByRole('button', { name: /next page/i }))
    await waitFor(() => expect(pagesSent(spy)).toContain(2))
    await userEvent.type(screen.getByPlaceholderText(/简历全文/), '张{Enter}')
    await waitFor(() => expect(pagesSent(spy).at(-1)).toBe(1))
  })
})
