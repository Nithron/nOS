#!/usr/bin/env node
// Every form field and icon-only button in src/ has a name a screen reader
// can say (pre-v1 #103: 30 fields had none; #104: buttons with only an icon). A field passes with aria-label or aria-labelledby, an id that
// a label's htmlFor names, or an enclosing <label>. Hidden inputs, the shared
// components in src/components/ui and tests are skipped; a Radix <Select>
// root passes (its <SelectTrigger> is checked).
import { readFileSync, readdirSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

const WEB = join(fileURLToPath(import.meta.url), '..', '..')
const SRC = join(WEB, 'src')

function files(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = join(dir, e.name)
    if (e.isDirectory()) return e.name === '__tests__' || p.endsWith(join('components', 'ui')) ? [] : files(p)
    return e.name.endsWith('.tsx') && !e.name.includes('.test.') ? [p] : []
  })
}

const bad = []
for (const f of files(SRC)) {
  const s = readFileSync(f, 'utf8')
  const fors = new Set([...s.matchAll(/htmlFor=\{?["'`]([^"'`}]+)/g)].map((m) => m[1]))
  for (const m of s.matchAll(/<(input|select|textarea|Input|Textarea|SelectTrigger)\b/g)) {
    let j = m.index, depth = 0
    for (; j < s.length; j++) {
      const c = s[j]
      if (c === '{') depth++
      else if (c === '}') depth--
      else if (c === '>' && depth === 0) break
    }
    const tag = s.slice(m.index, j)
    if (/type=["']hidden/.test(tag) || /aria-label(ledby)?=/.test(tag)) continue
    const id = tag.match(/\bid=\{?["'`]([^"'`}]+)/)
    if (id && fors.has(id[1])) continue
    const before = s.slice(Math.max(0, m.index - 1500), m.index)
    if (before.lastIndexOf('<label') > before.lastIndexOf('</label>')) continue
    bad.push(`${relative(WEB, f)}:${s.slice(0, m.index).split('\n').length}: <${m[1]}> has no label`)
  }
}
// A button whose only content is an icon needs a name too (pre-v1 #104).
for (const f of files(SRC)) {
  const s = readFileSync(f, 'utf8')
  for (const m of s.matchAll(/<(button|Button)\b/g)) {
    let j = m.index, depth = 0
    for (; j < s.length; j++) {
      const c = s[j]
      if (c === '{') depth++
      else if (c === '}') depth--
      else if (c === '>' && depth === 0) break
    }
    const tag = s.slice(m.index, j)
    if (tag.endsWith('/') || /aria-label(ledby)?=|title=/.test(tag)) continue
    const close = s.indexOf(`</${m[1]}>`, j)
    const inner = s.slice(j + 1, close).trim()
    // Only an icon element: <SomethingIcon ... /> and nothing else.
    if (/^<[A-Z]\w*Icon\b[^>]*\/>$/.test(inner)) {
      bad.push(`${relative(WEB, f)}:${s.slice(0, m.index).split('\n').length}: an icon-only <${m[1]}> has no name`)
    }
  }
}

for (const b of bad) console.error(b)
if (bad.length) {
  console.error(`${bad.length} fields or buttons without a name: add a <label htmlFor>, wrap them in a <label>, or give them aria-label`)
  process.exit(1)
}
console.log('labels: every form field and icon-only button has a name')
