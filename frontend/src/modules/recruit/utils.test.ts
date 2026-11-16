import { describe, expect, it } from 'vitest'
import i18n from 'i18next'
import {
  alignStabilityQA, buildStabilityCopyText, errorMessage, formatDateTime, formatSalaryRange, messageKey, parseTags, reasonLabel, relativeTime,
  isBrokenResponse, listOf, pageOf, relativeTimeWithMonths, scoreTone, sourceLabel, statusLabel, toApiPage,
} from './utils'

const t = i18n.t.bind(i18n)
const NOW = new Date('2026-10-14T12:00:00Z').getTime()
const ago = (ms: number) => new Date(NOW - ms).toISOString()
const MIN = 60_000
const HOUR = 60 * MIN
const DAY = 24 * HOUR

describe('relativeTime', () => {
  it('counts minutes, hours and days up to 30 days, and then leaves it to the date', () => {
    expect(relativeTime(t, ago(10_000), NOW)).toBe('刚刚')
    expect(relativeTime(t, ago(5 * MIN), NOW)).toBe('5 分钟前')
    expect(relativeTime(t, ago(3 * HOUR), NOW)).toBe('3 小时前')
    expect(relativeTime(t, ago(29 * DAY), NOW)).toBe('29 天前')
    expect(relativeTime(t, ago(31 * DAY), NOW)).toBe('')
    expect(relativeTime(t, null, NOW)).toBe('')
    expect(relativeTime(t, 'not a date', NOW)).toBe('')
  })

  it('also counts months in the intake column', () => {
    expect(relativeTimeWithMonths(t, ago(2 * HOUR), NOW)).toBe('2 小时前')
    expect(relativeTimeWithMonths(t, ago(65 * DAY), NOW)).toBe('2 个月前')
  })
})

describe('formatDateTime', () => {
  it('shows the viewer\'s own time zone as YYYY-MM-DD HH:mm', () => {
    const d = new Date(2026, 9, 14, 9, 5) // local time
    expect(formatDateTime(d.toISOString())).toBe('2026-10-14 09:05')
    expect(formatDateTime(null)).toBe('')
    expect(formatDateTime('garbage')).toBe('garbage')
  })
})

describe('formatSalaryRange', () => {
  it('writes a range, a floor, a ceiling, or nothing', () => {
    expect(formatSalaryRange(15, 25)).toBe('15-25K')
    expect(formatSalaryRange(15, null)).toBe('≥ 15K')
    expect(formatSalaryRange(null, 25)).toBe('≤ 25K')
    expect(formatSalaryRange(null, null)).toBe('')
    expect(formatSalaryRange(0, 0)).toBe('')
  })
})

describe('scoreTone', () => {
  it('bands the score at 85, 70 and 55', () => {
    expect([100, 85, 84, 70, 69, 55, 54, 0].map(scoreTone)).toEqual(['success', 'success', 'info', 'info', 'warning', 'warning', 'error', 'error'])
  })
})

describe('labels of the stored Chinese words', () => {
  it('translates the fixed vocabularies and leaves anything else as it is', () => {
    expect(statusLabel(t, '待审')).toBe('待审')
    expect(statusLabel(t, '某个新状态')).toBe('某个新状态')
    expect(reasonLabel(t, '薪资差距')).toBe('薪资差距')
    expect(sourceLabel(t, '内推')).toBe('内推')
    expect(sourceLabel(t, '朋友介绍')).toBe('朋友介绍')
  })
})

describe('messageKey', () => {
  it('turns an error code into the key of its wording', () => {
    expect(messageKey('RECRUIT_NAME_REQUIRED')).toBe('nameRequired')
    expect(messageKey('RECRUIT_REJECT_NOTE_TOO_LONG')).toBe('rejectNoteTooLong')
    expect(messageKey('RECRUIT_TEAM_HAS_JOBS')).toBe('teamHasJobs')
  })
})

