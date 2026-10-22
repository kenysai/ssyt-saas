import { describe, expect, it } from 'vitest'
import i18n from 'i18next'
import type { IntakeEvent } from './api'
import {
  applyStreamEvent, batchLogText, initialStream, readEducation, readMandatory, readProjects, readScore, readSkills, readWork, stageLabel, startStream,
  streamErrorText, streamPercent, stuckMinutes, STUCK_AFTER_MINUTES,
} from './analysis'

const t = i18n.t.bind(i18n)
const feed = (events: IntakeEvent[]) => events.reduce(applyStreamEvent, startStream())

describe('readScore', () => {
  it('reads a whole assessment', () => {
    expect(readScore({ total_score: 82, dimensions: { tech_match: 90, background_match: 70, stability_match: 85 }, core_advantages: ['a', 'b'], risk_warnings: ['r'], interview_suggestions: 'ask' })).toEqual({
      total_score: 82, dimensions: { tech_match: 90, background_match: 70, stability_match: 85 }, core_advantages: ['a', 'b'], risk_warnings: ['r'], interview_suggestions: 'ask',
    })
  })

  it('gives nothing for a column that holds no assessment (null, {}, a string, a list)', () => {
    for (const raw of [null, undefined, {}, 'x', [], 5]) expect(readScore(raw)).toBeUndefined()
  })

  it('keeps a score inside 0 to 100 and a missing dimension as null instead of 0', () => {
    const s = readScore({ total_score: 250, dimensions: { tech_match: -5 }, core_advantages: ['a'] })!
    expect(s.total_score).toBe(100)
    expect(s.dimensions).toEqual({ tech_match: 0, background_match: null, stability_match: null })
  })

  it('does not throw on wrong types inside', () => {
    const s = readScore({ total_score: 'high', dimensions: 'x', core_advantages: 'one', risk_warnings: [1, null, { a: 1 }, 'ok'], interview_suggestions: 7 })
    expect(s?.risk_warnings).toEqual(['1', 'ok'])
    expect(s?.core_advantages).toEqual([])
  })
})

describe('readMandatory', () => {
  it('takes the verdict from the items, not from the passed flag the model wrote', () => {
    const m = readMandatory({ passed: true, items: [{ requirement: 'Go', met: true, evidence: 'e' }, { requirement: 'K8s', met: false }], summary: 's' })
    expect(m.passed).toBe(false)
    expect(m.items).toEqual([{ requirement: 'Go', met: true, evidence: 'e' }, { requirement: 'K8s', met: false, evidence: '' }])
    expect(m.summary).toBe('s')
  })

  it('has no items (and so shows nothing) for null, {} and rubbish; items without a requirement are dropped', () => {
    for (const raw of [null, {}, { items: 'x' }, { items: [null, 3, { met: true }] }]) expect(readMandatory(raw).items).toEqual([])
  })
})

describe('the structured resume', () => {
  it('reads skills, work, projects and education defensively', () => {
    expect(readSkills([{ skill: 'Go', level: '精通' }, { level: 'x' }, null])).toEqual([{ skill: 'Go', level: '精通' }])
    expect(readWork([{ company: 'A', period: '2020', title: 'dev', duties: 'x' }, 'bad'])).toEqual([{ company: 'A', period: '2020', title: 'dev', duties: 'x' }])
    expect(readProjects([{ name: 'P', tech_stack: ['go', 3, null] }])).toEqual([{ name: 'P', period: '', description: '', responsibilities: '', tech_stack: ['go', '3'] }])
    expect(readEducation({ history: [{ school: 'S', type: '非全日制' }, null] })).toEqual([{ school: 'S', major: '', degree: '', period: '', type: '非全日制' }])
    for (const raw of [null, undefined, {}, 'x', 3]) {
      expect(readSkills(raw)).toEqual([])
      expect(readWork(raw)).toEqual([])
      expect(readProjects(raw)).toEqual([])
      expect(readEducation(raw)).toEqual([])
    }
  })
})

