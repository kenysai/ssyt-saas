import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import en from '@/locales/en.json'
import zh from '@/locales/zh.json'
import { ATTENTION_FLAGS, CYCLE_SEGMENTS, FUNNEL_STAGES, SIGNAL_CODES } from './api'

type Tree = { [key: string]: string | Tree }

function leaves(tree: Tree, prefix = ''): string[] {
  return Object.entries(tree).flatMap(([k, v]) => {
    const p = prefix ? `${prefix}.${k}` : k
    return typeof v === 'string' ? [p.replace(/_(one|other)$/, '')] : leaves(v, p)
  })
}
const zhTree = (zh as unknown as { recruitReport: Tree }).recruitReport
const enTree = (en as unknown as { recruitReport: Tree }).recruitReport
const has = (tree: Tree, p: string) => p.split('.').reduce<string | Tree | undefined>((o, k) => (typeof o === 'object' ? o[k] : undefined), tree) !== undefined

// The codes the backend sends (stages, signals, attention flags, buckets, hiring-cycle stretches) are read from its Go
// source at test time: a code added there without a wording here, or a code the screens know that the server no
// longer sends, fails this test. Nothing to keep in step by hand.
const REPORT_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../backend/internal/modules/report')
const goConsts = (file: string, namePattern: string): string[] => {
  const src = fs.readFileSync(path.join(REPORT_DIR, file), 'utf8')
  return [...src.matchAll(new RegExp(`^\\s*${namePattern}\\w*\\s*=\\s*"([^"]+)"`, 'gm'))].map((m) => m[1])
}

const STAGES = goConsts('recruit_funnel.go', 'Stage')
const SIGNALS = goConsts('recruit_signals.go', 'Signal(?!Min|Alpha|Baseline)')
const FLAGS = goConsts('recruit_rules.go', 'Flag(?!Weights)')
const SALARY = goConsts('recruit_stats.go', 'Salary')
const EXPERIENCE = goConsts('recruit_stats.go', 'Exp')
const SEGMENTS = goConsts('recruit_model.go', 'Seg')

describe('recruit report locale keys', () => {
  it('has the same keys in Chinese and English', () => {
    const z = new Set(leaves(zhTree))
    const e = new Set(leaves(enTree))
    expect([...z].filter((k) => !e.has(k))).toEqual([])
    expect([...e].filter((k) => !z.has(k))).toEqual([])
  })

  it('finds the codes in the backend source (the scan itself is working)', () => {
    expect(STAGES).toEqual(['intake', 'interview', 'offer', 'onboarded'])
    expect(SIGNALS).toContain('INTERVIEW_PASS_LOW')
    expect(FLAGS).toContain('ONBOARD_OVERDUE')
    expect(SALARY).toContain('gte35')
    expect(EXPERIENCE).toContain('8_plus')
    expect(SEGMENTS).toContain('accept_to_onboard')
  })

  it('knows exactly the codes the server sends', () => {
    expect([...FUNNEL_STAGES].sort()).toEqual([...STAGES].sort())
    expect([...SIGNAL_CODES].sort()).toEqual([...SIGNALS].sort())
    expect([...ATTENTION_FLAGS].sort()).toEqual([...FLAGS].sort())
    expect([...CYCLE_SEGMENTS].sort()).toEqual([...SEGMENTS].sort())
  })

  it('words every code the server sends, in both languages', () => {
    const words: [string, string[]][] = [
      ['stage', STAGES],
      ['signal', SIGNALS],
      ['attention', FLAGS],
      ['label.salary_', SALARY],
      ['label.exp_', EXPERIENCE],
      ['label.segment_', SEGMENTS],
    ]
    for (const [prefix, codes] of words) {
      for (const code of codes) {
        const key = prefix.endsWith('_') ? `${prefix}${code}` : `${prefix}.${code}`
        expect(has(zhTree, key), `zh ${key}`).toBe(true)
        expect(has(enTree, key), `en ${key}`).toBe(true)
      }
    }
    // a stage after the first also says what the people lost on the way to it were
    for (const stage of STAGES.slice(1)) expect(has(zhTree, `funnel.lossLabel_${stage}`), `loss label ${stage}`).toBe(true)
  })

  it('names the seven days of a week and the two periods of an insight', () => {
    for (let i = 0; i < 7; i++) expect(has(zhTree, `label.weekday_${i}`)).toBe(true)
    for (const p of ['weekly', 'monthly']) {
      expect(has(zhTree, `insight.period_${p}`)).toBe(true)
      expect(has(zhTree, `insight.span_${p}`)).toBe(true)
    }
  })

  it('words the failures of the insight stream, which arrive as codes', () => {
    const errors = (zh as unknown as { errors: Record<string, string> }).errors
    const enErrors = (en as unknown as { errors: Record<string, string> }).errors
    for (const code of ['REPORT_RECRUIT_INSIGHT_AI_FAILED', 'REPORT_RECRUIT_INSIGHT_AI_EMPTY', 'REPORT_RECRUIT_INSIGHT_COOLDOWN', 'REPORT_RECRUIT_INSIGHT_BUSY', 'REPORT_RECRUIT_INSIGHT_SAVE_FAILED', 'REPORT_RECRUIT_INSIGHT_SCOPE']) {
      expect(errors[code], `zh ${code}`).toBeTruthy()
      expect(enErrors[code], `en ${code}`).toBeTruthy()
    }
  })
})

