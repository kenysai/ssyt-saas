import { describe, expect, it } from 'vitest'
import en from '@/locales/en.json'
import zh from '@/locales/zh.json'
import { POOL_DEGREES } from './poolUtils'
import { RETENTION_OPTIONS } from './archiveUtils'

type Tree = { [key: string]: string | Tree }
const get = (tree: Tree, path: string) => path.split('.').reduce<string | Tree | undefined>((o, k) => (typeof o === 'object' ? o[k] : undefined), tree)
const zhRecruit = (zh as unknown as { recruit: Tree }).recruit
const enRecruit = (en as unknown as { recruit: Tree }).recruit
const flatten = (v: string | Tree | undefined): string[] => (typeof v === 'string' ? [v] : v ? Object.values(v).flatMap(flatten) : [])

describe('the wording of the talent pool and the historical resume library', () => {
  it('has both groups in both languages', () => {
    for (const group of ['pool', 'archiveLib']) {
      expect(flatten(get(zhRecruit, group)).length, `zh ${group}`).toBeGreaterThan(20)
      expect(flatten(get(enRecruit, group)).length, `en ${group}`).toBeGreaterThan(20)
    }
  })

  it('has the two menu entries in both languages', () => {
    for (const tree of [zh, en] as unknown as { nav: Record<string, string> }[]) {
      expect(tree.nav.hrPool).toBeTruthy()
      expect(tree.nav.hrArchive).toBeTruthy()
    }
  })

  it('writes no company\'s own word into the screens (the columns of a library are whatever its file had; the picks are generic)', () => {
    const own = ['江苏', '无锡', '博到', '天鹅座', '软件园', '蚂蚁', '面试评价', '面试结果']
    for (const group of ['pool', 'archiveLib']) {
      for (const s of flatten(get(zhRecruit, group))) for (const word of own) expect(s, `${group}: ${s}`).not.toContain(word)
    }
  })

  it('does not promise the recycle bin keeps a person for a number of days (it keeps them for good)', () => {
    const remove = [get(zhRecruit, 'pool.removeConfirm'), get(enRecruit, 'pool.removeConfirm')] as string[]
    for (const s of remove) expect(s).not.toMatch(/30|三十/)
  })

  it('labels every degree of the pool filter and every retention it offers, in both languages', () => {
    const keys: Record<string, string> = { 大专: 'college', 本科: 'bachelor', 硕士: 'master', 博士: 'doctor', 其他: 'other' }
    for (const d of POOL_DEGREES) {
      expect(get(zhRecruit, `pool.degree.${keys[d]}`), `zh ${d}`).toBe(d)
      expect(get(enRecruit, `pool.degree.${keys[d]}`), `en ${d}`).toBeTruthy()
    }
    for (const o of RETENTION_OPTIONS) {
      expect(get(zhRecruit, `archiveLib.retention.option.${o.key}`), `zh ${o.key}`).toBeTruthy()
      expect(get(enRecruit, `archiveLib.retention.option.${o.key}`), `en ${o.key}`).toBeTruthy()
    }
  })
})
