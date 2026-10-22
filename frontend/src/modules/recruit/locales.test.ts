import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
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

// The error codes and the field names the recruitment API can answer with are read from its Go source at test time,
// so a code or a field added there without a wording here fails this test (nothing to keep in step by hand).
const BACKEND_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../backend/internal')

function goSources(dir: string): string[] {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = path.join(dir, e.name)
    // The config package reads RECRUIT_* environment variables (RECRUIT_AI_WORKERS): names, not error codes.
    if (e.isDirectory()) return e.name === 'config' ? [] : goSources(full)
    return e.name.endsWith('.go') && !e.name.endsWith('_test.go') ? [fs.readFileSync(full, 'utf8')] : []
  })
}
const sources = goSources(BACKEND_DIR)
const matches = (re: RegExp, group = 1) => [...new Set(sources.flatMap((src) => [...src.matchAll(re)].map((m) => m[group])))].sort()

// Every RECRUIT_* code written as a string anywhere in the backend (errors.go and the handler define them).
export const ERROR_CODES = matches(/"(RECRUIT_[A-Z0-9_]+)"/g)

// The field names error.details.field can carry: the first argument of invalid()/tooLong(), the field argument of
// the text()/number() cleaners, and a ValidationError's Field.
export const FIELDS = [
  ...matches(/\b(?:invalid|tooLong)\(\s*"([a-z_]+)"/g),
  ...matches(/\b(?:text|number)\([^"\n]*?,\s*"([a-z_]+)"/g),
  ...matches(/\bField:\s*"([a-z_]+)"/g),
].filter((f, i, all) => all.indexOf(f) === i).sort()

describe('recruit locale keys', () => {
  it('has the same keys in Chinese and English', () => {
    const z = new Set(leaves(zhRecruit))
    const e = new Set(leaves(enRecruit))
    expect([...z].filter((k) => !e.has(k))).toEqual([])
    expect([...e].filter((k) => !z.has(k))).toEqual([])
  })

  it('finds the codes and the fields in the backend source (the scan itself is working)', () => {
    expect(ERROR_CODES.length).toBeGreaterThan(30)
    expect(ERROR_CODES).toContain('RECRUIT_PHONE_TAKEN')
    expect(ERROR_CODES).toContain('RECRUIT_FIELD_INVALID')
    expect(FIELDS).toContain('page')
    expect(FIELDS).toContain('name')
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
