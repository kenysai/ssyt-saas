import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { AnalysisBlock } from './AnalysisBlock'

const props = { title: '招聘周期', hint: '口径说明', testId: 'blk', onExport: vi.fn(), exporting: false, loading: false, failed: false, onRetry: vi.fn() }

describe('AnalysisBlock', () => {
  it('shows its title, what it counts, its controls and its content, and exports on request', async () => {
    const onExport = vi.fn()
    renderWithProviders(<AnalysisBlock {...props} onExport={onExport} controls={<span>分组控件</span>}><p>内容</p></AnalysisBlock>)
    expect(screen.getByText('招聘周期')).toBeInTheDocument()
    expect(screen.getByText('口径说明')).toBeInTheDocument()
    expect(screen.getByText('分组控件')).toBeInTheDocument()
    expect(screen.getByText('内容')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '导出' }))
    expect(onExport).toHaveBeenCalled()
  })

  it('shows that it is loading in place of the content', () => {
    renderWithProviders(<AnalysisBlock {...props} loading><p>内容</p></AnalysisBlock>)
    expect(screen.queryByText('内容')).not.toBeInTheDocument()
    expect(screen.getByRole('progressbar', { name: '加载中...' })).toBeInTheDocument()
  })

  it('shows a failure with a retry, instead of the content or of nothing', async () => {
    const onRetry = vi.fn()
    renderWithProviders(<AnalysisBlock {...props} failed onRetry={onRetry}><p>内容</p></AnalysisBlock>)
    expect(screen.queryByText('内容')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(onRetry).toHaveBeenCalled()
  })

  it('cannot be exported twice at once', () => {
    renderWithProviders(<AnalysisBlock {...props} exporting><p>内容</p></AnalysisBlock>)
    expect(screen.getByRole('button', { name: /导出/ })).toBeDisabled()
  })
})
