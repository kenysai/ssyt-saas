import { describe, expect, it } from 'vitest'
import type { InsightEvent } from './api'
import { applyInsightEvent, idleInsight, interrupted, refused, restrictedInsight, startInsight } from './insight'

const done = (extra: Partial<Extract<InsightEvent, { stage: 'done' }>> = {}): InsightEvent => ({
  stage: 'done', used_ai: true, cache_hit: false, source: 'generated', version: 2, generated_at: '2026-06-01T08:00:00Z', numbers_unverified: [], ...extra,
})
const run = (events: InsightEvent[]) => events.reduce(applyInsightEvent, startInsight())

describe('the insight stream', () => {
  it('starts idle and a run starts as running', () => {
    expect(idleInsight.phase).toBe('idle')
    expect(startInsight().phase).toBe('running')
    expect(startInsight().forced).toBe(false)
    expect(startInsight(true).forced).toBe(true)
    expect(restrictedInsight.phase).toBe('restricted')
  })

  it('follows the stages and adds the text as it arrives', () => {
    let s = startInsight()
    s = applyInsightEvent(s, { stage: 'open', period: 'weekly', start: '2026-06-01', end: '2026-06-07' })
    expect(s.stage).toBe('open')
    s = applyInsightEvent(s, { stage: 'init' })
    s = applyInsightEvent(s, { stage: 'calling', model: 'm' })
    expect(s.stage).toBe('calling')
    s = applyInsightEvent(s, { stage: 'delta', text: '本周' })
    s = applyInsightEvent(s, { stage: 'delta', text: '入库 12 份' })
    expect(s).toMatchObject({ stage: 'delta', text: '本周入库 12 份', phase: 'running', finished: false })
  })

  it('ends as done with what the server says about the version', () => {
    const s = run([{ stage: 'delta', text: 'x' }, done({ numbers_unverified: ['99'], source: 'cache' })])
    expect(s).toMatchObject({ phase: 'done', finished: true, usedAI: true, version: 2, source: 'cache', unverified: ['99'], generatedAt: '2026-06-01T08:00:00Z' })
  })

  it('ends as done for a local summary with no version', () => {
    const s = run([done({ used_ai: false, source: 'local_fallback', version: null, generated_at: null })])
    expect(s).toMatchObject({ phase: 'done', usedAI: false, version: null, generatedAt: null })
  })

  it('treats an error that is not fatal as a degradation: the text so far is dropped and the local summary replaces it', () => {
    const s = run([
      { stage: 'delta', text: '写到一半的内容' },
      { stage: 'error', code: 'REPORT_RECRUIT_INSIGHT_AI_FAILED', fatal: false },
      { stage: 'delta', text: '本地摘要' },
      done({ used_ai: false, source: 'local_fallback', version: null, generated_at: null }),
    ])
    expect(s.text).toBe('本地摘要')
    expect(s.degradedCode).toBe('REPORT_RECRUIT_INSIGHT_AI_FAILED')
    expect(s.phase).toBe('done')
  })

  it('ends as failed on a fatal error, with its code', () => {
    const s = run([{ stage: 'error', code: 'REPORT_RECRUIT_INSIGHT_BUSY', fatal: true }])
    expect(s).toMatchObject({ phase: 'error', finished: true, errorCode: 'REPORT_RECRUIT_INSIGHT_BUSY' })
  })

  it('ignores a frame this build does not know', () => {
    const s = startInsight()
    expect(applyInsightEvent(s, { stage: 'something-new' } as unknown as InsightEvent)).toBe(s)
  })

  it('never shows a stream that closed without an end as a success', () => {
    const cut = interrupted(run([{ stage: 'delta', text: 'half' }]), '被中断')
    expect(cut).toMatchObject({ phase: 'error', finished: true, errorMessage: '被中断' })
  })

  it('leaves a stream that did end as it was when it closes', () => {
    const ended = run([done()])
    expect(interrupted(ended, '被中断')).toBe(ended)
  })

  it('keeps a refused request as a failure with its wording', () => {
    expect(refused(startInsight(), '请一分钟后再重新生成')).toMatchObject({ phase: 'error', errorMessage: '请一分钟后再重新生成', errorCode: '' })
  })
})
