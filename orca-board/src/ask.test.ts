// The owner's answer: from the worker's requests down to the `gh` commands.
import { assert, mockHost, mountWorker, test } from 'orca/testing'
import { answer, issue, NOW } from './fixtures'
import type { Question } from './ask'
import { forgetServer, questionLine } from './live'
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
  const host = mockHost()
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

test('opens the question, the work under way, or the page of the bot, with a link of Orca', async () => {
  const s = await squad([])
  let items: object[] = [
    { number: 3, title: 'Other', question: { text: 'And #7?' } },
    { number: 4, title: 'Export', question: { text: 'Ship #9?' } }
  ]
  const ran: string[][] = []
  const links: string[] = []
  main.deps.follow = async (url) => void links.push(url)
  main.deps.orca = async (args) => {
    ran.push(args)
    const result =
      args[0] === 'environment' ? { environments: [{ id: 'far', name: 'far' }] }
      : args[1] === 'item' ? { items }
      : args[1] === 'list' ? { bots: [{ id: 'id-gk', name: 'gatekeeper' }, { id: 'id-dev', name: 'dev' }, { id: 'x?y', name: 'po' }] }
      : args[1] === 'chats' ? { title: 'Gate run' }
      : args[0] === 'worktree' ? { worktrees: [
          { bot: 'gatekeeper', repo: 'Bots', workspaceKind: 'folder-workspace', agents: [{ state: 'working', orcaSessionId: 'run', updatedAt: 1 }] },
          { bot: 'dev', repo: 'shop', path: '/w/dev-10', branch: 'dev-10', agents: [{ state: 'working', updatedAt: 1 }] }
        ] } : {}
    return JSON.stringify({ result })
  }
  const go = async (input: object) => [await s.worker.request('bot.open', input), links.at(-1)]
  await s.worker.request('live.get', {})
  assert.deepEqual(await go({ bot: 'gatekeeper', topic: 9, decision: true }), [{ at: 'decision', chat: null }, 'orca://bot/id-gk?botItem=4'])
  assert.deepEqual(await go({ bot: 'gatekeeper' }), [{ at: 'home', chat: 'Gate run' }, 'orca://bot/id-gk'])
  assert.deepEqual(ran.at(-1)?.slice(0, 7), ['bot', 'chats', 'open', 'run', '--bot', 'gatekeeper', '--focus'])
  items = [{ number: 8, title: 'Work', links: [{ ref: 'https://github.com/acme/shop/issues/10' }] }]
  assert.deepEqual(await go({ bot: 'dev', topic: 10 }), [{ at: 'agent', chat: null }, 'orca://bot/id-dev?botItem=8'])
  assert.deepEqual(await go({ bot: 'gatekeeper', topic: 9, decision: true }), [{ at: 'home', chat: null }, 'orca://bot/id-gk'])
  const before = links.length
  assert.match(await s.fails('bot.open', { bot: 'spec' }), /no bot named spec/)
  assert.match(await s.fails('bot.open', { bot: 'po' }), /no bot named po/)
  assert.match(await s.fails('bot.open', { bot: '../x' }), /No such bot/)
  assert.equal(links.length, before)
  await s.worker.deactivate()
})

test("shows the question as the bot asks it in Orca, only when it links the comment that is answered", async () => {
  forgetServer()
  const asked = (id: string) => ({ ...comment(id, QUESTION), url: `https://github.com/acme/shop/issues/9#issuecomment-${id}` })
  const s = await squad([asked('41')])
  const french = (id: string) => ({ number: 4, question: { text: `**Problème :** rien ne sort.\n\nDétails : https://github.com/acme/shop/issues/9#issuecomment-${id}\n\nLivrer l'export ?\n   - Go\n   - No-go` } })
  let items: object[] = [french('411')]
  const ran: string[][] = []
  main.deps.orca = async (args) => {
    ran.push(args)
    if (args[1] === 'item' && !items.length) throw new Error('timed out')
    return JSON.stringify({ result: args[0] === 'environment' ? { environments: [{ id: 'far' }] } : args[1] === 'item' ? { items } : { worktrees: [{ bot: 'gatekeeper' }, { bot: 'dev' }] } })
  }
  const read = async () => (await s.worker.request('topic.question', { number: 9 })) as Question
  assert.equal((await read()).orca, undefined, 'no server found yet')
  await s.worker.request('live.get', {})
  assert.equal((await read()).orca, undefined, 'another comment, whose number starts the same')
  items = [french('411'), french('41')]
  const q = await read()
  assert.ok(q.orca?.startsWith('**Problème :**') && q.body === QUESTION && q.token === '41@')
  assert.deepEqual(ran.at(-1)?.slice(0, 7), ['bot', 'item', 'list', '--bot', 'gatekeeper', '--status', 'needs_you'])
  s.world.comments = [{ ...asked('41'), lastEditedAt: '2026-12-13T11:00:00Z' }]
  assert.equal((await read()).orca, undefined, 'the comment was edited since')
  s.world.comments = [asked('41')]
  items = []
  assert.equal((await read()).orca, undefined, 'the server does not answer')
  await s.worker.deactivate()
})

test('keeps the question line apart from its choices', () => {
  assert.equal(questionLine('Why.\n- a\n\nShip it?\n   - Go (recommended)\n   - No-go\n'), 'Ship it?')
  assert.equal(questionLine('Ship it?'), 'Ship it?')
  assert.equal(questionLine(''), null)
})
