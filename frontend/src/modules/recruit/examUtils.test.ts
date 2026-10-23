import { afterEach, describe, expect, it } from 'vitest'
import i18n from 'i18next'
import {
  AUTOSAVE_MS, PASTE_MIN_CHARS, URGENT_SECONDS, answerText, answeredCount, answersToSend, clearBackup, clockOffset, difficultyLabel, dimensionLabel, examDisplayState,
  examFormErrors, examStageLabel, formatClock, gradeOf, interviewQuestionIndex, interviewQuestionTexts, isAnswered, isChoiceCorrect, linkFailure, optionLetter,
  questionTypeLabel, readBackup, readGrade, readPaper, recommendationLabel, recommendationTone, remainingSeconds, resumeState, sameAnswers, signalsSummary, splitFences,
  splitInline, toggleLetter, writeBackup, type ExamBackup,
} from './examUtils'
import type { ExamQuestion, ExamView } from './examApi'

const t = i18n.t.bind(i18n)

describe('the clock', () => {
  it('measures the server clock against the browser clock', () => {
    expect(clockOffset('2026-10-23T10:00:30Z', new Date('2026-10-23T10:00:00Z').getTime())).toBe(30_000)
    expect(clockOffset(undefined, 5)).toBe(0)
    expect(clockOffset('not a time', 5)).toBe(0)
  })

  it('counts down to the server deadline by the server clock, never below 0', () => {
    const local = new Date('2026-10-23T10:00:00Z').getTime()
    // the browser is 2 minutes slow: by the server it is already 10:02:00
    const offset = 120_000
    expect(remainingSeconds('2026-10-23T10:10:00Z', offset, local)).toBe(480)
    expect(remainingSeconds('2026-10-23T10:10:00Z', 0, local)).toBe(600)
    expect(remainingSeconds('2026-10-23T09:59:00Z', 0, local)).toBe(0)
    expect(remainingSeconds('2026-10-23T10:00:00.400Z', 0, local)).toBe(1) // a started second counts whole
  })

  it('has no remaining time without a deadline', () => {
    expect(remainingSeconds(null, 0, 0)).toBeNull()
    expect(remainingSeconds('garbage', 0, 0)).toBeNull()
  })

  it('writes a clock as mm:ss, or h:mm:ss from an hour', () => {
    expect(formatClock(125)).toBe('02:05')
    expect(formatClock(3725)).toBe('1:02:05')
    expect(formatClock(0)).toBe('00:00')
    expect(formatClock(-5)).toBe('00:00')
  })

  it('keeps rims thresholds: a paste counts from 20 characters, the countdown is red from a minute, saved every 15 s', () => {
    expect(PASTE_MIN_CHARS).toBe(20)
    expect(URGENT_SECONDS).toBe(60)
    expect(AUTOSAVE_MS).toBe(15_000)
  })
})

describe('splitFences: the text of a question as prose and code', () => {
  it('has prose only when there is no fence', () => {
    expect(splitFences('一行\n第二行')).toEqual([{ kind: 'text', text: '一行\n第二行' }])
  })

  it('cuts a fenced block out, with its language, and keeps the text inside as written', () => {
    const parts = splitFences('看代码：\n```python\ndef f(x):\n    return x  # `a`\n```\n指出 bug。')
    expect(parts).toEqual([
      { kind: 'text', text: '看代码：' },
      { kind: 'code', text: 'def f(x):\n    return x  # `a`', lang: 'python' },
      { kind: 'text', text: '指出 bug。' },
    ])
  })

  it('runs an unclosed fence to the end of the text', () => {
    expect(splitFences('先\n```js\nlet a = 1')).toEqual([
      { kind: 'text', text: '先' },
      { kind: 'code', text: 'let a = 1', lang: 'js' },
    ])
  })

  it('closes a four-backtick fence only with four or more, so a shorter fence inside is code', () => {
    const parts = splitFences('````md\n```\ninner\n```\n````\nafter')
    expect(parts[0]).toEqual({ kind: 'code', text: '```\ninner\n```', lang: 'md' })
    expect(parts[1]).toEqual({ kind: 'text', text: 'after' })
  })

  it('drops blank prose and reads CRLF', () => {
    expect(splitFences('\n\n```\nx\r\n```\r\n')).toEqual([{ kind: 'code', text: 'x', lang: undefined }])
  })
})

