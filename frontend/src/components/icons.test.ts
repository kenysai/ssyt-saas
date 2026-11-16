import { describe, expect, it } from 'vitest'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

// One word, one drawing, in one place.
//
// Icons are imported under a word that says what they mean (`DeleteOutlined as DeleteIcon`), which is what the
// screens read as: two files using the same word for two different glyphs is the same sentence drawn twice — the
// 「工作」 mark was a box in one place, a project in another and a clipboard in a third. Words may share a glyph (a
// clock is 待处理, 时钟 and 排期), a word may not split, and every import comes from `src/ui/icons.ts` so that the
// vocabulary is one file to read — and the one place a swap to drawn SVG would touch.

const VOCABULARY = 'src/ui/icons.ts'

function sourceFiles(dir: string): string[] {
  const out: string[] = []
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) out.push(...sourceFiles(path))
    else if (/\.tsx?$/.test(entry.name) && !/\.test\./.test(entry.name)) out.push(path)
  }
  return out
}

/** word → the glyphs `src/ui/icons.ts` points it at. */
function vocabulary(): Map<string, string[]> {
  const source = readFileSync(join(process.cwd(), VOCABULARY), 'utf8')
  const block = /export \{([\s\S]*?)\} from '@ant-design\/icons'/.exec(source)
  if (!block) throw new Error(`${VOCABULARY} no longer re-exports the icon package`)
  const words = new Map<string, string[]>()
  for (const raw of block[1].split(',')) {
    const entry = raw.trim()
    if (!entry) continue
    const [glyph, alias] = entry.split(/\s+as\s+/)
    const word = (alias ?? glyph).trim()
    words.set(word, [...(words.get(word) ?? []), glyph.trim()])
  }
  return words
}

describe('the icon vocabulary', () => {
  it('points every word at exactly one glyph', () => {
    const split = [...vocabulary()]
      .filter(([, glyphs]) => glyphs.length > 1)
      .map(([word, glyphs]) => `${word} → ${glyphs.join(' / ')}`)
    expect(split).toEqual([])
  })

  it('is the only place the icon package is imported', () => {
    const elsewhere = sourceFiles(join(process.cwd(), 'src'))
      .filter((file) => !file.endsWith(VOCABULARY))
      .filter((file) => /from '@ant-design\/icons'/.test(readFileSync(file, 'utf8')))
      .map((file) => file.replace(`${process.cwd()}/`, ''))
    expect(elsewhere).toEqual([])
  })
})