describe('stuckMinutes', () => {
  const start = '2026-10-22T10:00:00Z'
  const at = (minutes: number) => new Date(start).getTime() + minutes * 60_000

  it('is 0 until the analysis has been running for the threshold, then counts whole minutes from the start of the analysis', () => {
    expect(stuckMinutes(start, at(STUCK_AFTER_MINUTES - 1) + 59_000)).toBe(0)
    expect(stuckMinutes(start, at(STUCK_AFTER_MINUTES))).toBe(STUCK_AFTER_MINUTES)
    expect(stuckMinutes(start, at(10) + 30_000)).toBe(10)
  })

  it('is 0 when the start is unknown or not a date', () => {
    expect(stuckMinutes(null, at(99))).toBe(0)
    expect(stuckMinutes(undefined, at(99))).toBe(0)
    expect(stuckMinutes('nonsense', at(99))).toBe(0)
  })
})

describe('applyStreamEvent', () => {
  it('collects the text the model writes and the count the server reports', () => {
    const s = feed([{ stage: 'delta', text: 'ab', total_len: 2 }, { stage: 'delta', text: 'cd', total_len: 4 }])
    expect(s).toMatchObject({ delta: 'abcd', totalLen: 4, stage: 'delta', busy: true, finished: false })
  })

  it('keeps only the end of a very long output', () => {
    const s = feed([{ stage: 'delta', text: 'x'.repeat(30_000), total_len: 30_000 }])
    expect(s.delta.length).toBe(20_000)
    expect(s.totalLen).toBe(30_000)
  })

  it('ends as finished on a terminal frame and not on the others', () => {
    for (const stage of ['saved', 'done', 'dedup_error', 'archive_hit']) expect(feed([{ stage }]).finished, stage).toBe(true)
    for (const stage of ['open', 'text_extracted', 'clean_done', 'parsing']) expect(feed([{ stage }]).finished, stage).toBe(false)
  })

  it('treats an error frame as a failure that carries its code, and a failed cleaning as a warning the stream goes on after', () => {
    const failed = feed([{ stage: 'error', code: 'RECRUIT_RESUME_UNREADABLE', msg: 'x' }])
    expect(failed).toMatchObject({ failed: true, finished: true, errorCode: 'RECRUIT_RESUME_UNREADABLE', errorMsg: 'x' })
    const warned = feed([{ stage: 'error', code: 'RECRUIT_AI_CLEAN_FAILED' }, { stage: 'clean_done' }])
    expect(warned).toMatchObject({ failed: false, warnCode: 'RECRUIT_AI_CLEAN_FAILED', stage: 'clean_done' })
  })

  it('remembers that no AI service was configured, and the model and the text length', () => {
    const s = feed([{ stage: 'text_extracted', length: 1200 }, { stage: 'clean_calling', code: 'RECRUIT_AI_NOT_CONFIGURED' }])
    expect(s).toMatchObject({ skippedAI: true, textLength: 1200 })
    expect(feed([{ stage: 'calling', model: 'm-1' }]).model).toBe('m-1')
  })

  it('carries who holds a taken phone number, only when the server named them', () => {
    expect(feed([{ stage: 'error', code: 'RECRUIT_PHONE_TAKEN', existing_name: '张', existing_candidate_id: 9 }])).toMatchObject({ existingName: '张', existingId: 9 })
    expect(feed([{ stage: 'error', code: 'RECRUIT_PHONE_TAKEN' }])).toMatchObject({ existingName: '', existingId: null })
  })

  it('does not mutate the state it was given', () => {
    const before = startStream()
    applyStreamEvent(before, { stage: 'delta', text: 'x', total_len: 1 })
    expect(before).toEqual({ ...initialStream, busy: true, stage: 'open' })
  })
})