describe('splitInline: `code` inside a line', () => {
  it('cuts out code spans', () => {
    expect(splitInline('调用 `foo()` 与 `bar`。')).toEqual([
      { code: false, text: '调用 ' }, { code: true, text: 'foo()' }, { code: false, text: ' 与 ' }, { code: true, text: 'bar' }, { code: false, text: '。' },
    ])
  })

  it('reads a run of backticks as the delimiter, so a single one can sit inside', () => {
    expect(splitInline('用 ``a ` b`` 这个')).toEqual([{ code: false, text: '用 ' }, { code: true, text: 'a ` b' }, { code: false, text: ' 这个' }])
  })

  it('shows an unclosed backtick as it is', () => {
    expect(splitInline('a ` b')).toEqual([{ code: false, text: 'a ` b' }])
  })

  it('leaves a tag as the characters it is made of', () => {
    expect(splitInline('<script>alert(1)</script>')).toEqual([{ code: false, text: '<script>alert(1)</script>' }])
  })
})

describe('answers', () => {
  it('names the options A, B, C ...', () => {
    expect([0, 1, 5].map(optionLetter)).toEqual(['A', 'B', 'F'])
  })

  it('knows what is an answer', () => {
    expect(isAnswered('A')).toBe(true)
    expect(isAnswered(['A'])).toBe(true)
    expect(isAnswered('  ')).toBe(false)
    expect(isAnswered([])).toBe(false)
    expect(isAnswered(undefined)).toBe(false)
  })

  it('toggles a letter of a multiple choice, sorted and without duplicates', () => {
    expect(toggleLetter(undefined, 'C')).toEqual(['C'])
    expect(toggleLetter(['C'], 'A')).toEqual(['A', 'C'])
    expect(toggleLetter(['A', 'C'], 'A')).toEqual(['C'])
    expect(toggleLetter('A', 'B')).toEqual(['B'])
  })

  it('sends only the questions that have an answer', () => {
    expect(answersToSend({ 1: 'A', 2: '', 3: [], 4: ['A', 'B'], 5: '  ', 6: 'text' })).toEqual({ 1: 'A', 4: ['A', 'B'], 6: 'text' })
  })

  it('counts the answered questions of a paper and compares two sets of answers by what is answered', () => {
    expect(answeredCount([{ id: 1 }, { id: 2 }, { id: 3 }], { 1: 'A', 3: ' ' })).toBe(1)
    expect(sameAnswers({ 1: 'A', 2: '' }, { 1: 'A' })).toBe(true)
    expect(sameAnswers({ 1: 'A' }, { 1: 'B' })).toBe(false)
    expect(sameAnswers({ 2: 'x', 1: 'A' }, { 1: 'A', 2: 'x' })).toBe(true)
  })

  it('writes an answer as one line', () => {
    expect(answerText(['A', 'C'])).toBe('A,C')
    expect(answerText('abc')).toBe('abc')
    expect(answerText(null)).toBe('')
  })

  const q = (type: ExamQuestion['type'], answer: ExamQuestion['answer']): ExamQuestion => ({ id: 1, type, dimension: '基础知识', question: 'q', answer, score: 5 })
  it('judges a choice answer the way the server does: the same letters in any order', () => {
    expect(isChoiceCorrect(q('single_choice', 'A'), 'A')).toBe(true)
    expect(isChoiceCorrect(q('single_choice', 'A'), 'B')).toBe(false)
    expect(isChoiceCorrect(q('multiple_choice', ['A', 'C']), ['C', 'A'])).toBe(true)
    expect(isChoiceCorrect(q('multiple_choice', ['A', 'C']), ['A'])).toBe(false)
    expect(isChoiceCorrect(q('single_choice', 'A'), undefined)).toBe(false)
    expect(isChoiceCorrect(q('short_answer', undefined), 'x')).toBeUndefined()
  })
})

describe('the backup a page keeps in sessionStorage', () => {
  afterEach(() => sessionStorage.clear())
  const backup: ExamBackup = { answers: { 1: 'A' }, seq: 4, counters: { switch_count: 1, paste_count: 0, fullscreen_exits: 0, integrity: { pastes: [], switch_seconds: 3 } } }

  it('writes, reads and clears a backup per token', () => {
    writeBackup('tok', backup)
    expect(readBackup('tok')).toEqual(backup)
    expect(readBackup('other')).toBeNull()
    clearBackup('tok')
    expect(readBackup('tok')).toBeNull()
  })

  it('reads nothing from a backup that is not one', () => {
    sessionStorage.setItem('exam-backup:tok', 'not json')
    expect(readBackup('tok')).toBeNull()
    sessionStorage.setItem('exam-backup:tok', JSON.stringify({ seq: 'x' }))
    expect(readBackup('tok')).toBeNull()
  })

  it('resumes from the backup when it is at least as new as the server, and flags it as unsaved when it differs', () => {
    expect(resumeState({ answers: { 1: 'B' }, save_seq: 4 }, backup)).toMatchObject({ answers: { 1: 'A' }, seq: 4, fromBackup: true })
    expect(resumeState({ answers: { 1: 'A' }, save_seq: 3 }, backup)).toMatchObject({ fromBackup: false })
  })

  it('resumes from the server when another page saved later than the backup', () => {
    const r = resumeState({ answers: { 1: 'C' }, save_seq: 9 }, backup)
    expect(r).toMatchObject({ answers: { 1: 'C' }, seq: 9, counters: null, fromBackup: false })
  })

  it('resumes from the server when there is no backup', () => {
    expect(resumeState({ answers: { 2: 'x' }, save_seq: 0 }, null)).toMatchObject({ answers: { 2: 'x' }, seq: 0, counters: null })
  })
})

