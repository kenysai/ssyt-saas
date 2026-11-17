#!/usr/bin/env node
// Regenerates doc/icon-inventory.md: which icon words each module uses, and which glyph every word means.
//
//   node scripts/icon-inventory.mjs > ../doc/icon-inventory.md
//
// Run it after touching an icon. The rule it documents — one word, one glyph — is held by
// src/components/icons.test.ts, which fails on a word that has been pointed at two drawings.
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'

const ROOT = new URL('..', import.meta.url).pathname
const SRC = join(ROOT, 'src')
// The vocabulary itself (word → drawing), and the call sites that take a word from it. Icons are imported from
// `@/ui/icons`; only that one file names the library.
const VOCABULARY = join(SRC, 'ui', 'icons.ts')
const IMPORT = /import\s*\{([^}]*)\}\s*from\s*'@\/ui\/icons'/gs

function vocabulary() {
  const source = readFileSync(VOCABULARY, 'utf8')
  const block = /export \{([\s\S]*?)\} from '@ant-design\/icons'/.exec(source)
  const words = new Map()
  for (const raw of block[1].split(',')) {
    const entry = raw.trim()
    if (!entry) continue
    const [glyph, alias] = entry.split(/\s+as\s+/)
    words.set((alias ?? glyph).trim(), glyph.trim())
  }
  return words
}

function sourceFiles(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) return sourceFiles(path)
    return /\.tsx?$/.test(entry.name) && !/\.test\./.test(entry.name) ? [path] : []
  })
}

function moduleOf(file) {
  const path = relative(SRC, file)
  const module = /^modules\/([^/]+)\//.exec(path)
  if (module) return `modules/${module[1]}`
  for (const dir of ['components', 'pages', 'layouts', 'theme', 'ui', 'app']) {
    if (path.startsWith(`${dir}/`)) return `src/${dir}`
  }
  return path.split('/').slice(0, -1).join('/')
}

const VOCABULARY_WORDS = vocabulary()
const byModule = new Map() // module -> word -> references
const glyphsOf = new Map() // word -> glyphs it means
for (const file of sourceFiles(SRC)) {
  const source = readFileSync(file, 'utf8')
  const module = moduleOf(file)
  const words = byModule.get(module) ?? new Map()
  for (const [, names] of source.matchAll(IMPORT)) {
    for (const raw of names.split(',')) {
      const entry = raw.trim()
      if (!entry) continue
      const word = entry
      // `ICON_SIZE` / `ICON_DISPLAY` come from the same file but are not words for a drawing.
      if (!VOCABULARY_WORDS.has(word)) continue
      const references = (source.match(new RegExp(`\\b${word}\\b`, 'g')) ?? []).length - 1
      words.set(word, (words.get(word) ?? 0) + references)
      const glyphs = glyphsOf.get(word) ?? new Set()
      const known = VOCABULARY_WORDS.get(word)
      if (known) glyphs.add(known)
      glyphsOf.set(word, glyphs)
    }
  }
  byModule.set(module, words)
}

const order = [...byModule.keys()].sort((a, b) => sum(b) - sum(a) || a.localeCompare(b))
function sum(module) {
  return [...byModule.get(module).values()].reduce((all, n) => all + n, 0)
}

const lines = [
  '# 图标清单（按模块）',
  '',
  '由 `frontend/scripts/icon-inventory.mjs` 从 `frontend/src` 的 `@ant-design/icons` 用法生成：**改完图标请重跑它**，不要手改本文件。',
  '',
  `- 不同的**词**（import 时的别名，也就是代码里写的那个名字）：**${glyphsOf.size}**`,
  `- 不同的**图形**：**${new Set([...VOCABULARY_WORDS.values()]).size}**`,
  `- 引用次数合计：**${order.reduce((all, module) => all + sum(module), 0)}**`,
  '- 规则：**一个词只能指一个图形**（反过来可以，一个图形可以被多个词用，例如钟表 = 待处理 / 时钟 / 排期）。',
  '  由 `frontend/src/components/icons.test.ts` 把关，词分叉时它会报出两个图形与涉及的文件。',
  '',
  '```bash',
  'cd frontend && node scripts/icon-inventory.mjs > ../doc/icon-inventory.md',
  '```',
  '',
  '## 总览',
  '',
  '| 模块 | 词 | 引用 |',
  '|---|---|---|',
  ...order.map((module) => `| \`${module}\` | ${byModule.get(module).size} | ${sum(module)} |`),
  '',
]
for (const module of order) {
  lines.push(`## ${module}`, '')
  const words = [...byModule.get(module)].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
  for (const [word, references] of words) {
    lines.push(`- \`${word}\`${references === 1 ? '' : ` ×${references}`} — ${[...glyphsOf.get(word)].join(' / ')}`)
  }
  lines.push('')
}
process.stdout.write(`${lines.join('\n')}\n`)
