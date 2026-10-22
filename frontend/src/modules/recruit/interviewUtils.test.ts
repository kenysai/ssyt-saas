import { describe, expect, it } from 'vitest'
import i18n from 'i18next'
import type { Interview, ParseLinkResult } from './api'
import {
  addDays, aiEvaluationParts, applyParsedInvitation, firstUrl, isHttpUrl, asArray, asNumber, asRecord, asText, buildFeedbackCopyText, commentLength, feedbackFailure, textList, buildInterviewRequest, buildQuickEditRequest, resultChipColor, calendarRange, calendarTitle, dateTimeInputToIso,
  dayKey, FEEDBACK_BLESSINGS, feedbackLinkState, groupInterviewsByJob, interviewToValues, isoToDateTimeInput, layoutOverlaps, newInterviewValues,
  nextRoundNumber, pickBlessing, quickEditDefaults, resultLabel, resultTone, shiftCursor, startOfWeek, toDateTimeInput, toggleRating, toRfc3339,
  validateInterviewValues,
} from './interviewUtils'

const t = i18n.t.bind(i18n)

const interview = (over: Partial<Interview> = {}): Interview => ({
  id: 1, candidate_id: 5, round_number: 1, appointment_time: '2026-10-14T02:00:00Z', interviewer_name: '王成龙', interviewer_user_id: null,
  interviewer_user_name: null, result: '待面试', technical_feedback: '', meeting_link: null, meeting_platform: null, job_id: 7, job_title: 'Java',
  project_team_name: '蚂蚁CMS', recorded_by_user_id: 'u1', recorded_by_name: 'HR', created_at: '2026-10-01T00:00:00Z', updated_at: '2026-10-01T00:00:00Z',
  has_feedback_token: false, feedback_token_expiry: null, feedback_submitted_at: null, ...over,
})

describe('results', () => {
  it('words the five results and passes an unknown one through', () => {
    expect(['待面试', '通过', '未通过', '爽约', '待定'].map((r) => resultLabel(t, r))).toEqual(['待面试', '通过', '未通过', '爽约', '待定'])
    expect(resultLabel(t, '改期')).toBe('改期')
  })

  it('colours pending grey, passed green, failed red, no-show amber and on hold orange', () => {
    expect(['待面试', '通过', '未通过', '爽约', '待定'].map(resultTone)).toEqual(['default', 'success', 'error', 'warning', 'orange'])
  })

  it('has no MUI colour for orange, so the chip of "on hold" is the default one', () => {
    expect(['待面试', '通过', '未通过', '爽约', '待定'].map(resultChipColor)).toEqual(['default', 'success', 'error', 'warning', 'default'])
  })
})

describe('calendar dates', () => {
  it('starts weeks on Monday, also for a Sunday', () => {
    expect(dayKey(startOfWeek(new Date(2026, 9, 14)))).toBe('2026-10-12') // a Wednesday
    expect(dayKey(startOfWeek(new Date(2026, 9, 12)))).toBe('2026-10-12') // the Monday itself
    expect(dayKey(startOfWeek(new Date(2026, 9, 18)))).toBe('2026-10-12') // the Sunday belongs to the week before it
  })

  it('asks for the day, the week or the six-week month grid, from 00:00 to 23:59:59', () => {
    const cursor = new Date(2026, 9, 14, 15, 30)
    const day = calendarRange('day', cursor)
    expect([dayKey(day.start), dayKey(day.end), day.start.getHours(), day.end.getHours(), day.end.getMinutes(), day.end.getSeconds()]).toEqual(['2026-10-14', '2026-10-14', 0, 23, 59, 59])
    const week = calendarRange('week', cursor)
    expect([dayKey(week.start), dayKey(week.end)]).toEqual(['2026-10-12', '2026-10-18'])
    const month = calendarRange('month', cursor)
    expect([dayKey(month.start), dayKey(month.end)]).toEqual(['2026-09-28', '2026-11-08'])
    // 42 days: inside the server's 45-day limit
    expect((month.end.getTime() - month.start.getTime()) / 86_400_000).toBeLessThan(45)
  })

  it('sends an instant with a zone and no fraction', () => {
    expect(toRfc3339(new Date('2026-10-12T16:00:00.000Z'))).toBe('2026-10-12T16:00:00Z')
  })

  it('moves by a month, a week or a day', () => {
    const c = new Date(2026, 9, 14)
    expect(dayKey(shiftCursor('month', c, 1))).toBe('2026-11-01')
    expect(dayKey(shiftCursor('month', c, -1))).toBe('2026-09-01')
    expect(dayKey(shiftCursor('week', c, 1))).toBe('2026-10-21')
    expect(dayKey(shiftCursor('day', c, -1))).toBe('2026-10-13')
    expect(dayKey(addDays(new Date(2026, 11, 31), 1))).toBe('2027-01-01')
  })

  it('titles the month, the week and the day', () => {
    const c = new Date(2026, 9, 14)
    expect(calendarTitle(t, 'month', c)).toBe('2026 年 10 月')
    expect(calendarTitle(t, 'week', c)).toBe('2026 年 10 月 · 10/12 - 10/18')
    expect(calendarTitle(t, 'day', c)).toBe('2026 年 10 月 14 日（周三）')
  })
})

