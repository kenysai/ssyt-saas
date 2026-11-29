import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import en from '@/locales/en.json'
import zh from '@/locales/zh.json'
import { CANDIDATE_STATUSES, CANDIDATE_STATUS_KEYS, DIRECTION_KEYS, JOB_STATUS_KEYS, REASON_KEYS, REJECTION_REASONS, RESERVE_DIRECTIONS, RESERVE_REASONS, SOURCES, SOURCE_KEYS } from './api'
import { messageKey } from './utils'

const RECRUIT_SRC_DIR = path.dirname(fileURLToPath(import.meta.url))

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
// so a code or a field added there without a wording here fails this test (nothing to keep in step by hand). Only the
// recruitment package is scanned: other modules use the same Field: "..." shape for their own API, and their fields
// have nothing to do with these wordings.
const BACKEND_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../backend/internal')
const RECRUIT_GO_DIR = path.join(BACKEND_DIR, 'modules', 'recruit')

function goSources(dir: string): string[] {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = path.join(dir, e.name)
    // The config package reads RECRUIT_* environment variables (RECRUIT_AI_WORKERS): names, not error codes.
    if (e.isDirectory()) return e.name === 'config' ? [] : goSources(full)
    return e.name.endsWith('.go') && !e.name.endsWith('_test.go') ? [fs.readFileSync(full, 'utf8')] : []
  })
}
const sources = goSources(RECRUIT_GO_DIR)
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

// The wording of the resume intake (recruit.intake.*) is looked up with keys written in the components, and with keys built
// from what the server sends (a stream's stage, a batch log's key). Both are read from the source at test time.
describe('recruit intake wording', () => {
  const walk = (dir: string): string[] =>
    fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
      const full = path.join(dir, e.name)
      if (e.isDirectory()) return walk(full)
      return /\.tsx?$/.test(e.name) && !/\.test\.tsx?$/.test(e.name) ? [fs.readFileSync(full, 'utf8')] : []
    })
  const frontend = walk(RECRUIT_SRC_DIR).join('\n')
  const stringKeys = [...new Set([...frontend.matchAll(/['"`](recruit\.[A-Za-z0-9_.]+)['"`]/g)].map((m) => m[1]))]

  it('has every static key a recruitment component or helper asks for, in Chinese and in English', () => {
    expect(stringKeys.length).toBeGreaterThan(150)
    for (const key of stringKeys) {
      const k = key.replace(/^recruit\./, '')
      expect(has(zhRecruit, k), `zh ${key}`).toBe(true)
      // English has plural forms of a key that has a count (key_one / key_other)
      expect(has(enRecruit, k) || has(enRecruit, `${k}_other`), `en ${key}`).toBe(true)
    }
  })

  const goStage = fs.readdirSync(path.join(BACKEND_DIR, 'modules/recruit')).filter((f) => f.endsWith('.go') && !f.endsWith('_test.go'))
  const goSrc = goStage.map((f) => fs.readFileSync(path.join(BACKEND_DIR, 'modules/recruit', f), 'utf8')).join('\n')

  it('words every stage the streams can send, in the common wording or in the wording of each stream that sends it', () => {
    const stages = [...new Set([...goSrc.matchAll(/\bevt\(\s*"([a-z_]+)"/g)].map((m) => m[1]))].sort()
    expect(stages).toContain('clean_done')
    // saved / done differ per stream and are worded for each; every other stage has one wording for all streams
    for (const stage of stages) {
      const common = has(zhRecruit, `intake.stage.common.${stage}`)
      const perStream = ['upload', 'reupload', 'rescore', 'parse'].every((k) => has(zhRecruit, `intake.stage.${k}.${stage}`))
      expect(common || perStream, `a wording for the stage ${stage}`).toBe(true)
      expect(has(enRecruit, `intake.stage.common.${stage}`) || ['upload', 'reupload', 'rescore', 'parse'].every((k) => has(enRecruit, `intake.stage.${k}.${stage}`)), `en ${stage}`).toBe(true)
    }
  })

  it('words every line the batch log can have', () => {
    const keys = [...new Set([...goSrc.matchAll(/\bblog\(\s*\w+,\s*"([a-z_.]+)"/g)].map((m) => m[1].replace(/\./g, '_')))].sort()
    expect(keys).toContain('file_success')
    for (const key of keys) {
      expect(has(zhRecruit, `intake.batchLog.${key}`), `zh batch log ${key}`).toBe(true)
      // English may spell a count as _one / _other (the repo's plural convention)
      expect(has(enRecruit, `intake.batchLog.${key}`) || has(enRecruit, `intake.batchLog.${key}_other`), `en batch log ${key}`).toBe(true)
    }
  })

  it('labels every setting the settings page lists', () => {
    const keys = [...new Set([...goSrc.matchAll(/Setting\w+\s*=\s*"([a-z_]+)"/g)].map((m) => m[1]))]
    expect(keys.length).toBe(13) // the intake's nine and the four of the report insight
    for (const key of keys) {
      expect(has(zhRecruit, `intake.settings.label.${key}`), `zh setting ${key}`).toBe(true)
      expect(has(enRecruit, `intake.settings.label.${key}`), `en setting ${key}`).toBe(true)
    }
  })
})