describe('the readers of the server JSON', () => {
  it('reads a paper, and an empty one from what is not a paper', () => {
    expect(readPaper({ version: 1, duration_minutes: 60, total_score: 100, questions: [{ id: 1, score: 5 }, 'junk', null] }).questions).toHaveLength(1)
    expect(readPaper({}).questions).toEqual([])
    expect(readPaper(null).total_score).toBe(0)
    expect(readPaper({ questions: [{ id: 1, score: 5 }, { id: 2, score: 7 }] }).total_score).toBe(12)
  })

  it('reads a grade only when there is one', () => {
    expect(readGrade({ grade_result: {} })).toBeNull()
    expect(readGrade({ grade_result: null })).toBeNull()
    const g = { total_score: 80, per_question: [{ id: 2, got: 3 }] }
    expect(readGrade({ grade_result: g as never })).toBe(g)
    expect(gradeOf(g as never, 2)?.got).toBe(3)
    expect(gradeOf(null, 2)).toBeUndefined()
  })

  it('reads the texts of the interview list, in both shapes, and finds a question where the server counts it', () => {
    const list = [{ question: ' 甲 ', source: '笔试' }, '乙', { question: '  ' }, 7, { question: '丙' }]
    expect(interviewQuestionTexts(list)).toEqual(['甲', '乙', '丙'])
    expect(interviewQuestionTexts(null)).toEqual([])
    // the server's list has every entry, a blank one too: the index counts them
    expect(interviewQuestionIndex(list, '丙')).toBe(4)
    expect(interviewQuestionIndex(list, '没有')).toBe(-1)
  })
})

describe('states, tones and signals', () => {
  const exam = (over: Partial<ExamView>): Pick<ExamView, 'display_state' | 'token_expiry' | 'started_at'> => ({ display_state: 'sent', token_expiry: null, started_at: null, ...over })

  it('shows a sent exam as expired once its link ran out, even if the list was read before', () => {
    const now = new Date('2026-10-23T10:00:00Z').getTime()
    expect(examDisplayState(exam({ token_expiry: '2026-10-23T09:00:00Z' }), now)).toBe('expired')
    expect(examDisplayState(exam({ token_expiry: '2026-10-23T11:00:00Z' }), now)).toBe('sent')
    expect(examDisplayState(exam({ token_expiry: '2026-10-23T09:00:00Z', started_at: '2026-10-23T08:00:00Z' }), now)).toBe('sent') // started: the deadline rules
    expect(examDisplayState(exam({ display_state: 'graded', token_expiry: '2026-10-23T09:00:00Z' }), now)).toBe('graded')
  })

  it('tones the recommendation', () => {
    expect(recommendationTone('推荐进面')).toBe('success')
    expect(recommendationTone('谨慎')).toBe('warning')
    expect(recommendationTone('不建议')).toBe('error')
    expect(recommendationTone(null)).toBe('default')
  })

  const base = { switch_count: 0, paste_count: 0, fullscreen_exits: 0, auto_submitted: false, submit_kind: 'candidate' as const, time_used_seconds: 600, late_seconds: 0, signals: {} }
  it('has no signal for an exam nothing was seen of', () => {
    expect(signalsSummary(base)).toMatchObject({ hasSignal: false, usedMinutes: 10 })
  })

  it('has a signal for a switch, a paste, a full-screen exit, an automatic hand-in, a late one or a mostly pasted answer', () => {
    for (const over of [{ switch_count: 1 }, { paste_count: 2 }, { fullscreen_exits: 1 }, { auto_submitted: true }, { late_seconds: 3 }, { signals: { large_paste_questions: [2] } }]) {
      expect(signalsSummary({ ...base, ...over }).hasSignal, JSON.stringify(over)).toBe(true)
    }
    expect(signalsSummary({ ...base, submit_kind: 'server_timeout' }).serverTimeout).toBe(true)
    expect(signalsSummary({ ...base, time_used_seconds: null }).usedMinutes).toBeNull()
  })

  it('survives signals that are not what the server writes', () => {
    expect(signalsSummary({ ...base, signals: { large_paste_questions: 'x' } as never }).largePasteQuestions).toEqual([])
  })
})