describe('layoutOverlaps', () => {
  const ev = (id: number, time: string) => ({ id, appointment_time: `2026-10-14T${time}:00Z` })

  it('leaves events that do not overlap one to a column, and one that only touches the end of another is not part of its cluster', () => {
    const out = layoutOverlaps([ev(1, '02:00'), ev(2, '02:00'), ev(3, '03:00'), ev(4, '05:00')])
    // an interview counts as one hour: 3 starts when 1 and 2 end, so it is alone in its cluster and takes the whole width
    expect(out.map((x) => [x.item.id, x.col, x.colCount])).toEqual([[1, 0, 2], [2, 1, 2], [3, 0, 1], [4, 0, 1]])
  })

  it('gives back-to-back interviews, an hour apart, a full-width row each', () => {
    const out = layoutOverlaps([ev(1, '02:00'), ev(2, '03:00'), ev(3, '04:00')])
    expect(out.map((x) => [x.item.id, x.col, x.colCount])).toEqual([[1, 0, 1], [2, 0, 1], [3, 0, 1]])
  })

  it('puts two events at the same time side by side', () => {
    const out = layoutOverlaps([ev(2, '02:00'), ev(1, '02:00')])
    expect(out.map((x) => [x.item.id, x.col, x.colCount])).toEqual([[1, 0, 2], [2, 1, 2]]) // ties go by id
  })

  it('treats a chain of overlaps as one cluster and reuses a column that has ended', () => {
    // 02:00 and 02:30 overlap; 03:15 overlaps 02:30 but not 02:00, so it goes back to column 0 of the same cluster
    const out = layoutOverlaps([ev(1, '02:00'), ev(2, '02:30'), ev(3, '03:15')])
    expect(out.map((x) => [x.item.id, x.col, x.colCount])).toEqual([[1, 0, 2], [2, 1, 2], [3, 0, 2]])
  })

  it('skips an event whose time is not a time, and copes with none', () => {
    expect(layoutOverlaps([{ id: 1, appointment_time: 'soon' }])).toEqual([])
    expect(layoutOverlaps([])).toEqual([])
  })
})

describe('groupInterviewsByJob', () => {
  it('groups by the vacancy of the interview, latest interview first, and names an unattached one after the current vacancy', () => {
    const groups = groupInterviewsByJob(
      [
        interview({ id: 1, job_id: 7, appointment_time: '2026-10-01T02:00:00Z' }),
        interview({ id: 2, job_id: null, job_title: null, project_team_name: null, appointment_time: '2026-10-05T02:00:00Z' }),
        interview({ id: 3, job_id: 7, appointment_time: '2026-10-09T02:00:00Z' }),
      ],
      { job_title: 'PHP', project_team_name: '巴西支付' },
      '（未关联岗位）',
    )
    expect(groups.map((g) => [g.jobTitle, g.projectTeamName, g.items.map((i) => i.id)])).toEqual([
      ['Java', '蚂蚁CMS', [3, 1]],
      ['PHP', '巴西支付', [2]],
    ])
  })

  it('falls back to the no-vacancy wording', () => {
    const [g] = groupInterviewsByJob([interview({ job_id: null, job_title: null, project_team_name: null })], { job_title: null, project_team_name: null }, '（未关联岗位）')
    expect(g.jobTitle).toBe('（未关联岗位）')
  })

  it('numbers the next round one above the highest', () => {
    expect(nextRoundNumber([])).toBe(1)
    expect(nextRoundNumber([{ round_number: 1 }, { round_number: 3 }, { round_number: 2 }])).toBe(4)
  })
})

