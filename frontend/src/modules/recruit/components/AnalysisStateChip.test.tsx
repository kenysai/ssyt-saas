import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { AnalysisStateChip } from './AnalysisStateChip'

afterEach(() => vi.useRealTimers())

const NOW = new Date('2026-10-22T10:00:00Z')
const ago = (minutes: number) => new Date(NOW.getTime() - minutes * 60_000).toISOString()

describe('AnalysisStateChip', () => {
  it('shows the score of a finished analysis, and nothing of a candidate that was never analysed', () => {
    const { unmount } = renderWithProviders(<AnalysisStateChip status="done" score={88} startedAt={null} />)
    expect(screen.getByText('88')).toBeInTheDocument()
    unmount()
    renderWithProviders(<AnalysisStateChip status="none" score={0} startedAt={null} />)
    expect(screen.getByText('-')).toBeInTheDocument()
  })

  it('shows a running analysis as "analysing" until it has taken the threshold', () => {
    vi.useFakeTimers({ now: NOW, toFake: ['Date'] })
    renderWithProviders(<AnalysisStateChip status="analyzing" score={0} startedAt={ago(2)} />)
    expect(screen.getByText('分析中')).toBeInTheDocument()
    expect(screen.queryByText(/卡了/)).not.toBeInTheDocument()
  })

  it('counts the minutes from when the analysis started, and offers a retry', async () => {
    vi.useFakeTimers({ now: NOW, toFake: ['Date'] })
    const retry = vi.fn()
    renderWithProviders(<AnalysisStateChip status="analyzing" score={0} startedAt={ago(7)} onRetry={retry} />)
    await userEvent.click(screen.getByText('卡了 7 分钟 · 重试'))
    expect(retry).toHaveBeenCalledOnce()
  })

  it('does not call an old candidate "stuck for thousands of minutes" when only a re-analysis has just begun', () => {
    vi.useFakeTimers({ now: NOW, toFake: ['Date'] })
    // the candidate was entered long ago, but this analysis started a minute ago
    renderWithProviders(<AnalysisStateChip status="analyzing" score={0} startedAt={ago(1)} />)
    expect(screen.getByText('分析中')).toBeInTheDocument()
  })

  it('says a failed analysis failed, with a retry only for who may edit', async () => {
    const retry = vi.fn()
    const { unmount } = renderWithProviders(<AnalysisStateChip status="failed" score={0} startedAt={null} error="RECRUIT_AI_EMPTY" onRetry={retry} />)
    await userEvent.click(screen.getByText('分析失败 · 重试'))
    expect(retry).toHaveBeenCalledOnce()
    unmount()
    renderWithProviders(<AnalysisStateChip status="failed" score={0} startedAt={null} />)
    expect(screen.getByText('分析失败')).toBeInTheDocument()
    expect(screen.queryByText('分析失败 · 重试')).not.toBeInTheDocument()
  })

  it('cannot be clicked again while the retry is on its way', async () => {
    const retry = vi.fn()
    renderWithProviders(<AnalysisStateChip status="failed" score={0} startedAt={null} onRetry={retry} retrying />)
    const chip = screen.getByText('分析失败 · 重试')
    expect(chip).toHaveAttribute('aria-disabled', 'true')
    await userEvent.click(chip)
    expect(retry).not.toHaveBeenCalled()
  })
})
