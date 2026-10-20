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

function goFiles(dir: string): { pkg: string; src: string }[] {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = path.join(dir, e.name)
    if (e.isDirectory()) return goFiles(full)
    if (!e.name.endsWith('.go') || e.name.endsWith('_test.go')) return []
    const src = fs.readFileSync(full, 'utf8')
    return [{ pkg: src.match(/^package (\w+)/m)?.[1] ?? '', src }]
  })
}
const files = goFiles(BACKEND_DIR)
const sources = files.map((f) => f.src)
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

// The text between the braces of a block whose "{" is at src[open].
function braced(src: string, open: number): string {
  let depth = 0
  for (let i = open; i < src.length; i++) {
    if (src[i] === '{') depth++
    else if (src[i] === '}' && --depth === 0) return src.slice(open + 1, i)
  }
  return ''
}

// Every struct type by "package.Name", with its body.
const STRUCTS = new Map<string, string>()
for (const { pkg, src } of files) {
  for (const m of src.matchAll(/\btype\s+(\w+)\s+struct\s*\{/g)) STRUCTS.set(`${pkg}.${m[1]}`, braced(src, m.index + m[0].length - 1))
}

// The JSON names of every request body a handler binds (ShouldBindJSON(&req), bind(c, &req), ...), including the
// structs its fields are made of: a value of the wrong JSON type in any of them is REQUEST_FIELD_INVALID {field}.
const unbound: string[] = []
const BOUND_FIELDS = (() => {
  const bodies: { pkg: string; body: string }[] = []
  for (const { pkg, src } of files) {
    for (const fn of src.split(/\nfunc /)) {
      for (const v of new Set([...fn.matchAll(/\b\w*[bB]ind\w*\(\s*(?:c,\s*)?&(\w+)\s*\)/g)].map((m) => m[1]))) {
        const named = fn.match(new RegExp(`\\bvar\\s+${v}\\s+(?:(\\w+)\\.)?(\\w+)\\s*\\n`))
        const anonymous = new RegExp(`\\bvar\\s+${v}\\s+struct\\s*\\{`).exec(fn)
        const short = fn.match(new RegExp(`\\b${v}\\s*:?=\\s*&?(?:(\\w+)\\.)?(\\w+)\\{`))
        const type = named ?? short
        if (anonymous) bodies.push({ pkg, body: braced(fn, anonymous.index + anonymous[0].length - 1) })
        else if (type && STRUCTS.has(`${type[1] ?? pkg}.${type[2]}`)) bodies.push({ pkg: type[1] ?? pkg, body: STRUCTS.get(`${type[1] ?? pkg}.${type[2]}`)! })
        else unbound.push(`${pkg}: ${v}`)
      }
    }
  }
  const names = new Set<string>()
  const seen = new Set<string>()
  const visit = (pkg: string, body: string) => {
    for (const m of body.matchAll(/json:"([a-z0-9_]+)/g)) names.add(m[1])
    for (const line of body.split('\n')) {
      // the type of a field ("Name []*pkg.Type `tag`") or an embedded struct ("pkg.Type")
      const code = line.replace(/\/\/.*$/, '').replace(/`[^`]*`/, '').trim()
      const type = code.match(/^(?:\w+\s+)?[[\]*]*(?:(\w+)\.)?(\w+)(?:\s*struct\s*\{)?$/)
      if (!type) continue
      const key = `${type[1] ?? pkg}.${type[2]}`
      if (STRUCTS.has(key) && !seen.has(key)) {
        seen.add(key)
        visit(type[1] ?? pkg, STRUCTS.get(key)!)
      }
    }
  }
  for (const { pkg, body } of bodies) visit(pkg, body)
  return [...names]
})()

// The field names details.field can carry: a JSON field of a bound request (BindError names it), the argument of
// Required(...) and of the helpers that report a field by name, a With("field", ...) and the invoice's length limits.
const FIELDS = unique([
  ...BOUND_FIELDS,
  ...all(/`([^`]*\bbinding:"[^"]*"[^`]*)`/g).flatMap((tag) => tag.match(/json:"([a-z0-9_]+)/)?.[1] ?? []),
  ...all(/\bRequired\("([a-z0-9_]+)"\)/g),
  ...all(/\.With\("field",\s*"([a-z0-9_]+)"/g),
  ...all(/\b(?:invalidDate|parseDate|checkDate|checkLen|CheckLen|fieldTooLong|TooLong)\("([a-z0-9_]+)"/g),
  ...all(/\{"([a-z0-9_]+)",\s*[\w.]+,\s*\w+\}/g),
])
// Any JSON name a request can carry: a value of the wrong type is answered with REQUEST_FIELD_INVALID {field: <it>}.
const JSON_NAMES = new Set(all(/json:"([a-z0-9_]+)/g))

// The path and query parameter names details.param can carry (REQUEST_PARAM_INVALID): every name a handler reads
// (c.Param("id"), c.Query("page_size"), a form:"..." tag), the argument of Param(...), and the names handed to the
// helpers that report a parameter they were given (pathID(c, "eid"), bad("cursor"), {"workplace_id", &filter...}).
const PARAM_HELPERS = (() => {
  const helpers = new Set(['Param'])
  for (let grew = true; grew; ) {
    grew = false
    for (const src of sources) {
      for (const fn of src.split(/\nfunc /)) {
        const name = fn.match(/^(?:\([^)]*\)\s*)?(\w+)/)?.[1]
        if (!name || helpers.has(name)) continue
        const forwards = [...fn.matchAll(/\b(\w+)\(\s*(?:c,\s*)?[a-z]\w*(?:\.\w+)?\s*\)/g)].some((m) => helpers.has(m[1]))
        if (forwards) {
          helpers.add(name)
          grew = true
        }
      }
    }
  }
  return helpers
})()
const PARAMS = unique([
  ...all(/\bc\.(?:Param|Query|DefaultQuery|GetQuery|QueryArray|GetQueryArray)\("([A-Za-z0-9_]+)"/g),
  ...all(/\bform:"([A-Za-z0-9_]+)/g),
  ...all(/\{"([A-Za-z0-9_]+)",\s*&\w+/g),
  ...sources.flatMap((src) =>
    [...src.matchAll(/\b(\w+)\(\s*(?:c,\s*)?((?:"[A-Za-z0-9_]+"\s*,?\s*)+)/g)]
      .filter((m) => PARAM_HELPERS.has(m[1]))
      .flatMap((m) => [...m[2].matchAll(/"([A-Za-z0-9_]+)"/g)].map((n) => n[1])),
  ),
])

// The list the backend writes from its registry (go test ./internal/app -run TestErrorCodesList -update).
const REGISTERED = fs
  .readFileSync(path.join(BACKEND_DIR, 'app/testdata/error_codes.txt'), 'utf8')
  .trim()
  .split('\n')
  .map((line) => line.split('\t')[0])

type Tree = { [key: string]: string | Tree }
const zhErrors = (zh as unknown as { errors: Tree }).errors
const enErrors = (en as unknown as { errors: Tree }).errors
const codeKeys = (tree: Tree) => Object.keys(tree).filter((k) => k !== 'field' && k !== 'param').sort()
const fieldKeys = (tree: Tree) => Object.keys(tree.field as Tree).sort()
const paramKeys = (tree: Tree) => Object.keys((tree.param ?? {}) as Tree).sort()

describe('error code locale keys', () => {
  it('finds the codes and the fields in the backend source (the scan itself is working)', () => {
    expect(DEFS.size).toBeGreaterThan(150)
    expect(CODES).toContain('EMPLOYEE_NOT_FOUND')
    expect(CODES).toContain('NOT_FOUND') // the shared 404
    // every code the backend's registry lists is found by the scan
    expect(REGISTERED.filter((c) => !DEFS.has(c))).toEqual([])
    expect(FIELDS).toEqual(expect.arrayContaining(['name', 'username', 'bill_to_name', 'start_time', 'estimated_end_date']))
    // fields only a value of the wrong JSON type can point at, found through the request structs the handlers bind
    expect(BOUND_FIELDS).toEqual(expect.arrayContaining(['leader_id', 'allocation_pct', 'hire_date', 'email', 'remark', 'shares', 'role_ids']))
    expect(unbound).toEqual([])
    // parameters read directly, reported by Param(...), and handed to the helpers that report them
    expect(PARAMS).toEqual(expect.arrayContaining(['id', 'page_size', 'move_to', 'cid', 'eid', 'company_id', 'workplace_id', 'cursor', 'attachment_id']))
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

  it('names path and query parameters in snake_case, like the fields', () => {
    expect(PARAMS.filter((p) => !/^[a-z0-9_]+$/.test(p))).toEqual([])
  })

  it('labels every parameter an error can point at (errors.param, else the field of the same name), and no other', () => {
    const fields = fieldKeys(zhErrors)
    const params = paramKeys(zhErrors)
    expect(PARAMS.filter((p) => !params.includes(p) && !fields.includes(p))).toEqual([])
    expect(params.filter((p) => !PARAMS.includes(p))).toEqual([])
    expect(params.filter((p) => fields.includes(p))).toEqual([]) // one label per name
    expect(paramKeys(enErrors)).toEqual(params)
  })
})