describe('words', () => {
  it('words the stored Chinese vocabularies, and shows an unknown word as stored', () => {
    expect(difficultyLabel(t, '中级')).toBe('中级')
    expect(difficultyLabel(t, '专家')).toBe('专家')
    expect(dimensionLabel(t, '简历真实性核验')).toBe('简历真实性核验')
    expect(dimensionLabel(t, '别的维度')).toBe('别的维度')
    expect(recommendationLabel(t, '推荐进面')).toBe('推荐进面')
    expect(recommendationLabel(t, '未知')).toBe('未知')
    expect(questionTypeLabel(t, 'code')).toBe('代码题')
  })

  it('words a stream stage by the wording of the stream, else the common one, else working', () => {
    expect(examStageLabel(t, 'generate', 'calling', 'm1')).toBe('出题大师连接 m1')
    expect(examStageLabel(t, 'grade', 'objective', 'm1')).toBe('选择题已由系统判分')
    expect(examStageLabel(t, 'generate', 'open', 'm1')).toBe('已建立连接')
    expect(examStageLabel(t, 'grade', 'no_such_stage', 'm1')).toBe('处理中')
    expect(examStageLabel(t, 'grade', '', '')).toBe('等待中')
  })
})

describe('how a refused call of the public link is told apart', () => {
  const refused = (status: number, code?: string, details?: unknown) => ({ response: { status, data: { error: { code, details } } } })
  it('maps the codes of the exam link and the shared 429', () => {
    expect(linkFailure(refused(404, 'RECRUIT_EXAM_LINK_INVALID'))).toBe('invalid')
    expect(linkFailure(refused(410, 'RECRUIT_EXAM_LINK_EXPIRED'))).toBe('expired')
    expect(linkFailure(refused(409, 'RECRUIT_EXAM_ALREADY_SUBMITTED'))).toBe('submitted')
    expect(linkFailure(refused(409, 'RECRUIT_EXAM_TIME_UP'))).toBe('timeUp')
    expect(linkFailure(refused(429, 'TOO_MANY_REQUESTS'))).toBe('rateLimited')
    expect(linkFailure(refused(429))).toBe('rateLimited')
  })

  it('tells a save number that is too old from every other validation failure', () => {
    expect(linkFailure(refused(400, 'RECRUIT_FIELD_INVALID', { field: 'seq' }))).toBe('seq')
    expect(linkFailure(refused(400, 'RECRUIT_FIELD_INVALID', { field: 'answers' }))).toBe('other')
  })

  it('takes a dropped connection and anything else as other', () => {
    expect(linkFailure(new Error('Network Error'))).toBe('other')
    expect(linkFailure(refused(500))).toBe('other')
    expect(linkFailure(undefined)).toBe('other')
  })
})

describe('the form that asks for a paper', () => {
  const ok = { single_choice: '3', multiple_choice: '0', short_answer: '4', code: '1', time_limit_minutes: '0' }
  it('accepts rims defaults', () => {
    expect(examFormErrors(ok)).toEqual({})
  })

  it('refuses a count out of its range, a blank box and a fraction', () => {
    expect(examFormErrors({ ...ok, single_choice: '21' })).toEqual({ single_choice: true })
    expect(examFormErrors({ ...ok, code: '11' })).toEqual({ code: true })
    expect(examFormErrors({ ...ok, short_answer: '' })).toEqual({ short_answer: true })
    expect(examFormErrors({ ...ok, multiple_choice: '1.5' })).toEqual({ multiple_choice: true })
    expect(examFormErrors({ ...ok, time_limit_minutes: '481' })).toEqual({ time_limit_minutes: true })
    expect(examFormErrors({ ...ok, time_limit_minutes: '-1' })).toEqual({ time_limit_minutes: true })
  })

  it('refuses more than 30 questions in all', () => {
    expect(examFormErrors({ single_choice: '20', multiple_choice: '10', short_answer: '0', code: '0', time_limit_minutes: '0' })).toEqual({})
    expect(examFormErrors({ single_choice: '20', multiple_choice: '10', short_answer: '1', code: '0', time_limit_minutes: '0' })).toEqual({ total: true })
  })
})