describe('errorMessage', () => {
  const fail = (error: object) => ({ response: { data: { success: false, error } } })

  it('words a known code in the user\'s language', () => {
    expect(errorMessage(t, fail({ code: 'RECRUIT_JOB_IN_USE', message: 'server text' }), 'fallback')).toContain('仍有流程中的候选人')
  })

  it('names the field of a validation error, and the limit', () => {
    expect(errorMessage(t, fail({ code: 'RECRUIT_FIELD_TOO_LONG', message: 'x', details: { field: 'name', max: 64 } }), 'f')).toBe('姓名不能超过 64 个字符')
    expect(errorMessage(t, fail({ code: 'RECRUIT_FIELD_INVALID', message: 'x', details: { field: 'age' } }), 'f')).toBe('年龄不正确')
  })

  it('tells who holds a phone number that is taken', () => {
    const msg = errorMessage(t, fail({ code: 'RECRUIT_PHONE_TAKEN', message: 'x', details: { conflict: { id: 9, name: '张三', phone: '13800000000' } } }), 'f')
    expect(msg).toContain('13800000000')
    expect(msg).toContain('张三')
    expect(msg).toContain('ID=9')
  })

  it('uses the generic wording, naming nobody, when the holder is outside the requester\'s scope', () => {
    expect(errorMessage(t, fail({ code: 'RECRUIT_PHONE_TAKEN', message: 'server text' }), 'f')).toBe('该手机号已被占用')
    expect(errorMessage(t, fail({ code: 'RECRUIT_PHONE_TAKEN', message: 'server text', details: null }), 'f')).toBe('该手机号已被占用')
  })

  it('explains a contradicting pair of exam thresholds with the range that is allowed', () => {
    const msg = errorMessage(t, fail({ code: 'RECRUIT_SETTING_INVALID', message: 'x', details: { key: 'exam_rec_hire_pct', min: 51, max: 100 } }), 'f')
    expect(msg).toContain('51')
    expect(msg).toContain('100')
    expect(msg).toContain('谨慎')
    expect(errorMessage(t, fail({ code: 'RECRUIT_SETTING_INVALID', message: 'x', details: { key: 'ai_clean_model' } }), 'f')).toContain('不合法')
  })

  it('words a page number outside the accepted range', () => {
    expect(errorMessage(t, fail({ code: 'RECRUIT_FIELD_INVALID', message: 'x', details: { field: 'page' } }), 'f')).toBe('页码不正确')
  })

  it('words the shared codes the recruitment API also answers with (not found, a malformed request)', () => {
    expect(errorMessage(t, fail({ code: 'NOT_FOUND', message: 'not found' }), 'f')).toBe('记录不存在或已被删除')
    expect(errorMessage(t, fail({ code: 'REQUEST_BODY_INVALID', message: 'x' }), 'f')).toBe('请求内容格式不正确')
    expect(errorMessage(t, fail({ code: 'REQUEST_PARAM_INVALID', message: 'x', details: { param: 'id' } }), 'f')).toBe('参数“编号”缺失或不正确')
  })

  it('falls back to the server\'s message for a code it has no wording for, and to the caller\'s text with no code', () => {
    expect(errorMessage(t, fail({ code: 'RECRUIT_SOMETHING_NEW', message: 'server text' }), 'fallback')).toBe('server text')
    expect(errorMessage(t, new Error('network'), 'fallback')).toBe('fallback')
  })
})

describe('alignStabilityQA', () => {
  it('gives one row per template question, in the template\'s order, with the saved answers', () => {
    const rows = alignStabilityQA(['Q1', 'Q2', 'Q3'], [{ question: 'Q3', answer: 'c' }, { question: 'Q1', answer: 'a' }, { question: 'Gone', answer: 'x' }])
    expect(rows).toEqual([{ question: 'Q1', answer: 'a' }, { question: 'Q2', answer: '' }, { question: 'Q3', answer: 'c' }])
  })

  it('keeps the saved rows as they are when there is no template', () => {
    expect(alignStabilityQA([], [{ question: 'Q', answer: 'a' }])).toEqual([{ question: 'Q', answer: 'a' }])
    expect(alignStabilityQA([], null)).toEqual([])
  })
})

