import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { assetApi } from '../api'
import { AssetReportPage } from './AssetReportPage'

beforeEach(() => {
  vi.spyOn(assetApi, 'stats').mockResolvedValue({
    success: true,
    data: {
      in_stock: 3, assigned: 4, under_repair: 1, pending_retire: 0, retired: 2,
      by_type: [{ asset_type: 'laptop', count: 6 }, { asset_type: 'monitor', count: 2 }],
      by_employee: [
        { employee_id: 1, employee_name: '张三', assets: ['A', 'B', 'C', 'D', 'E'] },
        { employee_id: 2, employee_name: '李四', assets: ['F'] },
      ],
    },
  } as never)
})
afterEach(() => vi.restoreAllMocks())

describe('AssetReportPage', () => {
  it('shows the total, collapses long holdings and filters employees by name', async () => {
    renderWithProviders(<AssetReportPage />)
    expect(await screen.findByText('张三')).toBeInTheDocument()
    expect(screen.getByText('10')).toBeInTheDocument() // 3+4+1+0+2
    expect(screen.getByText('+2')).toBeInTheDocument() // 5 devices, 3 shown
    expect(screen.queryByText('E')).not.toBeInTheDocument()

    await userEvent.type(screen.getByPlaceholderText('按姓名搜索员工'), '李')
    expect(screen.queryByText('张三')).not.toBeInTheDocument()
    expect(screen.getByText('李四')).toBeInTheDocument()
  })
})