describe('the words of a stream', () => {
  it('words a stage of the stream it belongs to first, then the common wording, and a stage it does not know as "waiting"', () => {
    expect(stageLabel(t, 'upload', { stage: 'saved', model: '', textLength: 0, skippedAI: false })).toBe('候选人已写入数据库')
    expect(stageLabel(t, 'rescore', { stage: 'saved', model: '', textLength: 0, skippedAI: false })).toBe('评分已写入数据库')
    expect(stageLabel(t, 'upload', { stage: 'text_extracted', model: '', textLength: 1200, skippedAI: false })).toBe('已抽取简历正文 1200 字')
    expect(stageLabel(t, 'upload', { stage: 'from_the_future', model: '', textLength: 0, skippedAI: false })).toBe('等待中')
    expect(stageLabel(t, 'upload', { stage: '', model: '', textLength: 0, skippedAI: false })).toBe('等待中')
  })

  it('says that the resume is stored as it is when no AI is configured', () => {
    expect(stageLabel(t, 'upload', { stage: 'clean_calling', model: '', textLength: 0, skippedAI: true })).toBe('未配置 AI 服务，简历按原文入库')
  })

  it('words a failed stream by its code, by its server text, or generically; a taken phone number names its owner only when it was named', () => {
    const base = { errorCode: '', errorMsg: '', existingName: '', existingId: null }
    expect(streamErrorText(t, { ...base, errorCode: 'RECRUIT_RESUME_UNREADABLE' })).toContain('无法从文件中读取文字')
    expect(streamErrorText(t, { ...base, errorCode: 'RECRUIT_NEW_ONE', errorMsg: 'server text' })).toBe('server text')
    expect(streamErrorText(t, base)).toBe('处理中断，请稍后重试')
    expect(streamErrorText(t, { ...base, errorCode: 'RECRUIT_PHONE_TAKEN', existingName: '张', existingId: 9 })).toContain('「张」')
    expect(streamErrorText(t, { ...base, errorCode: 'RECRUIT_PHONE_TAKEN' })).toBe('该手机号已被占用')
  })

  it('fills the bar by how much of the expected text arrived, never before the end, and fully at the end', () => {
    expect(streamPercent({ totalLen: 0, stage: 'open' }, 1000)).toBe(0)
    expect(streamPercent({ totalLen: 500, stage: 'delta' }, 1000)).toBe(50)
    expect(streamPercent({ totalLen: 5000, stage: 'delta' }, 1000)).toBe(95)
    expect(streamPercent({ totalLen: 5, stage: 'saved' }, 1000)).toBe(100)
  })
})

describe('batchLogText', () => {
  it('words a line by its key and fills in its parameters', () => {
    expect(batchLogText(t, { key: 'file.success', params: { name: '张三', score: 88, pool: false } })).toBe('✓ 张三 已入库，AI 88 分')
    expect(batchLogText(t, { key: 'file.success', params: { name: '张三', score: 0, pool: true } })).toBe('✓ 张三 已存入储备人才库')
    expect(batchLogText(t, { key: 'file.duplicate', params: { phone: '138' } })).toBe('⏭ 手机号 138 已存在，已跳过')
    expect(batchLogText(t, { key: 'file.duplicate', params: { phone: '138', name: '李', id: 4 } })).toContain('#4 李')
    expect(batchLogText(t, { key: 'batch.finished', params: { success: 2, dup: 1, fail: 0 } })).toBe('本批结束：成功 2，去重跳过 1，失败 0')
  })

  it('words the failure code of a line, and shows an unknown key as itself instead of a blank line', () => {
    expect(batchLogText(t, { key: 'file.failed', params: { filename: 'a.pdf', code: 'RECRUIT_RESUME_UNREADABLE' } })).toContain('无法从文件中读取文字')
    expect(batchLogText(t, { key: 'file.something_new' })).toBe('file.something_new')
  })
})
