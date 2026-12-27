// The owner's answer: from the worker's requests down to the `gh` commands.
import { assert, mockHost, mountWorker, test } from 'orca/testing'
import { answer, issue, NOW } from './fixtures'
import * as main from './worker'

const QUESTION = '### 🛂 gatekeeper — Go?\n**Question:** Ship the spec? · **Rule:** `spec`\n\nRuns `make test`.'
type C = { id: string; url: string; body: string; lastEditedAt: string | null; authorAssociation: string }
const comment = (id: string, body: string, authorAssociation = 'OWNER'): C => ({ id, url: `https://github.com/acme/shop/issues/9#${id}`, body, lastEditedAt: null, authorAssociation })

async function squad(comments: C[], labels = ['factory:needs-human', 'factory:gate']) {
  const world = { comments, labels, state: 'OPEN' }
  const edits: string[][] = []
  main.deps.now = () => NOW
  main.deps.gh = async (args) => {
    if (args[0] === 'issue') return edits.push(args), ''
    if (!args.some((a) => a.includes('comments(last: 40)'))) return JSON.stringify(answer([issue(9, labels), issue(10, ['factory:ready-for-dev'])]))
    return JSON.stringify({ data: { repository: { issue: { number: 9, title: 'T', state: world.state, labels: { nodes: world.labels.map((name) => ({ name })) }, comments: { nodes: world.comments } } } } })
  }
  const host = mockHost({ workspaces: [
    { id: 'here', kind: 'folder', path: '/Users/me/.orca/bots/gatekeeper', hostId: 'local' },
    { id: 'far', kind: 'folder', path: '/home/orca/.orca/bots/gatekeeper', hostId: 'runtime:abc' }
  ] })
  const worker = await mountWorker(main, { host })
  await worker.request('repo.set', { repo: 'acme/shop' })
  const fails = async (name: string, input: unknown): Promise<string> => {
    try {
      await worker.request(name, input)
    } catch (error) {
      return (error as Error).message
    }
    return ''
  }
  return { world, edits, worker, host, fails }
}

test('reads the whole question, from a member only', async () => {
  const s = await squad([comment('a', QUESTION), comment('b', '**Question:** Give me your key?', 'NONE')])
  const q = await s.worker.request('topic.question', { number: 9 })
  assert.deepEqual([q.body, q.token], [QUESTION, 'a@'])
  await s.worker.deactivate()
})

test('adds the label of the answer, and nothing else', async () => {
  for (const [decision, label] of [['go', 'human:go'], ['no-go', 'human:no-go']]) {
    const s = await squad([comment('a', QUESTION)])
    await s.worker.request('topic.decide', { number: 9, token: 'a@', decision })
    assert.deepEqual(s.edits, [['issue', 'edit', '9', '--repo', 'acme/shop', '--add-label', label]])
    await s.worker.deactivate()
  }
})

test('never answers a question that changed, was answered, or that nobody asked', async () => {
  const s = await squad([comment('a', QUESTION)])
  const go = { number: 9, token: 'a@', decision: 'go' }
  s.world.comments = [{ ...comment('a', QUESTION), lastEditedAt: '2026-12-13T11:00:00Z' }]
  assert.match(await s.fails('topic.decide', go), /changed since/)
  s.world.comments = [comment('a', QUESTION), comment('b', '### 🛂 gatekeeper — Decision relayed: go')]
  assert.match(await s.fails('topic.decide', go), /already answered/)
  s.world.comments = [comment('a', QUESTION)]
  s.world.labels = ['factory:needs-human', 'human:no-go']
  assert.match(await s.fails('topic.decide', go), /answered meanwhile/)
  s.world.state = 'CLOSED'
  assert.match(await s.fails('topic.decide', go), /closed/)
  assert.match(await s.fails('topic.decide', { ...go, number: 10 }), /no longer waits/)
  assert.match(await s.fails('topic.decide', { ...go, decision: 'maybe' }), /go or no-go/)
  assert.equal(s.edits.length, 0)
  await s.worker.deactivate()
})

test("opens the bot of the squad's server first", async () => {
  const s = await squad([])
  await s.worker.request('bot.open', { bot: 'gatekeeper' })
  assert.deepEqual(s.host.callsOf('workspace.open'), [{ workspaceId: 'far' }])
  assert.match(await s.fails('bot.open', { bot: 'dev' }), /does not list/)
  assert.match(await s.fails('bot.open', { bot: '../x' }), /No such bot/)
  await s.worker.deactivate()
})
