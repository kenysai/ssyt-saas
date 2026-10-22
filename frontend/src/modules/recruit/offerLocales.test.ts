import { describe, expect, it } from 'vitest'
import en from '@/locales/en.json'
import zh from '@/locales/zh.json'
import { OFFER_DECLINE_REASONS, OFFER_REASON_KEYS, OFFER_REJECT_REASONS, OFFER_STATUSES, OFFER_STATUS_KEYS } from './api'

type Tree = { [key: string]: string | Tree }
const get = (tree: Tree, path: string) => path.split('.').reduce<string | Tree | undefined>((o, k) => (typeof o === 'object' ? o[k] : undefined), tree)
const zhRecruit = (zh as unknown as { recruit: Tree }).recruit
const enRecruit = (en as unknown as { recruit: Tree }).recruit

const flatten = (v: string | Tree | undefined): string[] => (typeof v === 'string' ? [v] : v ? Object.values(v).flatMap(flatten) : [])

describe('the offer wording', () => {
  it('keeps the Chinese of each offer status identical to what the server stores', () => {
    for (const s of OFFER_STATUSES) expect(get(zhRecruit.status as Tree, OFFER_STATUS_KEYS[s]), s).toBe(s)
    for (const s of OFFER_STATUSES) expect(get(enRecruit.status as Tree, OFFER_STATUS_KEYS[s]), s).toBeTruthy()
  })

  it('labels every refusal reason HR and the candidate can pick, in both languages', () => {
    for (const r of [...OFFER_REJECT_REASONS, ...OFFER_DECLINE_REASONS]) {
      expect(OFFER_REASON_KEYS[r], r).toBeTruthy()
      expect(get(zhRecruit.label as Tree, OFFER_REASON_KEYS[r]), `zh ${r}`).toBe(r)
      expect(get(enRecruit.label as Tree, OFFER_REASON_KEYS[r]), `en ${r}`).toBeTruthy()
    }
  })

  it('writes no company\'s own sentence into the letter, the copied texts or the form (those come from the company\'s configuration)', () => {
    const own = ['江苏', '无锡', '博到', '天鹅座', '软件园', '基本工资40%', '带薪年假、弹性工作', '9:00-9:30']
    const label = zhRecruit.label as Tree
    for (const group of ['letter', 'offerCopy', 'offer', 'offerLink']) {
      for (const s of flatten(label[group])) for (const word of own) expect(s, `${group}: ${s}`).not.toContain(word)
    }
  })

  it('has every letter sentence in English as a reference too', () => {
    const letter = (zhRecruit.label as Tree).letter as Tree
    for (const k of Object.keys(letter)) expect(get(enRecruit.label as Tree, `letter.${k}`), k).toBeTruthy()
  })
})
