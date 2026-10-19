import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import en from '@/locales/en.json'
import zh from '@/locales/zh.json'
import { AUDIT_CATEGORIES, AUDIT_OUTCOMES } from './api'
import routeActions from './route-actions.json'
import { AUDIT_ACTIONS, AUDIT_RESOURCES, keyPart } from './utils'

type Tree = { [key: string]: string | Tree }

function leaves(tree: Tree, prefix = ''): string[] {
  return Object.entries(tree).flatMap(([k, v]) => (typeof v === 'string' ? [prefix ? `${prefix}.${k}` : k] : leaves(v, prefix ? `${prefix}.${k}` : k)))
}
const get = (tree: Tree, p: string) => p.split('.').reduce<string | Tree | undefined>((o, k) => (typeof o === 'object' ? o[k] : undefined), tree)

const zhAudit = (zh as unknown as { audit: Tree }).audit
const enAudit = (en as unknown as { audit: Tree }).audit

describe('audit wording', () => {
  it('has the same keys in Chinese and English', () => {
    expect(leaves(enAudit).sort()).toEqual(leaves(zhAudit).sort())
  })

  it('has a wording in both languages for every category, outcome, action and resource the viewer offers', () => {
    for (const tree of [zhAudit, enAudit]) {
      for (const c of AUDIT_CATEGORIES) expect(get(tree, `category.${c}`), `category ${c}`).toBeTruthy()
      for (const o of AUDIT_OUTCOMES) expect(get(tree, `outcome.${o}`), `outcome ${o}`).toBeTruthy()
      for (const a of AUDIT_ACTIONS) expect(get(tree, `action.${keyPart(a)}`), `action ${a}`).toBeTruthy()
      for (const r of AUDIT_RESOURCES) expect(get(tree, `resource.${keyPart(r)}`), `resource ${r}`).toBeTruthy()
    }
  })

  it('names the settings entry and the permission group of the role editor', () => {
    for (const l of [zh, en] as unknown as { settings: { nav: Tree }; role: { resource: Tree } }[]) {
      expect(l.settings.nav.audit).toBeTruthy()
      expect(l.role.resource.audit).toBeTruthy()
    }
  })
})

// What the server can record is read from its Go source at test time, so a category, outcome or action added there
// without a wording here fails this test (nothing to keep in step by hand).
const AUDIT_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../backend/internal/pkg/audit')
const AUTH_DIR = path.resolve(AUDIT_DIR, '../../modules/auth')
const goSources = (dir: string) => fs.readdirSync(dir).filter((f) => f.endsWith('.go') && !f.endsWith('_test.go')).map((f) => fs.readFileSync(path.join(dir, f), 'utf8'))

describe('audit wording against the backend source', () => {
  it('covers every category and outcome constant', () => {
    const src = fs.readFileSync(path.join(AUDIT_DIR, 'event.go'), 'utf8')
    const cats = [...src.matchAll(/Category\w+\s*=\s*"(\w+)"/g)].map((m) => m[1])
    const outs = [...src.matchAll(/Outcome\w+\s*=\s*"(\w+)"/g)].map((m) => m[1])
    expect(cats.length).toBeGreaterThan(0)
    expect(outs.length).toBeGreaterThan(0)
    expect([...cats].sort()).toEqual([...AUDIT_CATEGORIES].sort())
    expect([...outs].sort()).toEqual([...AUDIT_OUTCOMES].sort())
  })

  it('covers every action the overrides name and every authentication trail event', () => {
    const named = new Set<string>()
    for (const src of goSources(AUDIT_DIR)) {
      for (const m of src.matchAll(/(?:Action|FailAction):\s*"([a-z_.]+)"/g)) named.add(m[1])
      for (const m of src.matchAll(/Action:\s*"([a-z_.]+)"/g)) named.add(m[1])
    }
    for (const src of goSources(AUTH_DIR)) {
      for (const m of src.matchAll(/writeAudit\([^"\n]*"([a-z_.]+)"/g)) named.add(m[1])
    }
    expect(named.size).toBeGreaterThan(10)
    const offered = new Set<string>(AUDIT_ACTIONS)
    expect([...named].filter((a) => !offered.has(a))).toEqual([])
  })

  // route-actions.json is generated from the real routes by the backend test TestAuditRouteActionsListIsCurrent:
  // every action the server derives from a route (POST /x/reorder is "reorder") is offered and worded.
  it('covers every action the server derives from its routes', () => {
    expect(routeActions.length).toBeGreaterThan(20)
    const offered = new Set<string>(AUDIT_ACTIONS)
    expect(routeActions.filter((a) => !offered.has(a))).toEqual([])
  })
})
