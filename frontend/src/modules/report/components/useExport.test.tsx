import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { reportApi } from '../api'
import { useExport } from './useExport'

// What axios rejects with for a non-2xx answer: its own English text, and the server's envelope in response.data.
const httpError = (status: number, error: object) =>
  Object.assign(new Error(`Request failed with status code ${status}`), { response: { status, data: { success: false, error } } })

function ExportButton() {
  const { exportReport } = useExport()
  return <button onClick={() => exportReport('nope', 'xlsx', {})}>export</button>
}

afterEach(() => {
  vi.restoreAllMocks()
})

describe('useExport error messages', () => {
  it("words a refused export by its code, not axios' text", async () => {
    vi.spyOn(reportApi, 'exportReport').mockRejectedValue(httpError(400, { code: 'REPORT_TYPE_INVALID', message: '未知的报表类型' }))
    renderWithProviders(<ExportButton />)
    await userEvent.click(screen.getByRole('button', { name: 'export' }))
    expect(await screen.findByText('未知的报表类型')).toBeInTheDocument()
    expect(screen.queryByText(/Request failed/)).not.toBeInTheDocument()
  })

  it('says the export failed when the server cannot be reached, and the download failed when no file came back', async () => {
    const spy = vi.spyOn(reportApi, 'exportReport').mockRejectedValue(new Error('Network Error'))
    renderWithProviders(<ExportButton />)
    await userEvent.click(screen.getByRole('button', { name: 'export' }))
    expect(await screen.findByText('导出失败')).toBeInTheDocument()
    expect(screen.queryByText('Network Error')).not.toBeInTheDocument()

    spy.mockResolvedValue({ file_path: '', file_name: '' } as Awaited<ReturnType<typeof reportApi.exportReport>>)
    await userEvent.click(screen.getByRole('button', { name: 'export' }))
    expect(await screen.findByText('下载失败')).toBeInTheDocument()
  })
})
