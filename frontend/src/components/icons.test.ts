import { describe, expect, it } from 'vitest'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

// One word, one glyph.
//
// Icons are imported under a word that says what they mean (`DeleteOutlined as DeleteIcon`), which is what the
// screens read as: two files using the same word for two different glyphs is the same sentence drawn twice — the
// 「工作」 mark was a box in one place, a project in another and a clipboard in a third, and 「待处理」 was a clock or
// an hourglass depending on who wrote the file. Words may share a glyph (a clock is 待处理, 时钟 and 排期), but a
// word may not split. This walks the source and says so; fix the word or give the other meaning its own.

function sourceFiles(dir: string): string[] {
  const out: string[] = []
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) out.push(...sourceFiles(path))
    else if (/\.tsx?$/.test(entry.name) && !/\.test\./.test(entry.name)) out.push(path)
  }
  return out
}

const IMPORT = /import\s*\{([^}]*)\}\s*from\s*'@ant-design\/icons'/gs

/** word (the alias as written in the code) → the glyphs it has been pointed at, with where. */
function vocabulary(): Map<string, Map<string, string[]>> {
  const words = new Map<string, Map<string, string[]>>()
  for (const file of sourceFiles(join(process.cwd(), 'src'))) {
    const source = readFileSync(file, 'utf8')
    for (const [, names] of source.matchAll(IMPORT)) {
      for (const raw of names.split(',')) {
        const entry = raw.trim()
        if (!entry) continue
        const [icon, alias] = entry.split(/\s+as\s+/)
        const word = (alias ?? icon).trim()
        const glyphs = words.get(word) ?? new Map<string, string[]>()
        const files = glyphs.get(icon.trim()) ?? []
        if (!files.includes(file)) files.push(file)
        glyphs.set(icon.trim(), files)
        words.set(word, glyphs)
      }
    }
  }
  return words
}

describe('the icon vocabulary', () => {
  it('points every word at one glyph', () => {
    const split = [...vocabulary()]
      .filter(([, glyphs]) => glyphs.size > 1)
      .map(([word, glyphs]) => `${word} → ${[...glyphs].map(([icon, files]) => `${icon} (${files.map((f) => f.replace(process.cwd() + '/', '')).join(', ')})`).join(' / ')}`)
    expect(split).toEqual([])
  })
})
