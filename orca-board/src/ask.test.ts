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
    { id: 'far', kind: 'folder', path: '/home/orca/.orca/bots/gatekeeper', hostId: 'runtime:abc' },
    { id: 'work', kind: 'worktree', path: '/w/dev-10', hostId: 'runtime:abc' }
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

test('goes to the agent at work, to the question, or to the home of the bot', async () => {
  const s = await squad([])
  const items = [
    { title: 'Other', question: { text: 'And #7?' }, chat: { id: 'wrong' } },
    { title: 'Export', question: { text: 'Ship #9?' }, chat: { id: 'asks' } }
  ]
  const ran: string[][] = []
  main.deps.orca = async (args) => {
    ran.push(args)
    const result =
      args[0] === 'environment' ? { environments: [{ id: 'far', name: 'far' }] }
      : args[1] === 'item' ? { items }
      : args[0] === 'worktree' ? { worktrees: [
          { bot: 'gatekeeper', repo: 'Bots', workspaceKind: 'folder-workspace', path: '/home/orca/.orca/bots/gatekeeper', agents: [{ state: 'working', orcaSessionId: 'run', updatedAt: 1 }] },
          { bot: 'dev', repo: 'shop', path: '/w/dev-10', branch: 'dev-10', agents: [{ state: 'working', updatedAt: 1 }] }
        ] } : {}
    return JSON.stringify({ result })
  }
  const opened = () => s.host.callsOf('workspace.open').at(-1).workspaceId
  await s.worker.request('live.get', {})
  assert.deepEqual([await s.worker.request('bot.open', { bot: 'dev', topic: 10 }), opened()], [{ at: 'agent' }, 'work'])
  assert.deepEqual([await s.worker.request('bot.open', { bot: 'gatekeeper', topic: 9, decision: true }), opened()], [{ at: 'decision' }, 'far'])
  assert.deepEqual(ran.at(-1)?.slice(0, 7), ['bot', 'chats', 'open', 'asks', '--bot', 'gatekeeper', '--focus'])
  assert.deepEqual([await s.worker.request('bot.open', { bot: 'gatekeeper' }), ran.at(-1)?.[3]], [{ at: 'agent' }, 'run'])
  items.length = 0
  assert.deepEqual(await s.worker.request('bot.open', { bot: 'gatekeeper', topic: 9, decision: true }), { at: 'home' })
  assert.match(await s.fails('bot.open', { bot: 'spec' }), /does not list/)
  assert.match(await s.fails('bot.open', { bot: '../x' }), /No such bot/)
  await s.worker.deactivate()
})
