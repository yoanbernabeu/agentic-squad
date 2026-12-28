import { assert, test } from 'orca/testing'
import { crewOf, forgetServer, readLive, readRows, topicIn, type PsRow } from './live'

const known = new Set([12, 35])
const rows: PsRow[] = [
  { bot: 'spec', repo: 'spec', workspaceKind: 'folder-workspace', path: '/b/spec', agents: [{ orcaSessionId: 'run', state: 'working', stateStartedAt: 100, updatedAt: 150, taskTitle: null }] },
  { bot: 'spec', repo: 'shop', path: '/w/spec-12', branch: 'spec/issue-12', agents: [{ state: 'working', stateStartedAt: 120, updatedAt: 160, toolName: 'Bash', lastAssistantMessage: '**Reading** the\n[code](https://x.y/z)' }] },
  { bot: 'dev', repo: 'shop', agents: [{ state: 'done', updatedAt: 90, lastAssistantMessage: 'Pushed.' }] },
  { bot: 'someone-else', agents: [{ state: 'working', updatedAt: 1 }] }
]

test('counts a run and its worker as one job, on the topic they name', () => {
  const { jobs, last } = readRows(rows, known)
  assert.deepEqual(jobs, [{ bot: 'spec', topic: 12, since: 120, tool: 'Bash', at: { path: '/w/spec-12', chat: null } }])
  assert.deepEqual([last.spec?.text, last.dev?.text], ['Reading the code', 'Pushed.'])
})

test('finds a topic only among those of the board', () => {
  assert.equal(topicIn(['Review PR 99', 'spec #35'], known), 35)
  assert.equal(topicIn(['12 files, #7'], known), null)
})

test("takes only the squad's own prefix", () => {
  assert.equal(crewOf('shop-spec-review', 'shop'), 'spec-review')
  assert.equal(crewOf('spec', 'shop'), null)
})

const orca = (servers: Record<string, PsRow[] | Error>, calls: string[][] = []) => async (args: string[]) => {
  calls.push(args)
  if (args[0] === 'environment') return JSON.stringify({ result: { environments: Object.keys(servers).map((id) => ({ id, name: `${id} box` })) } })
  const got = servers[args[3]] ?? []
  if (got instanceof Error) throw got
  return JSON.stringify({ result: { worktrees: got } })
}

test('finds the server of the squad, then asks only that one', async () => {
  forgetServer()
  const calls: string[][] = []
  const run = orca({ far: new Error('timed out'), near: rows }, calls)
  const a = await readLive(run, 'acme/shop', known)
  assert.ok(a.state === 'ok' && a.server === 'near box')
  const first = calls.length
  await readLive(run, 'acme/shop', known)
  assert.equal(calls.length, first + 1)
})

test('says why there is nothing live, and never throws', async () => {
  forgetServer()
  assert.deepEqual(await readLive(orca({ far: new Error('timed out') }), 'acme/shop', known), { state: 'none', reason: 'far box: timed out' })
  const gone = await readLive(async () => Promise.reject(new Error('spawn orca ENOENT')), 'acme/shop', known)
  assert.ok(gone.state === 'none' && /not found/.test(gone.reason))
})