describe('the feedback link', () => {
  it('has ten blessings and picks any of them, also at the edges of the random range', () => {
    expect(FEEDBACK_BLESSINGS).toHaveLength(10)
    expect(pickBlessing(() => 0)).toBe(FEEDBACK_BLESSINGS[0])
    expect(pickBlessing(() => 0.999999)).toBe(FEEDBACK_BLESSINGS[9])
    expect(pickBlessing(() => 1)).toBe(FEEDBACK_BLESSINGS[9])
  })

  it('words the message to the interviewer as rims does, with the names falling back', () => {
    expect(buildFeedbackCopyText({ interviewerName: '王成龙', candidateName: '张三', jobTitle: 'Java', link: 'https://x/y', blessing: '辛苦了' })).toBe(
      '面试官 王成龙 您好，请通过此链接-> https://x/y\n对候选人 【张三-Java】 的面试结果进行反馈。\n辛苦了',
    )
    expect(buildFeedbackCopyText({ interviewerName: '', candidateName: '', jobTitle: null, link: 'L', blessing: 'B' })).toBe(
      '面试官 面试官 您好，请通过此链接-> L\n对候选人 【候选人】 的面试结果进行反馈。\nB',
    )
  })

  it('tells none, waiting, answered and expired apart (an answer wins over the expiry)', () => {
    const now = new Date('2026-10-14T00:00:00Z').getTime()
    const future = '2026-10-20T00:00:00Z'
    const past = '2026-10-10T00:00:00Z'
    expect(feedbackLinkState({ has_feedback_token: false, feedback_token_expiry: null, feedback_submitted_at: null }, now)).toBe('none')
    expect(feedbackLinkState({ has_feedback_token: true, feedback_token_expiry: future, feedback_submitted_at: null }, now)).toBe('waiting')
    expect(feedbackLinkState({ has_feedback_token: true, feedback_token_expiry: past, feedback_submitted_at: null }, now)).toBe('expired')
    expect(feedbackLinkState({ has_feedback_token: true, feedback_token_expiry: past, feedback_submitted_at: '2026-10-09T00:00:00Z' }, now)).toBe('submitted')
  })

  it('clears a rating by clicking it again', () => {
    expect(toggleRating(null, 3)).toBe(3)
    expect(toggleRating(3, 4)).toBe(4)
    expect(toggleRating(3, 3)).toBeNull()
  })
})

