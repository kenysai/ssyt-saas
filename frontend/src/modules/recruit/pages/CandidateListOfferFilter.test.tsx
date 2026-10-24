import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, jobApi, teamApi } from '../api'
import { CandidateListPage } from './CandidateListPage'

const ok = <T,>(data: T) => ({ success: true, data }) as never

beforeEach(() => {
  useAuthStore.setState({ permissions: ['recruit:view'], user: { user_id: 'u', name: 'u', roles: [] } })
  vi.spyOn(candidateApi, 'creatorOptions').mockResolvedValue(ok([]))
  vi.spyOn(jobApi, 'list').mockResolvedValue(ok([]))
  vi.spyOn(teamApi, 'list').mockResolvedValue(ok([]))
})
afterEach(() => { vi.restoreAllMocks(); useAuthStore.setState({ user: null, permissions: [] }) })

const openFilters = async () => userEvent.click(await screen.findByRole('button', { name: /筛选/ }))
// the filter popover's selects: team, offer status, written exam
const offerSelect = () => screen.getAllByRole('combobox').filter((c) => c.getAttribute('aria-haspopup') === 'listbox')[1]

describe('CandidateListPage filtering by the status of the offer', () => {
  it('opens on the candidates whose offer was sent when the address says so', async () => {
    const list = vi.spyOn(candidateApi, 'list').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 20 }))
    renderWithProviders(<CandidateListPage />, { route: '/hr/candidates?offer_status=已发出' })
    await vi.waitFor(() => expect(list).toHaveBeenCalledWith(expect.objectContaining({ offer_status: '已发出' })))
    await openFilters()
    expect(offerSelect()).toHaveTextContent('已发出')
  })

  it('lists everybody without it, and ignores a status that is not an offer status', async () => {
    const list = vi.spyOn(candidateApi, 'list').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 20 }))
    renderWithProviders(<CandidateListPage />, { route: '/hr/candidates?offer_status=bogus' })
    await vi.waitFor(() => expect(list).toHaveBeenCalled())
    expect(list).not.toHaveBeenCalledWith(expect.objectContaining({ offer_status: expect.anything() }))
  })

  it('asks the server for the chosen offer status, and takes the filter off again', async () => {
    const list = vi.spyOn(candidateApi, 'list').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 20 }))
    renderWithProviders(<CandidateListPage />)
    await openFilters()
    await userEvent.click(offerSelect())
    await userEvent.click(await screen.findByRole('option', { name: '已拒绝' }))
    await vi.waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ offer_status: '已拒绝' })))
    await userEvent.click(offerSelect())
    await userEvent.click(await screen.findByRole('option', { name: '全部' }))
    await vi.waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ offer_status: undefined })))
  })
})