describe('buildStabilityCopyText', () => {
  const c = { name: '张三', phone: '138', project_team_name: '蚂蚁CMS', job_title: 'Java', expected_salary: '25-30K', base_city: '杭州' }

  it('lists the candidate, the job and each question with its answer', () => {
    const text = buildStabilityCopyText(t, c, [{ question: 'Q1', answer: ' yes ' }, { question: 'Q2', answer: '' }], '')
    expect(text.split('\n')).toEqual([
      '候选人：张三  |  电话：138', '目标岗位：蚂蚁CMS · Java', '期望薪资：25-30K', 'Base：杭州', '', '【稳定性评估】',
      '1. Q1', '   答：yes', '2. Q2', '   答：（未填写）',
    ])
  })

  it('uses the free text when there is no template, and says when nothing is recorded', () => {
    expect(buildStabilityCopyText(t, c, null, ' free ')).toContain('【稳定性评估】\nfree')
    expect(buildStabilityCopyText(t, c, null, '  ')).toContain('（暂未录入）')
  })

  it('copies the dictionary name of the Base地 when the candidate picked one, and the typed city otherwise', () => {
    const picked = buildStabilityCopyText(t, { ...c, district_name: '浙江 / 杭州', base_city: '' }, null, 'x')
    expect(picked.split('\n')[3]).toBe('Base：浙江 / 杭州')
    const typed = buildStabilityCopyText(t, { ...c, district_name: null, base_city: '伦敦' }, null, 'x')
    expect(typed.split('\n')[3]).toBe('Base：伦敦')
    // nobody answered it: no Base line at all, and the rest keeps its place
    const none = buildStabilityCopyText(t, { ...c, district_name: null, base_city: '' }, null, 'x')
    expect(none.split('\n').slice(0, 5)).toEqual([
      '候选人：张三  |  电话：138', '目标岗位：蚂蚁CMS · Java', '期望薪资：25-30K', '', '【稳定性评估】',
    ])
  })
})

describe('parseTags', () => {
  it('splits on ASCII and full-width commas and drops blanks', () => {
    expect(parseTags('Java, Spring，  ,Go')).toEqual(['Java', 'Spring', 'Go'])
    expect(parseTags('')).toEqual([])
  })
})

describe('toApiPage', () => {
  it('turns the grid\'s 0-based page into a page the server accepts (1 to 1000000)', () => {
    expect(toApiPage(0)).toBe(1)
    expect(toApiPage(4)).toBe(5)
    expect(toApiPage(-1)).toBe(1)
    expect(toApiPage(Number.NaN)).toBe(1)
    expect(toApiPage(5_000_000)).toBe(1_000_000)
  })
})

describe('listOf, pageOf and isBrokenResponse', () => {
  it('read what is expected and give an empty value for anything else', () => {
    expect(listOf({ success: true, data: [1, 2] })).toEqual([1, 2])
    for (const bad of [undefined, null, { success: false }, { success: true, data: { items: [] } }, { success: true, data: null }]) expect(listOf(bad)).toEqual([])
    expect(pageOf({ success: true, data: { items: [1], total: 9 } })).toEqual({ items: [1], total: 9 })
    for (const bad of [undefined, { success: false }, { success: true, data: [] }, { success: true, data: {} }]) expect(pageOf(bad)).toEqual({ items: [], total: 0 })
    expect(isBrokenResponse(undefined, 'list')).toBe(false)
    expect(isBrokenResponse({ success: true, data: [] }, 'list')).toBe(false)
    expect(isBrokenResponse({ success: true, data: { items: [], total: 0 } }, 'list')).toBe(true)
    expect(isBrokenResponse({ success: false }, 'page')).toBe(true)
  })
})