describe('the interview form', () => {
  const NOW = new Date(2026, 9, 14, 9, 5)

  it('turns a wall clock value into an instant and back', () => {
    expect(toDateTimeInput(NOW)).toBe('2026-10-14T09:05')
    expect(dateTimeInputToIso('2026-10-14T09:05')).toBe(NOW.toISOString())
    expect(isoToDateTimeInput(NOW.toISOString())).toBe('2026-10-14T09:05')
    expect(dateTimeInputToIso('')).toBeNull()
    expect(dateTimeInputToIso('nonsense')).toBeNull()
    expect(isoToDateTimeInput(null)).toBe('')
  })

  it('starts a new interview now, in the given round', () => {
    expect(newInterviewValues(3, NOW)).toMatchObject({ round_number: '3', appointment_time: '2026-10-14T09:05', result: '待面试', advance_to: '', interviewer_user_id: null })
  })

  it('needs an interviewer and a time', () => {
    const v = { ...newInterviewValues(1, NOW), interviewer_name: '  ' }
    expect(validateInterviewValues(v)).toBe('interviewerRequired')
    expect(validateInterviewValues({ ...v, interviewer_name: '王', appointment_time: '' })).toBe('appointmentRequired')
    expect(validateInterviewValues({ ...v, interviewer_name: '王' })).toBeNull()
  })

  it('schedules with result 待面试 and no next step, however the form was left', () => {
    const v = { ...newInterviewValues(2, NOW), interviewer_name: ' 王成龙 ', interviewer_user_id: 'u9', meeting_link: ' https://meeting.tencent.com/dm/x ', meeting_platform: '腾讯会议', result: '通过' as const, advance_to: 'keep' as const, technical_feedback: 'ignored' }
    expect(buildInterviewRequest('schedule', v)).toEqual({
      round_number: 2, appointment_time: NOW.toISOString(), interviewer_name: '王成龙', interviewer_user_id: 'u9',
      meeting_link: 'https://meeting.tencent.com/dm/x', meeting_platform: '腾讯会议', result: '待面试',
    })
  })

  it('clears the optional fields with null, and reads a bad round as 1', () => {
    const v = { ...newInterviewValues(1, NOW), interviewer_name: '王', round_number: 'x' }
    expect(buildInterviewRequest('edit', v)).toMatchObject({ round_number: 1, interviewer_user_id: null, meeting_link: null, meeting_platform: null })
    expect(buildInterviewRequest('edit', { ...v, round_number: '0' }).round_number).toBe(1)
    expect(buildInterviewRequest('edit', { ...v, round_number: '2.9' }).round_number).toBe(2)
  })

  it('records a result with the feedback, and a next step only for a pass that chose one', () => {
    const base = { ...newInterviewValues(1, NOW), interviewer_name: '王', technical_feedback: 'solid' }
    expect(buildInterviewRequest('result', { ...base, result: '通过', advance_to: 'pending_offer' })).toMatchObject({ result: '通过', advance_to: 'pending_offer', technical_feedback: 'solid' })
    expect(buildInterviewRequest('result', { ...base, result: '通过', advance_to: '' })).not.toHaveProperty('advance_to')
    for (const result of ['未通过', '爽约', '待定'] as const) {
      expect(buildInterviewRequest('result', { ...base, result, advance_to: 'next_round' })).not.toHaveProperty('advance_to')
    }
  })

  it('does not send the feedback text from the schedule and edit forms (they do not show it)', () => {
    const v = { ...newInterviewValues(1, NOW), interviewer_name: '王', technical_feedback: 'old' }
    expect(buildInterviewRequest('schedule', v)).not.toHaveProperty('technical_feedback')
    expect(buildInterviewRequest('edit', v)).not.toHaveProperty('technical_feedback')
  })

  it('opens an existing interview: recording starts at "pass, continue", editing a recorded one moves nobody', () => {
    const pending = interview({ appointment_time: NOW.toISOString(), meeting_link: 'https://a.b', meeting_platform: 'Zoom', interviewer_user_id: 'u3' })
    expect(interviewToValues(pending, 'result')).toMatchObject({ result: '通过', advance_to: 'next_round', interviewer_user_id: 'u3', meeting_link: 'https://a.b', appointment_time: '2026-10-14T09:05' })
    expect(interviewToValues(pending, 'edit')).toMatchObject({ result: '待面试', advance_to: '' })
    expect(interviewToValues(interview({ result: '待定' }), 'result')).toMatchObject({ result: '通过', advance_to: 'next_round' })
    expect(interviewToValues(interview({ result: '未通过', technical_feedback: 'weak' }), 'result')).toMatchObject({ result: '未通过', advance_to: '', technical_feedback: 'weak' })
  })

  it('puts what the parser found into the form and leaves the rest', () => {
    const v = { ...newInterviewValues(1, NOW), meeting_link: 'old', appointment_time: '2026-10-14T09:05' }
    const found: ParseLinkResult = { meeting_link: 'https://meeting.tencent.com/x', meeting_platform: '腾讯会议', appointment_time: '2026-10-15T14:00:00+08:00', raw_time_hint: '2026-10-15 14:00', scrape_error: '' }
    const r = applyParsedInvitation(v, found)
    expect(r.filled).toEqual(['link', 'platform', 'time'])
    expect(r.values).toMatchObject({ meeting_link: 'https://meeting.tencent.com/x', meeting_platform: '腾讯会议' })
    expect(r.values.appointment_time).toBe(isoToDateTimeInput('2026-10-15T14:00:00+08:00'))
    const none = applyParsedInvitation(v, { meeting_link: '', meeting_platform: '', appointment_time: null, raw_time_hint: '', scrape_error: '' })
    expect(none.filled).toEqual([])
    expect(none.values).toEqual(v)
  })
})

describe('the quick edit', () => {
  it('starts a waiting interview at "pass, next round" and a recorded one where it is', () => {
    expect(quickEditDefaults('待面试')).toEqual({ result: '通过', advance: 'next_round' })
    expect(quickEditDefaults('未通过')).toEqual({ result: '未通过', advance: '' })
  })

  it('sends the next step only for a pass that has one', () => {
    expect(buildQuickEditRequest({ result: '通过', advance: 'pending_offer' }, 'good')).toEqual({ result: '通过', technical_feedback: 'good', advance_to: 'pending_offer' })
    expect(buildQuickEditRequest({ result: '通过', advance: '' }, 'good')).toEqual({ result: '通过', technical_feedback: 'good' })
    expect(buildQuickEditRequest({ result: '爽约', advance: 'next_round' }, '')).toEqual({ result: '爽约', technical_feedback: '' })
  })
})

