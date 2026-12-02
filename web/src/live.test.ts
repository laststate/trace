import { parseIssueUpdate } from './live'

function assert(cond: unknown, msg: string) {
  if (!cond) throw new Error(`Assertion failed: ${msg}`)
}

const update = parseIssueUpdate('{"issue_id":"abc","action":"ack","user":"U1"}')
assert(update !== null, 'valid frame parses')
assert(update?.issueId === 'abc' && update?.action === 'ack', 'fields preserved')
assert(parseIssueUpdate('{not json') === null, 'malformed frame returns null')
assert(parseIssueUpdate('{"action":"ack"}') === null, 'frame without issue id returns null')

console.log('live.test.ts: issue update parsing OK')
