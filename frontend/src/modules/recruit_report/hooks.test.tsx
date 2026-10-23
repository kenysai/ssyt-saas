import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, render, renderHook, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { QueryClient, QueryClientProvider, useQuery } from '@tanstack/react-query'
import { ThemeProvider } from '@mui/material'
import { ToastProvider } from '@/components/ToastProvider'
import theme from '@/theme/theme'
import { recruitReportApi } from './api'
import { apiError } from './testData'
import { dataOf, loadFailed, REPORT_KEY, useFreshRefresh, useRecruitExport } from './hooks'

afterEach(() => vi.restoreAllMocks())

function wrapper(client = new QueryClient({ defaultOptions: { queries: { retry: false } } })) {
  return ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>
      <ThemeProvider theme={theme}><ToastProvider>{children}</ToastProvider></ThemeProvider>
    </QueryClientProvider>
  )
}

describe('dataOf and loadFailed', () => {
  it('takes the data of an answer that says it worked', () => {
    expect(dataOf({ success: true, data: { a: 1 } })).toEqual({ a: 1 })
  })

  it('takes nothing from an answer that says it failed, or whose data is not an object', () => {
    expect(dataOf({ success: false, data: { a: 1 } } as never)).toBeUndefined()
    expect(dataOf({ success: true, data: null } as never)).toBeUndefined()
    expect(dataOf({ success: true, data: 'x' } as never)).toBeUndefined()
    expect(dataOf(undefined)).toBeUndefined()
  })

  it('calls a load failed when the call threw, or when it answered with no usable data, but not while it has not answered', () => {
    expect(loadFailed(true, undefined)).toBe(true)
    expect(loadFailed(false, { success: false } as never)).toBe(true)
    expect(loadFailed(false, undefined)).toBe(false)
    expect(loadFailed(false, { success: true, data: {} })).toBe(false)
  })
})

describe('useFreshRefresh', () => {
  it('holds the "compute again" flag while the queries it refreshes run, and drops it after, so the next change of a filter reads the cache again', async () => {
    const seen: boolean[] = []
    const { result } = renderHook(() => {
      const r = useFreshRefresh([...REPORT_KEY, 'x'])
      useQuery({ queryKey: [...REPORT_KEY, 'x'], queryFn: async () => { seen.push(r.isFresh()); return 1 } })
      return r
    }, { wrapper: wrapper() })
    await waitFor(() => expect(seen).toEqual([false]))
    act(() => result.current.refresh())
    await waitFor(() => expect(seen).toEqual([false, true]))
    await waitFor(() => expect(result.current.isFresh()).toBe(false))
  })
})

describe('useRecruitExport', () => {
  const stubDownload = () => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    const created = vi.fn(() => 'blob:file')
    Object.assign(window.URL, { createObjectURL: created, revokeObjectURL: vi.fn() })
    return { click, created }
  }

  it('saves the file the server sent under a name that says what it is, in the format chosen', async () => {
    const exp = vi.spyOn(recruitReportApi, 'export').mockResolvedValue(new Blob(['a,b']))
    const { click, created } = stubDownload()
    const { result } = renderHook(() => useRecruitExport(), { wrapper: wrapper() })
    expect(result.current.format).toBe('xlsx')
    act(() => result.current.setFormat('csv'))
    let name = ''
    click.mockImplementation(function (this: HTMLAnchorElement) { name = this.download })
    await act(() => result.current.run('weekly', { week_start: '2026-06-01' }))
    expect(exp).toHaveBeenCalledWith('weekly', 'csv', { week_start: '2026-06-01' })
    expect(created).toHaveBeenCalled()
    expect(name).toMatch(/^recruit-weekly-\d{8}\.csv$/)
    expect(result.current.exporting).toBe(false)
  })

  it('says it failed, in the words of the server\'s code, and saves nothing', async () => {
    vi.spyOn(recruitReportApi, 'export').mockRejectedValue(apiError(400, 'REPORT_RECRUIT_RANGE_ORDER'))
    const { click } = stubDownload()
    function Probe() {
      const e = useRecruitExport()
      return <button onClick={() => void e.run('overview')}>go</button>
    }
    render(<Probe />, { wrapper: wrapper() })
    act(() => screen.getByRole('button', { name: 'go' }).click())
    expect(await screen.findByText('开始日期不能晚于结束日期')).toBeInTheDocument()
    expect(click).not.toHaveBeenCalled()
  })

  it('says it failed with its own sentence when the error has no code', async () => {
    vi.spyOn(recruitReportApi, 'export').mockRejectedValue(new Error('network'))
    stubDownload()
    function Probe() {
      const e = useRecruitExport()
      return <button onClick={() => void e.run('overview')}>go</button>
    }
    render(<Probe />, { wrapper: wrapper() })
    act(() => screen.getByRole('button', { name: 'go' }).click())
    expect(await screen.findByText('导出失败，请重试')).toBeInTheDocument()
  })
})
