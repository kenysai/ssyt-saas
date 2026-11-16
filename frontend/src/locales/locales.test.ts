import { describe, expect, it } from 'vitest'
import en from './en.json'
import zh from './zh.json'

type Tree = { [key: string]: string | Tree }

function flatten(tree: Tree, prefix = ''): Record<string, string> {
  return Object.entries(tree).reduce<Record<string, string>>(
    (all, [key, value]) => (typeof value === 'string' ? { ...all, [prefix + key]: value } : { ...all, ...flatten(value, `${prefix}${key}.`) }),
    {},
  )
}

// i18next reads a count through the plural forms: English needs `_one` and `_other` where Chinese keeps one string,
// so the two files are compared with those suffixes taken off.
const withoutPluralSuffix = (key: string) => key.replace(/_(zero|one|two|few|many|other)$/, '')

const placeholders = (text: string) => [...text.matchAll(/\{\{\s*([\w.]+)/g)].map((m) => m[1]).sort().join()

describe('the two locale files', () => {
  const zhKeys = flatten(zh as Tree)
  const enKeys = flatten(en as Tree)

  it('say the same thing in the same places, plural forms aside', () => {
    const keys = (file: Record<string, string>) => [...new Set(Object.keys(file).map(withoutPluralSuffix))].sort()
    expect(keys(zhKeys)).toEqual(keys(enKeys))
  })

  it('name their placeholders the same way, so neither can leave one behind', () => {
    const differing = Object.keys(zhKeys)
      .filter((key) => key in enKeys && placeholders(zhKeys[key]) !== placeholders(enKeys[key]))
      .map((key) => `${key}: zh "${placeholders(zhKeys[key])}" / en "${placeholders(enKeys[key])}"`)
    expect(differing).toEqual([])
  })
})
