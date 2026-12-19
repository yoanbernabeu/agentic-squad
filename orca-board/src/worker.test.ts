// Runs src/worker.ts's activate(orca) over a mock host, with `gh` swapped for canned answers.
import { assert, mockHost, mountWorker, test } from 'orca/testing'
import { answer, issue, NOW } from './fixtures'
import * as main from './worker'

function fakeGh(reply: () => unknown, calls: string[][] = []) {
  main.deps.now = () => NOW
  main.deps.gh = async (args) => {
    calls.push(args)
    return JSON.stringify(reply())
  }
}

test('asks for a repo first', async () => {
  fakeGh(() => answer([]))
  const worker = await mountWorker(main, { host: mockHost() })
  assert.deepEqual(await worker.request('board.get', {}), { state: 'no-repo' })
  await worker.deactivate()
})

test('reads the repo with one GraphQL query and answers the board', async () => {
  const calls: string[][] = []
  fakeGh(() => answer([issue(1, ['factory:intake'])]), calls)
  const worker = await mountWorker(main, { host: mockHost() })
  const board = await worker.request('repo.set', { repo: 'acme/shop' })
  assert.equal(board.state, 'ok')
  if (board.state === 'ok') assert.equal(board.stations[0].cards[0].number, 1)
  assert.deepEqual(calls[0].slice(0, 2), ['api', 'graphql'])
  assert.ok(calls[0].includes('owner=acme') && calls[0].includes('name=shop'))
  await worker.deactivate()
})

test('remembers the repo and reuses a fresh answer', async () => {
  const calls: string[][] = []
  fakeGh(() => answer([]), calls)
  const host = mockHost()
  const worker = await mountWorker(main, { host })
  await worker.request('repo.set', { repo: 'acme/shop' })
  await worker.request('board.get', {})
  assert.equal(calls.length, 1)
  await worker.request('board.get', { force: true })
  assert.equal(calls.length, 2)
  assert.equal(host.data().storage.repo, 'acme/shop')
  await worker.deactivate()
})

test('asks again with the feedback label the profile names', async () => {
  const calls: string[][] = []
  fakeGh(
    () => answer([], { profile: { text: 'support_label: feedback\n' } }),
    calls
  )
  const worker = await mountWorker(main, { host: mockHost() })
  await worker.request('repo.set', { repo: 'acme/shop' })
  await worker.request('board.get', { force: true })
  assert.ok(calls[0].includes('support=support'))
  assert.ok(calls[1].includes('support=feedback'))
  await worker.deactivate()
})

test('refuses a malformed repo', async () => {
  fakeGh(() => answer([]))
  const worker = await mountWorker(main, { host: mockHost() })
  let code = ''
  try {
    await worker.request('repo.set', { repo: 'not a repo' })
  } catch (error) {
    code = (error as { code?: string }).code ?? ''
  }
  assert.equal(code, 'invalid_params')
  await worker.deactivate()
})

test('explains a gh that is not signed in', async () => {
  main.deps.now = () => NOW
  main.deps.gh = async () => {
    throw new Error('To get started with GitHub CLI, please run:  gh auth login')
  }
  const worker = await mountWorker(main, { host: mockHost() })
  const board = await worker.request('repo.set', { repo: 'acme/other' })
  assert.equal(board.state, 'error')
  if (board.state === 'error') assert.match(board.message, /gh auth login/)
  await worker.deactivate()
})

test('tells open panels when a refresh finds the board changed', async () => {
  let labels = ['factory:intake']
  fakeGh(() => answer([issue(1, labels)]))
  const worker = await mountWorker(main, { host: mockHost() })
  await worker.request('repo.set', { repo: 'acme/shop' })

  await main.poll()
  assert.equal(worker.posts.length, 0, 'nothing moved: no post')

  labels = ['factory:ready-for-spec']
  await main.poll()
  assert.equal(worker.posts.length, 1)
  assert.equal(worker.posts[0].event, 'board.changed')
  await worker.deactivate()
})

test('says in the status bar what waits, and notifies a topic newly waiting', async () => {
  let labels = ['factory:ready-for-dev']
  fakeGh(() => answer([issue(1, labels)]))
  const host = mockHost()
  const worker = await mountWorker(main, { host })
  await worker.request('repo.set', { repo: 'acme/shop' })
  const last = () => host.callsOf('statusBar.update').at(-1) as { text?: string; tone?: string }
  assert.equal(last().text, '1 on the line')
  assert.equal(host.callsOf('notifications.show').length, 0)

  labels = ['factory:needs-human', 'factory:ready-for-dev']
  await main.poll()
  assert.equal(last().text, '1 waiting for you')
  assert.equal(last().tone, 'warning')
  assert.equal(host.callsOf('notifications.show').length, 1)
  await main.poll()
  assert.equal(host.callsOf('notifications.show').length, 1, 'once per topic')
  await worker.deactivate()
})

test('marks what moved between two reads', async () => {
  let labels = ['factory:intake']
  fakeGh(() => answer([issue(1, labels)]))
  const worker = await mountWorker(main, { host: mockHost() })
  await worker.request('repo.set', { repo: 'acme/shop' })
  labels = ['factory:ready-for-spec']
  const board = await worker.request('board.get', { force: true })
  if (board.state === 'ok') assert.equal(board.stations[1].cards[0].moved?.from, 'intake')
  else assert.fail('no board')
  await worker.deactivate()
})

const openIssue = (number: number, labels: string[]) => ({
  number,
  title: `Issue ${number}`,
  url: `https://github.com/acme/shop/issues/${number}`,
  createdAt: '2026-12-12T10:00:00Z',
  author: { login: 'someone' },
  labels: { nodes: labels.map((name) => ({ name })) }
})

test('brings an issue outside the squad in with a label, and only such an issue', async () => {
  const calls: string[][] = []
  fakeGh(() => answer([], { everything: { nodes: [openIssue(9, ['idea']), openIssue(2, ['factory:intake'])] } }), calls)
  const worker = await mountWorker(main, { host: mockHost() })
  await worker.request('repo.set', { repo: 'acme/shop' })

  await worker.request('issues.bringIn', { numbers: [9], to: 'discovery' })
  assert.deepEqual(calls.find((c) => c[0] === 'issue'), ['issue', 'edit', '9', '--repo', 'acme/shop', '--add-label', 'support'])
  await worker.request('issues.bringIn', { numbers: [9], to: 'po' })
  assert.deepEqual(calls.filter((c) => c[0] === 'issue').at(-1)?.at(-1), 'factory:intake')

  let code = ''
  try {
    await worker.request('issues.bringIn', { numbers: [2, 42], to: 'discovery' })
  } catch (error) {
    code = (error as { code?: string }).code ?? ''
  }
  assert.equal(code, 'invalid_params', 'never a label on an issue the board does not show outside')
  assert.equal(calls.filter((c) => c[0] === 'issue').length, 2)
  await worker.deactivate()
})
