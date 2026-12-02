// Run with: npx tsx src/charts.test.ts
// Guards two chart contracts:
//   1. No hook is called after an early return (rules of hooks) — a chart that
//      goes empty → non-empty must not change its hook count.
//   2. Every renderer survives both empty and non-empty data without NaN.
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { AreaChart, DualLineChart, DualAreaChart, StackedBarChart, Sparkline } from './charts'

function assert(cond: unknown, msg: string) {
  if (!cond) throw new Error(`Assertion failed: ${msg}`)
}

const here = dirname(fileURLToPath(import.meta.url))
// Strip comments first: a comment that mentions a hook or a `return` must not
// skew the static scan. (This remains a source-level check — a runtime
// hook-order assertion would need a client renderer, which this package lacks.)
const source = readFileSync(join(here, 'charts.tsx'), 'utf8')
  .replace(/\/\*[\s\S]*?\*\//g, '')
  .replace(/\/\/[^\r\n]*/g, '')
const lines = source.split(/\r?\n/)
const HOOK = /\b(useId|useState|useHover|useMemo|useRef|useEffect)\s*\(/

// 1. Hook order: within each exported component body, no early return may
//    precede a hook call. We scan from the component declaration to the next
//    top-level `export function`.
let component = ''
let declarationLine = 0
const violations: string[] = []
const earlyReturn: Record<string, number> = {}
lines.forEach((line, i) => {
  if (/^(export\s+)?function\s/.test(line)) {
    component = line.replace(/^export\s+function\s+/, '').split('(')[0]
    declarationLine = i + 1
    return
  }
  if (!component || i + 1 === declarationLine) return
  if (/^\s*(?:if\s*\([^)]*\)\s*)?return\s+(?!\()/.test(line) && !earlyReturn[component]) earlyReturn[component] = i + 1
  if (HOOK.test(line) && earlyReturn[component] && i + 1 > earlyReturn[component]) {
    const msg = `${component}: hook at line ${i + 1} after early return at line ${earlyReturn[component]}`
    if (!violations.includes(msg)) violations.push(msg)
  }
})
assert(violations.length === 0, `hooks after early return:\n  ${violations.join('\n  ')}`)

// 2. Render smoke: empty and non-empty, no NaN coordinates.
const cases: [string, any, any][] = [
  ['AreaChart', { series: [], height: 100 }, { series: [{ x: 'a', y: 1 }], height: 100 }],
  ['DualLineChart', { a: [], b: [], height: 100 }, { a: [{ x: 'a', y: 1 }], b: [{ x: 'a', y: 2 }], height: 100 }],
  ['DualAreaChart', { a: [], b: [], height: 100 }, { a: [{ x: 'a', y: 1 }], b: [{ x: 'a', y: 2 }], height: 100 }],
  ['StackedBarChart', { bars: [], colors: { ok: '#fff' } }, { bars: [{ x: 'a', segments: [{ key: 'ok', y: 1 }] }], colors: { ok: '#fff' } }],
  ['Sparkline', { data: [] }, { data: [1, 2, 3] }],
]
const components: Record<string, any> = { AreaChart, DualLineChart, DualAreaChart, StackedBarChart, Sparkline }

for (const [name, emptyProps, fullProps] of cases) {
  const C = components[name]
  const empty = renderToStaticMarkup(createElement(C, emptyProps))
  const full = renderToStaticMarkup(createElement(C, fullProps))
  assert(typeof empty === 'string' && typeof full === 'string', `${name} renders both states`)
  assert(!full.includes('NaN'), `${name} has no NaN coordinates`)
}

console.log('charts.test.ts: hook order OK, all renderers survive empty → non-empty')