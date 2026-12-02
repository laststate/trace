// Run with: npx tsx src/lib/telemetry.test.ts
import { scrubContext, buildHint } from './telemetry'

function assert(cond: unknown, msg: string) {
  if (!cond) throw new Error(`Assertion failed: ${msg}`)
}

function assertEq<T>(actual: T, expected: T, msg: string) {
  if (actual !== expected) throw new Error(`Assertion failed: ${msg} (expected ${expected}, got ${actual})`)
}

// 1. Sensitive keys are removed at the top level.
const top = scrubContext({
  view: 'issues',
  device_id: 'dev-abc',
  fingerprint: 'fp-123',
  firmware_version: '1.2.3',
  authorization: 'Bearer secret',
  token: 'secret',
})
assertEq(top.view, 'issues', 'keeps benign context')
assert(!('device_id' in top), 'removes device_id')
assert(!('fingerprint' in top), 'removes fingerprint')
assert(!('firmware_version' in top), 'removes firmware_version')
assert(!('authorization' in top), 'removes authorization')
assert(!('token' in top), 'removes token')

// 2. Sensitive keys are removed in nested objects.
const nested = scrubContext({ scope: { page: '/issues', device_id: 'dev-abc', tags: { token: 'x', env: 'prod' } } })
const scope = nested.scope as Record<string, any>
assertEq(scope.page, '/issues', 'keeps nested benign value')
assert(!('device_id' in scope), 'removes nested device_id')
assertEq((scope.tags as Record<string, unknown>).env, 'prod', 'keeps deeply nested benign value')
assert(!('token' in (scope.tags as Record<string, unknown>)), 'removes deeply nested token')

// 3. URLs lose query strings and fragments.
const urls = scrubContext({ url: 'https://trace.example/issues?token=abc#frag', path: '/issues' })
assertEq(urls.url, 'https://trace.example/issues', 'strips URL query and fragment')
assertEq(urls.path, '/issues', 'keeps plain path')

// 4. Arrays are scrubbed element-wise.
const arr = scrubContext({ items: [{ device_id: 'x', ok: 1 }] }) as { items: Record<string, unknown>[] }
assert(!('device_id' in arr.items[0]), 'removes sensitive key in array element')
assertEq(arr.items[0].ok, 1, 'keeps benign key in array element')

// 5. Input is not mutated.
const original = { device_id: 'keep-me', view: 'overview' }
scrubContext(original)
assertEq(original.device_id, 'keep-me', 'does not mutate input')

// 6. The Sentry hint carries only scrubbed context.
const hint = buildHint({ view: 'issues', device_id: 'dev-abc' })
assertEq((hint as any).contexts.trace.view, 'issues', 'hint keeps benign context')
assert(!('device_id' in (hint as any).contexts.trace), 'hint scrubs device context')

console.log('telemetry.test.ts: 6 checks passed')
