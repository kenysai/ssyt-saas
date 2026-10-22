import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { AIScoreHoverCard } from './AIScoreHoverCard'

const base = { name: '张三', ai_match_score: 82, analysis_status: 'done' as const, analysis_started_at: null, analysis_error: null }
const full = {
  ...base,
  ai_parsed_info: {
    total_score: 82,
    dimensions: { tech_match: 90, background_match: 70, stability_match: 85 },
    core_advantages: ['优势一', '优势二', '优势三', '优势四', '优势五'],
    risk_warnings: ['风险一', '风险二', '风险三', '风险四'],
    interview_suggestions: '问一问项目细节',
  },
  ai_mandatory_check: { passed: false, items: [{ requirement: '5 年 Go', met: false, evidence: '只有 2 年' }, { requirement: '本科', met: true, evidence: '' }], summary: '经验不足' },
}

describe('AIScoreHoverCard', () => {
  it('opens the whole assessment on hover: dimensions, at most four strengths and three risks, the unmet must-haves and the advice', async () => {
    renderWithProviders(<AIScoreHoverCard candidate={full} />)
    await userEvent.hover(screen.getByText('82'))
    expect(await screen.findByText('张三 · AI 多维评估')).toBeInTheDocument()
    expect(screen.getByText('综合 82')).toBeInTheDocument()
    expect(screen.getByText('技术')).toBeInTheDocument()
    expect(screen.getByText('90')).toBeInTheDocument()
    expect(screen.getByText('优势四')).toBeInTheDocument()
    expect(screen.queryByText('优势五')).not.toBeInTheDocument()
    expect(screen.getByText('风险三')).toBeInTheDocument()
    expect(screen.queryByText('风险四')).not.toBeInTheDocument()
    expect(screen.getByText('必备条件不满足')).toBeInTheDocument()
    expect(screen.getByText('5 年 Go')).toBeInTheDocument()
    expect(screen.queryByText('本科')).not.toBeInTheDocument() // a met condition is not listed as unmet
    expect(screen.getByText('证据：只有 2 年')).toBeInTheDocument()
    expect(screen.getByText('问一问项目细节')).toBeInTheDocument()
  })

  it('closes when the pointer leaves', async () => {
    renderWithProviders(<AIScoreHoverCard candidate={full} />)
    await userEvent.hover(screen.getByText('82'))
    expect(await screen.findByText('技术')).toBeInTheDocument()
    await userEvent.unhover(screen.getByText('82'))
    await vi.waitFor(() => expect(screen.queryByText('技术')).not.toBeInTheDocument())
  })

  it('also opens for a keyboard user', async () => {
    renderWithProviders(<AIScoreHoverCard candidate={full} />)
    await userEvent.tab()
    expect(await screen.findByText('张三 · AI 多维评估')).toBeInTheDocument()
  })

  it('says there is no assessment yet when the analysis wrote none, and does not throw on stored JSON of another shape', async () => {
    for (const raw of [null, {}, 'oops', []]) {
      const { unmount } = renderWithProviders(<AIScoreHoverCard candidate={{ ...base, ai_parsed_info: raw, ai_mandatory_check: raw }} />)
      await userEvent.hover(screen.getByText('82'))
      expect(await screen.findByText(/尚未生成 AI 评估/)).toBeInTheDocument()
      unmount()
    }
  })

  it('shows the analysis state instead of a score while it runs or failed, with the retry', async () => {
    const retry = vi.fn()
    renderWithProviders(<AIScoreHoverCard candidate={{ ...base, analysis_status: 'failed' }} onRetry={retry} />)
    await userEvent.click(screen.getByText('分析失败 · 重试'))
    expect(retry).toHaveBeenCalledOnce()
    expect(screen.queryByText('82')).not.toBeInTheDocument()
  })
})
