import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import en from './en.json'
import zh from './zh.json'

// The error codes, their Chinese messages and the field names the API can answer with are read from the Go source at
// test time, so a code or a field added there without a wording in errors.* fails here (nothing to keep in step by hand).
// Recruitment codes (RECRUIT_*) are worded under recruit.message.* and checked by modules/recruit/locales.test.ts.
const BACKEND_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../backend/internal')

function goSources(dir: string): string[] {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = path.join(dir, e.name)
    if (e.isDirectory()) return goSources(full)
    return e.name.endsWith('.go') && !e.name.endsWith('_test.go') ? [fs.readFileSync(full, 'utf8')] : []
  })
}
const sources = goSources(BACKEND_DIR)
const all = (re: RegExp, group = 1) => sources.flatMap((src) => [...src.matchAll(re)].map((m) => m[group]))
const unique = (xs: string[]) => [...new Set(xs)].sort()

// Every Def(status, "CODE", "message") in the backend, with its message.
const DEFS = new Map<string, string>()
for (const src of sources) {
  for (const m of src.matchAll(/Def\(\s*http\.Status\w+,\s*"([A-Z0-9_]+)",\s*"([^"]*)"/g)) DEFS.set(m[1], m[2])
}
// Codes answered without a Def: response.Fail(c, status, "CODE", ...) outside recruitment.
const FAIL_CODES = unique(all(/response\.Fail\(\s*c,\s*[\w.]+,\s*"([A-Z0-9_]+)"/g)).filter((c) => !c.startsWith('RECRUIT_'))
const CODES = unique([...DEFS.keys(), ...FAIL_CODES])

// The field names details.field can carry: a JSON field with a binding rule (BindError names it), the argument of
// Required(...) and of the helpers that report a field by name, a With("field", ...) and the invoice's length limits.
const FIELDS = unique([
  ...all(/`([^`]*\bbinding:"[^"]*"[^`]*)`/g).flatMap((tag) => tag.match(/json:"([a-z0-9_]+)/)?.[1] ?? []),
  ...all(/\bRequired\("([a-z0-9_]+)"\)/g),
  ...all(/\.With\("field",\s*"([a-z0-9_]+)"/g),
  ...all(/\b(?:invalidDate|parseDate|checkDate|checkLen|CheckLen|fieldTooLong|TooLong)\("([a-z0-9_]+)"/g),
  ...all(/\{"([a-z0-9_]+)",\s*[\w.]+,\s*\w+\}/g),
])
// Any JSON name a request can carry: a value of the wrong type is answered with REQUEST_FIELD_INVALID {field: <it>}.
const JSON_NAMES = new Set(all(/json:"([a-z0-9_]+)/g))

// The list the backend writes from its registry (go test ./internal/app -run TestErrorCodesList -update).
const REGISTERED = fs
  .readFileSync(path.join(BACKEND_DIR, 'app/testdata/error_codes.txt'), 'utf8')
  .trim()
  .split('\n')
  .map((line) => line.split('\t')[0])

type Tree = { [key: string]: string | Tree }
const zhErrors = (zh as unknown as { errors: Tree }).errors
const enErrors = (en as unknown as { errors: Tree }).errors
const codeKeys = (tree: Tree) => Object.keys(tree).filter((k) => k !== 'field').sort()
const fieldKeys = (tree: Tree) => Object.keys(tree.field as Tree).sort()

describe('error code locale keys', () => {
  it('finds the codes and the fields in the backend source (the scan itself is working)', () => {
    expect(DEFS.size).toBeGreaterThan(150)
    expect(CODES).toContain('EMPLOYEE_NOT_FOUND')
    expect(CODES).toContain('NOT_FOUND') // recruitment's own response.Fail
    // every code the backend's registry lists is found by the scan
    expect(REGISTERED.filter((c) => !DEFS.has(c))).toEqual([])
    expect(FIELDS).toEqual(expect.arrayContaining(['name', 'username', 'bill_to_name', 'start_time', 'estimated_end_date']))
  })

  it('words every code in Chinese and English', () => {
    expect(CODES.filter((c) => typeof zhErrors[c] !== 'string')).toEqual([])
    expect(CODES.filter((c) => typeof enErrors[c] !== 'string')).toEqual([])
  })

  it('has no wording for a code the backend no longer has, and the same keys in both languages', () => {
    expect(codeKeys(zhErrors).filter((c) => !CODES.includes(c))).toEqual([])
    expect(codeKeys(enErrors)).toEqual(codeKeys(zhErrors))
    expect(fieldKeys(enErrors)).toEqual(fieldKeys(zhErrors))
  })

  it("keeps the Chinese identical to the backend's message", () => {
    const differ = [...DEFS].filter(([code, msg]) => zhErrors[code] !== msg).map(([code]) => code)
    expect(differ).toEqual([])
  })

  it('uses the same placeholders in English as in Chinese', () => {
    const vars = (s: string) => [...s.matchAll(/\{\{(\w+)\}\}/g)].map((m) => m[1]).sort()
    for (const code of codeKeys(zhErrors)) expect(vars(enErrors[code] as string), code).toEqual(vars(zhErrors[code] as string))
  })

  it('names every field an error can point at, and only fields a request can carry', () => {
    const labels = fieldKeys(zhErrors)
    expect(FIELDS.filter((f) => !labels.includes(f))).toEqual([])
    expect(labels.filter((f) => !FIELDS.includes(f) && !JSON_NAMES.has(f))).toEqual([])
  })
})
