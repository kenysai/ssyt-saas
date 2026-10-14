import { describe, expect, it } from 'vitest'
import en from '@/locales/en.json'
import zh from '@/locales/zh.json'
import { CANDIDATE_STATUSES, CANDIDATE_STATUS_KEYS, DIRECTION_KEYS, JOB_STATUS_KEYS, REASON_KEYS, REJECTION_REASONS, RESERVE_DIRECTIONS, RESERVE_REASONS, SOURCES, SOURCE_KEYS } from './api'
import { messageKey } from './utils'

type Tree = { [key: string]: string | Tree }

// The leaf keys of a locale tree, as dotted paths. English plurals ("minutesAgo_one" / "_other") count as the
// plain key Chinese has, since Chinese has no plural forms.
function leaves(tree: Tree, prefix = ''): string[] {
  return Object.entries(tree).flatMap(([k, v]) => {
    const path = prefix ? `${prefix}.${k}` : k
    return typeof v === 'string' ? [path.replace(/_(one|other)$/, '')] : leaves(v, path)
  })
}

const zhRecruit = (zh as unknown as { recruit: Tree }).recruit
const enRecruit = (en as unknown as { recruit: Tree }).recruit
const has = (tree: Tree, path: string) => path.split('.').reduce<string | Tree | undefined>((o, k) => (typeof o === 'object' ? o[k] : undefined), tree) !== undefined

// Every error code the recruitment API can answer with (backend/internal/modules/recruit/errors.go).
const ERROR_CODES = [
  'RECRUIT_CANDIDATE_NOT_FOUND', 'RECRUIT_EVENT_NOT_FOUND', 'RECRUIT_JOB_NOT_FOUND', 'RECRUIT_TEAM_NOT_FOUND', 'RECRUIT_TARGET_JOB_NOT_FOUND',
  'RECRUIT_PROJECT_NOT_FOUND', 'RECRUIT_INVALID_STATUS', 'RECRUIT_REJECT_REASON_REQUIRED', 'RECRUIT_REJECT_REASON_TOO_LONG',
  'RECRUIT_REJECT_NOTE_TOO_LONG', 'RECRUIT_PHONE_REQUIRED', 'RECRUIT_PHONE_INVALID', 'RECRUIT_NAME_REQUIRED', 'RECRUIT_RESUME_TEXT_REQUIRED',
  'RECRUIT_POOL_CANDIDATE_NO_JOB', 'RECRUIT_IN_TRASH', 'RECRUIT_ALREADY_IN_POOL', 'RECRUIT_RECOMMEND_NOT_ALLOWED', 'RECRUIT_SAME_JOB',
  'RECRUIT_ALREADY_TRASHED', 'RECRUIT_NOT_IN_TRASH', 'RECRUIT_NEED_TRASH_FIRST', 'RECRUIT_NOTE_REQUIRED', 'RECRUIT_NOTE_TOO_LONG',
  'RECRUIT_NOT_A_NOTE', 'RECRUIT_NOT_YOUR_NOTE', 'RECRUIT_TEAM_NAME_REQUIRED', 'RECRUIT_TEAM_NAME_TOO_LONG', 'RECRUIT_TEAM_NAME_TAKEN',
  'RECRUIT_TEAM_HAS_JOBS', 'RECRUIT_JOB_TITLE_REQUIRED', 'RECRUIT_JOB_IN_USE', 'RECRUIT_EMPTY_IDS', 'RECRUIT_INVALID_SCOPE', 'RECRUIT_INVALID_SORT',
  'RECRUIT_PHONE_TAKEN', 'RECRUIT_FIELD_INVALID', 'RECRUIT_FIELD_TOO_LONG', 'RECRUIT_SALARY_RANGE',
]

// The field names the API reports in error.details.field.
const FIELDS = [
  'name', 'phone', 'email', 'base_city', 'job_id', 'expected_salary', 'years_of_experience', 'age', 'source', 'resume_text', 'stability_assessment',
  'stability_qa', 'title', 'department', 'base_location', 'job_description', 'status', 'headcount', 'salary_min', 'salary_max', 'project_team_id',
  'project_id', 'description', 'stability_template', 'reason', 'direction', 'note', 'tags', 'ids', 'page',
]

describe('recruit locale keys', () => {
  it('has the same keys in Chinese and English', () => {
    const z = new Set(leaves(zhRecruit))
    const e = new Set(leaves(enRecruit))
    expect([...z].filter((k) => !e.has(k))).toEqual([])
    expect([...e].filter((k) => !z.has(k))).toEqual([])
  })

  it('words every error code the API can answer with', () => {
    for (const code of ERROR_CODES) {
      expect(has(zhRecruit, `message.${messageKey(code)}`), `zh message for ${code}`).toBe(true)
      expect(has(enRecruit, `message.${messageKey(code)}`), `en message for ${code}`).toBe(true)
    }
  })

  it('names every field a validation error can point at', () => {
    for (const f of FIELDS) expect(has(zhRecruit, `field.${f}`), `field ${f}`).toBe(true)
  })

  it('labels every fixed word the screens show', () => {
    for (const s of CANDIDATE_STATUSES) expect(has(zhRecruit, `status.${CANDIDATE_STATUS_KEYS[s]}`), s).toBe(true)
    for (const [, k] of Object.entries(JOB_STATUS_KEYS)) expect(has(zhRecruit, `status.${k}`), k).toBe(true)
    for (const w of [...REJECTION_REASONS, ...RESERVE_REASONS]) expect(has(zhRecruit, `label.${REASON_KEYS[w]}`), w).toBe(true)
    for (const w of RESERVE_DIRECTIONS) expect(has(zhRecruit, `label.${DIRECTION_KEYS[w]}`), w).toBe(true)
    for (const w of SOURCES) expect(has(zhRecruit, `label.${SOURCE_KEYS[w]}`), w).toBe(true)
  })

  it('keeps the Chinese of the fixed words identical to what the server stores', () => {
    for (const s of CANDIDATE_STATUSES) expect((zhRecruit.status as Tree)[CANDIDATE_STATUS_KEYS[s]]).toBe(s)
  })
})