describe('what the feedback page makes of a failed call', () => {
  const err = (status: number, code?: string) => ({ response: { status, data: code ? { error: { code } } : undefined } })

  it('tells expired, invalid and answered links from other failures, by the code first and the status without one', () => {
    expect(feedbackFailure(err(410, 'RECRUIT_FEEDBACK_LINK_EXPIRED'))).toBe('expired')
    expect(feedbackFailure(err(404, 'RECRUIT_FEEDBACK_LINK_INVALID'))).toBe('invalid')
    expect(feedbackFailure(err(409, 'RECRUIT_FEEDBACK_ALREADY_SUBMITTED'))).toBe('submitted')
    expect(feedbackFailure(err(410))).toBe('expired')
    expect(feedbackFailure(err(404))).toBe('invalid')
    expect(feedbackFailure(err(409))).toBe('submitted')
  })

  it('does not take a refusal for a verdict on the link', () => {
    expect(feedbackFailure(err(429, 'TOO_MANY_REQUESTS'))).toBe('other')
    expect(feedbackFailure(err(500))).toBe('other')
    expect(feedbackFailure(err(404, 'NOT_FOUND'))).toBe('other') // a 404 with a code of another meaning
    expect(feedbackFailure(new Error('Network Error'))).toBe('other')
    expect(feedbackFailure(undefined)).toBe('other')
  })

  it('counts the characters of the trimmed comment the way the server does', () => {
    expect(commentLength('  123456789  ')).toBe(9)
    expect(commentLength('一二三四五六七八九十')).toBe(10)
    expect(commentLength('😀'.repeat(10))).toBe(10) // 20 UTF-16 units
  })
})

describe('reading what the server sent as it may not be', () => {
  it('reads arrays, records, text and numbers, and nothing from another shape', () => {
    expect(asArray([1])).toEqual([1])
    expect(asArray('x')).toEqual([])
    expect(asRecord({ a: 1 })).toEqual({ a: 1 })
    expect(asRecord([1])).toEqual({})
    expect(asRecord(null)).toEqual({})
    expect(asText('a')).toBe('a')
    expect(asText(5)).toBe('5')
    expect(asText({})).toBe('')
    expect(asNumber(5)).toBe(5)
    expect(asNumber('5')).toBeNull()
    expect(asNumber(NaN)).toBeNull()
    expect(textList(['a', ' ', 3, null, { x: 1 }, 'b'])).toEqual(['a', '3', 'b'])
    expect(textList('one')).toEqual(['one'])
    expect(textList(undefined)).toEqual([])
  })

  it('has an AI evaluation to show only when something in it can be shown', () => {
    expect(aiEvaluationParts(null)).toBeNull()
    expect(aiEvaluationParts({})).toBeNull()
    expect(aiEvaluationParts({ total_score: null, dimensions: 'x', core_advantages: [], interview_suggestions: '  ' })).toBeNull()
    expect(aiEvaluationParts({ total_score: 0 })).toMatchObject({ total: 0 }) // a score of 0 is still a score
    expect(aiEvaluationParts({ total_score: 80, dimensions: { tech_match: 70, stability_match: 'x' }, core_advantages: ['a'], interview_suggestions: 'ask' })).toEqual({
      total: 80, tech: 70, background: null, stability: null, advantages: ['a'], suggestions: ['ask'],
    })
  })
})

describe('links in a pasted invitation', () => {
  it('finds the first web address and stops before the Chinese that follows it', () => {
    expect(firstUrl('会议链接：https://meeting.tencent.com/dm/skip123，请准时参加')).toBe('https://meeting.tencent.com/dm/skip123')
    expect(firstUrl('see HTTP://a.b/c and https://d.e')).toBe('HTTP://a.b/c')
    expect(firstUrl('<https://x.y/z>')).toBe('https://x.y/z')
    expect(firstUrl('no link here')).toBe('')
    expect(firstUrl('')).toBe('')
  })

  it('takes only http and https for a link to click', () => {
    expect(isHttpUrl('https://a.b')).toBe(true)
    expect(isHttpUrl(' HTTP://a.b')).toBe(true)
    expect(isHttpUrl('javascript:alert(1)')).toBe(false)
    expect(isHttpUrl('ftp://a.b')).toBe(false)
    expect(isHttpUrl(null)).toBe(false)
    expect(isHttpUrl('')).toBe(false)
  })
})
