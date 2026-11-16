import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { districtApi, type District } from '@/modules/district/api'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, jobApi, teamApi } from '../api'
import { CandidateListPage } from './CandidateListPage'

// The 省-市 dictionary the filter row's city picker reads (a province, and nothing else offered here).
const districts: District[] = [{ code: '330000', name: '浙江', level: 1, parent_code: null }]

const ok = <T,>(data: T) => ({ success: true, data }) as never

// an antd select's pickable items carry their text; the role="option" nodes are a hidden screen-reader copy.
// Only the open popup's items are looked at: a select keeps its list in the document once it has been opened.
const pickOption = async (label: string) =>
  userEvent.click(await screen.findByText(label, { selector: '.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-item-option-content' }))

beforeEach(() => {
  useAuthStore.setState({ permissions: ['recruit:view'], user: { user_id: 'u', name: 'u', roles: [] } })
  vi.spyOn(candidateApi, 'creatorOptions').mockResolvedValue(ok([]))
  vi.spyOn(districtApi, 'list').mockResolvedValue(ok(districts))
  vi.spyOn(jobApi, 'list').mockResolvedValue(ok([]))
  vi.spyOn(teamApi, 'list').mockResolvedValue(ok([]))
})
afterEach(() => { vi.restoreAllMocks(); useAuthStore.setState({ user: null, permissions: [] }) })

const openFilters = async () => userEvent.click(await screen.findByRole('button', { name: /筛选/ }))
// the filter popover's offer-status select, named by the label above it
const offerSelect = () => screen.getByRole('combobox', { name: 'Offer 状态' })

describe('CandidateListPage filtering by the status of the offer', () => {
  it('opens on the candidates whose offer was sent when the address says so', async () => {
    const list = vi.spyOn(candidateApi, 'list').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 20 }))
    renderWithProviders(<CandidateListPage />, { route: '/hr/candidates?offer_status=已发出' })
    await vi.waitFor(() => expect(list).toHaveBeenCalledWith(expect.objectContaining({ offer_status: '已发出' })))
    await openFilters()
    expect(offerSelect().closest('.ant-select')).toHaveTextContent('已发出')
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
    await pickOption('已拒绝')
    await vi.waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ offer_status: '已拒绝' })))
    await userEvent.click(offerSelect())
    await pickOption('全部')
    await vi.waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ offer_status: undefined })))
  })
})