// Every wording the screens of this module ask for must exist: a key that is misspelt in a component shows as the raw
// key on screen, and nothing else would notice. The keys written out in the source files (t('a.b.c') and the fixed
// start of t(`a.b.${x}`)) are read from the files themselves.
describe('the wording the report screens ask for', () => {
  const MODULE_DIR = path.dirname(fileURLToPath(import.meta.url))
  const files = (dir: string): string[] =>
    fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
      const full = path.join(dir, e.name)
      if (e.isDirectory()) return files(full)
      return /\.tsx?$/.test(e.name) && !/\.test\.tsx?$/.test(e.name) ? [full] : []
    })
  const sources = files(MODULE_DIR).map((f) => fs.readFileSync(f, 'utf8'))
  const exact = new Set<string>()
  const prefixes = new Set<string>()
  for (const src of sources) {
    for (const m of src.matchAll(/\bt\(\s*'([a-zA-Z][\w]*(?:\.[\w]+)+)'/g)) exact.add(m[1])
    for (const m of src.matchAll(/\bt\(\s*`([a-zA-Z][\w]*(?:\.[\w]*)+)\$\{/g)) prefixes.add(m[1])
  }
  const root = (tree: unknown) => tree as Tree
  const leafKeys = (tree: unknown) => leaves(root(tree))

  it('finds the keys in the source (the scan itself is working)', () => {
    expect(exact.size).toBeGreaterThan(100)
    expect(exact.has('recruitReport.insight.title')).toBe(true)
    expect(prefixes.has('recruitReport.stage.')).toBe(true)
  })

  it('has every key written out in a component, in Chinese and in English', () => {
    const zhKeys = new Set(leafKeys(zh))
    const enKeys = new Set(leafKeys(en))
    const missing = (keys: Set<string>) => [...exact].filter((k) => !keys.has(k) && ![...keys].some((x) => x.startsWith(`${k}_`)))
    expect(missing(zhKeys), 'zh').toEqual([])
    expect(missing(enKeys), 'en').toEqual([])
  })

  it('has wording under the fixed start of every key that is put together from a code', () => {
    const zhKeys = leafKeys(zh)
    const enKeys = leafKeys(en)
    for (const prefix of prefixes) {
      expect(zhKeys.some((k) => k.startsWith(prefix)), `zh ${prefix}`).toBe(true)
      expect(enKeys.some((k) => k.startsWith(prefix)), `en ${prefix}`).toBe(true)
    }
  })
})

