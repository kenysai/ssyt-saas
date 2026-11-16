import { afterEach, describe, expect, it } from 'vitest'
import i18n from 'i18next'
import zh from '@/locales/zh.json'
import en from '@/locales/en.json'
import { listJoin } from './list'

// The English bundle is only in the app's own i18n instance; the test setup loads Chinese alone.
const addEnglish = () => i18n.addResourceBundle('en', 'translation', en, true, true)

afterEach(async () => {
  await i18n.changeLanguage('zh')
})

describe('listJoin', () => {
  it('joins a list of names the way the language joins one', () => {
    expect(listJoin(['张三', '李四', '王五'])).toBe('张三、李四、王五')
  })

  it('leaves a single item, and an empty list, alone', () => {
    expect(listJoin(['张三'])).toBe('张三')
    expect(listJoin([])).toBe('')
  })

  it('joins with the English separator when the UI is in English', async () => {
    addEnglish()
    await i18n.changeLanguage('en')
    expect(listJoin(['Zhang', 'Li'])).toBe('Zhang, Li')
  })

  it('has a separator in both languages', () => {
    expect(zh.common.label.listSeparator).toBe('、')
    expect(en.common.label.listSeparator).toBe(', ')
  })
})
