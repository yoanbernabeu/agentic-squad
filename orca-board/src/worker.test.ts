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

// ---------- the Orca panel on GitLab (specs/104-orca-panel-gitlab.md) ----------
import type { BoardAnswer } from './protocol'
import { added, API, at, FORGE, isRead, item, note, panelGlab, profileOf, REPO, URL_, world, type World } from './gitlab-fixtures'

const ADDRESS = `${URL_}/${REPO}`
const HOST = 'gitlab.example.com:8443'
const LOGIN = `\`glab auth login --hostname ${HOST}\``
const NOT_SIGNED_IN = `The GitLab CLI (glab) is not signed in to ${HOST} on this computer, or its token has expired. Run ${LOGIN}.`
const NOT_VISIBLE = `GitLab project not found at ${ADDRESS}, or the account glab is signed in with cannot see it. Check the address, or run ${LOGIN} with another account.`
const REFUSAL =
  'Write the repo as owner/name, like acme/shop, or paste the address of your GitLab project, like https://gitlab.com/group/project.'
const other = (extra: Partial<World> = {}) => world({ url: 'https://gitlab.com', repo: 'acme/other', ...extra })
const OTHER = 'https://gitlab.com/acme/other'

/** A worker over these projects; `gh` answers an empty board and keeps its calls. */
async function onGitLab(...worlds: World[]) {
  const gh: string[][] = []
  fakeGh(() => answer([]), gh)
  main.deps.glab = panelGlab(...worlds)
  const host = mockHost()
  const worker = await mountWorker(main, { host })
  const ask = (name: string, input: unknown): Promise<BoardAnswer> => worker.request(name, input)
  return {
    gh, host, worker, ask,
    set: (repo: string) => ask('repo.set', { repo }),
    get: (force = false) => ask('board.get', { force }),
    status: () => host.callsOf('statusBar.update').at(-1) as { text?: string; tone?: string; tooltip?: string },
    track: () => host.data().storage.track as { repo: string } | undefined
  }
}
function gate() {
  let open = () => {}
  const closed = new Promise<void>((resolve) => (open = resolve))
  return { closed, open }
}
const settled = () => new Promise<void>((resolve) => setTimeout(resolve, 10))
/** Whether a request has answered yet. */
function watch(request: Promise<BoardAnswer>) {
  const seen = { done: false, request }
  request.then(() => (seen.done = true), () => (seen.done = true))
  return seen
}
const reads = (w: World) => w.calls.filter(isRead).length
const urls = (w: World) => w.calls.map((c) => c.at(-1))
const titles = (a: BoardAnswer) => (a.state === 'ok' ? a.stations.flatMap((s) => s.cards.map((c) => c.title)) : a)
async function failureOf(request: Promise<unknown>): Promise<{ code?: string; message: string }> {
  try {
    await request
  } catch (error) {
    return error as { code?: string; message: string }
  }
  return { message: 'it did not fail' }
}

test('a GitHub repo is read as before: the same calls, no glab, no forge', async () => {
  const w = world()
  const t = await onGitLab(w)
  fakeGh(() => answer([], { everything: { nodes: [openIssue(9, ['idea'])] } }), t.gh)
  const query = ['api', 'graphql', '-f', `query=${main.QUERY}`, '-f', 'owner=acme', '-f', 'name=shop', '-f', 'support=support']
  const first = await t.set(' acme/shop ')
  const second = await t.get(true)
  const third = await t.ask('issues.bringIn', { numbers: [9], to: 'po' })
  assert.deepEqual(t.gh, [query, query, ['issue', 'edit', '9', '--repo', 'acme/shop', '--add-label', 'factory:intake'], query])
  for (const a of [first, second, third]) assert.ok(a.state === 'ok' && !('forge' in a))
  assert.equal(w.calls.length, 0)
  assert.equal(t.host.data().storage.repo, 'acme/shop')
  assert.equal(t.track()?.repo, 'acme/shop')
  await t.worker.deactivate()
})

test('refuses any other value, stores nothing and runs nothing', async () => {
  const w = world()
  const t = await onGitLab(w)
  for (const repo of ['acme/sub/shop', 'http://gitlab.com/a/b', 'https://github.com/acme/shop', 'https://gitlab.com/a/b?x', 'https://gitlab.com/$(id)/b']) {
    const { code, message } = await failureOf(t.set(repo))
    assert.deepEqual([code, message], ['invalid_params', REFUSAL], repo)
  }
  assert.ok(!('repo' in t.host.data().storage))
  assert.equal(w.calls.length + t.gh.length, 0)
  await t.worker.deactivate()
})

test('finds the project under the instance, then reads it without a new search', async () => {
  const w = world({ items: [item(9, ['factory:in-review'])] })
  const t = await onGitLab(w)
  const board = await t.set(`${ADDRESS}.git/`)
  assert.ok(board.state === 'ok')
  assert.deepEqual([board.repo, board.forge], [REPO, FORGE])
  assert.equal(t.host.data().storage.repo, ADDRESS)
  assert.equal(t.track()?.repo, ADDRESS)
  const search = [`https://${HOST}/api/v4/projects/gitlab%2Facme%2Fsub%2Fshop`, API]
  assert.deepEqual(w.calls.slice(0, 2), search.map((url) => ['api', '--hostname', HOST, url]))
  const first = w.calls.length
  await t.get(true)
  // Two calls less: the search. The profile's forge is checked with no call of its own.
  assert.equal(w.calls.length - first, first - 2)
  assert.equal(urls(w)[first], API)
  assert.equal(t.gh.length, 0)
  await t.worker.deactivate()
})

test('takes the path as GitLab writes it, and moves on from 401, 403, 404 and pages that are not the API', async () => {
  for (const failure of ['glab: 401 Unauthorized (HTTP 401)', 'glab: 403 Forbidden (HTTP 403)', 'glab: HTTP 404', null]) {
    const w = world()
    const t = await onGitLab(w)
    const glab = main.deps.glab
    main.deps.glab = async (args) => {
      if (!String(args.at(-1)).includes('gitlab%2F')) return glab(args)
      if (failure) throw new Error(failure)
      return '<!doctype html><p>Sign in</p>'
    }
    const board = await t.set(`${URL_}/Acme/Sub/SHOP`)
    assert.ok(board.state === 'ok' && board.repo === REPO, String(failure))
    await t.worker.deactivate()
  }
})

test('stops the search on any other failure, with its message', async () => {
  const w = world({ fail: () => `glab: ${'x'.repeat(300)}` })
  const t = await onGitLab(w)
  const forge = { type: 'gitlab' as const, url: `https://${HOST}` }
  const message = `glab: ${'x'.repeat(194)}`
  assert.deepEqual(await t.set(ADDRESS), { state: 'error', repo: ADDRESS, message, forge })
  assert.equal(w.calls.length, 1)
  assert.deepEqual([t.status().text, t.status().tone, t.status().tooltip], ['Squad board: cannot read', 'danger', message])
  w.fail = () => 'spawn glab ENOENT'
  const missing = await t.get(true)
  assert.equal(
    missing.state === 'error' && missing.message,
    `The GitLab CLI (glab) is not installed on this computer. Install it, then run ${LOGIN}.`
  )
  await t.worker.deactivate()
})

test('tells a project the account cannot see from a glab that is not signed in', async () => {
  const users = [`https://${HOST}/api/v4/user`, `https://${HOST}/gitlab/api/v4/user`, `https://${HOST}/gitlab/acme/api/v4/user`]
  const gone = 'glab: 404 Project Not Found (HTTP 404)'
  const signedOut = 'glab: 401 Unauthorized (HTTP 401)'
  for (const [answers, message, asked] of [
    [[signedOut, signedOut, signedOut], NOT_SIGNED_IN, 3],
    [[gone, signedOut, gone], NOT_SIGNED_IN, 3],
    [[signedOut, { username: 'me' }, signedOut], NOT_VISIBLE, 2],
    [[gone, gone, gone], NOT_VISIBLE, 3]
  ] as const) {
    const w = world()
    const t = await onGitLab(w)
    main.deps.glab = async (args) => {
      w.calls.push(args)
      const said = answers[users.indexOf(String(args.at(-1)))]
      if (typeof said === 'object') return JSON.stringify(said)
      throw new Error(said ?? gone)
    }
    const forge = { type: 'gitlab' as const, url: `https://${HOST}` }
    assert.deepEqual(await t.set(ADDRESS), { state: 'error', repo: ADDRESS, message, forge })
    assert.deepEqual(urls(w).slice(3), users.slice(0, asked))
    assert.equal(t.status().tooltip, message)
    await t.worker.deactivate()
  }
})

test('cuts a tooltip that Orca would refuse, not the message', async () => {
  const t = await onGitLab(world())
  const long = `https://gitlab.com/acme/${'x'.repeat(200)}`
  const board = await t.set(long)
  assert.ok(board.state === 'error' && board.message.includes(long) && board.message.endsWith('with another account.'))
  if (board.state === 'error') assert.equal(t.status().tooltip, board.message.slice(0, 256))
  await t.worker.deactivate()
})

test('says why a project found cannot be read, then searches again', async () => {
  const w = world()
  const t = await onGitLab(w)
  await t.set(ADDRESS)
  for (const [said, message] of [
    ['glab: 401 Unauthorized (HTTP 401)', NOT_SIGNED_IN],
    ['glab: 403 Forbidden (HTTP 403)', 'glab: 403 Forbidden (HTTP 403)']
  ]) {
    w.fail = (url) => (url.includes('/issues?') ? said : undefined)
    const before = w.calls.length
    assert.deepEqual(await t.get(true), { state: 'error', repo: REPO, message, forge: FORGE })
    assert.equal(urls(w)[before], said.includes('401') ? API : `https://${HOST}/api/v4/projects/gitlab%2Facme%2Fsub%2Fshop`)
  }
  w.fail = undefined
  assert.equal((await t.get(true)).state, 'ok')
  await t.worker.deactivate()
})

test('shows no board, follows and notifies nothing when the profile names another forge', async () => {
  for (const profile of [null, 'repo: a/b\n', profileOf('https://gitlab.com')]) {
    const w = world({ profile, items: [item(9, ['factory:needs-human', 'factory:in-review'])] })
    const t = await onGitLab(w)
    const refused = await t.set(ADDRESS)
    assert.ok(refused.state === 'error' && refused.repo === REPO && refused.message.includes(REPO))
    assert.deepEqual(refused.forge, FORGE)
    assert.equal(t.track(), undefined)
    assert.equal(t.host.callsOf('notifications.show').length, 0)
    await t.worker.deactivate()
  }
})

test('counts in the status bar and notifies a GitLab topic newly waiting', async () => {
  const w = world({ items: [item(9, ['factory:in-review'], { events: [added('factory:in-review', 60)] })] })
  const t = await onGitLab(w)
  await t.set(ADDRESS)
  assert.deepEqual([t.status().text, t.status().tone], ['1 on the line', 'neutral'])
  w.items[0].labels = ['factory:needs-human', 'factory:in-review']
  w.items[0].notes = [note('### 🛡️ Needs a human\n**Rule:** x  ·  **Question:** Ship it?', 90)]
  await main.poll()
  assert.deepEqual([t.status().text, t.status().tone], ['1 waiting for you', 'warning'])
  assert.ok(t.status().tooltip?.startsWith(`${REPO}: #9 wait for you.`))
  assert.deepEqual(t.host.callsOf('notifications.show'), [{ title: 'review asks you, on #9', body: 'Ship it?' }])
  assert.equal(t.track()?.repo, ADDRESS)
  await main.poll()
  assert.equal(t.host.callsOf('notifications.show').length, 1)
  await t.worker.deactivate()
})

test('requests share the read that runs, and a poll starts no other', async () => {
  const [one, two] = [gate(), gate()]
  const w = world({ gates: [one.closed, two.closed], items: [item(9, ['factory:in-review'])] })
  const t = await onGitLab(w)
  // No last answer: everyone waits for the first read.
  const first = [watch(t.set(ADDRESS))]
  await settled()
  first.push(...[t.get(), t.get(true)].map(watch))
  await settled()
  await main.poll()
  assert.deepEqual([first.some((r) => r.done), reads(w)], [false, 1])
  one.open()
  const [a, b, c] = await Promise.all(first.map((r) => r.request))
  assert.ok(a.state === 'ok' && a === b && a === c)
  assert.deepEqual([reads(w), t.worker.posts.length], [1, 1], 'the first answer is posted, once')

  // A last answer: at once without `force`, however old; the others wait for the poll's read.
  main.deps.now = () => NOW + 3_600_000
  assert.equal(await t.get(), a)
  assert.equal(reads(w), 1)
  w.items[0].title = 'Renamed'
  const polled = main.poll()
  await settled()
  const waiting = [t.get(true), t.set(ADDRESS)].map(watch)
  const refresh = t.worker.command('squad-board.refresh')
  assert.equal(await t.get(), a)
  await settled()
  assert.deepEqual([waiting.some((r) => r.done), reads(w)], [false, 2])
  two.open()
  for (const r of waiting) assert.deepEqual(titles(await r.request), ['Renamed'])
  assert.equal(await refresh, `Squad board read ${REPO} again.`)
  await polled
  assert.deepEqual([reads(w), t.worker.posts.length], [2, 2])
  await main.poll()
  assert.deepEqual([reads(w), t.worker.posts.length], [3, 2], 'nothing moved: no post')
  await t.worker.deactivate()
})

test('an error is an answer too: returned to who waits, kept, and posted once', async () => {
  const one = gate()
  const w = world({ gates: [one.closed], fail: (url) => (url.includes('/issues?') ? 'glab: HTTP 500' : undefined) })
  const t = await onGitLab(w)
  const waiting = [t.set(ADDRESS)]
  await settled()
  waiting.push(t.get())
  one.open()
  const error = { state: 'error', repo: REPO, message: 'glab: HTTP 500', forge: FORGE }
  for (const r of waiting) assert.deepEqual(await r, error)
  assert.deepEqual(await t.get(), error)
  await main.poll()
  assert.deepEqual([reads(w), t.worker.posts.length], [2, 1])
  await t.worker.deactivate()
})

test('drops the read of an address the owner left', async () => {
  const one = gate()
  const w = world({ gates: [one.closed], items: [item(9, ['factory:needs-human', 'factory:in-review'])] })
  const o = other({ items: [item(3, ['factory:intake'], { title: 'Other' })] })
  const t = await onGitLab(w, o)
  const left = [watch(t.set(ADDRESS))]
  await settled()
  left.push(...[t.get(), t.get(true)].map(watch))
  await settled()
  // The new address does not wait for the old read.
  const next = await t.set(OTHER)
  assert.deepEqual(titles(next), ['Other'])
  assert.ok(!left.some((r) => r.done))
  const before = structuredClone([t.worker.posts, t.host.callsOf('statusBar.update'), t.host.data().storage])
  one.open()
  for (const r of left) assert.equal(await r.request, next)
  assert.deepEqual([t.worker.posts, t.host.callsOf('statusBar.update'), t.host.data().storage], before)
  assert.equal(t.host.callsOf('notifications.show').length, 0)
  assert.equal(reads(o), 1)

  // The same towards GitHub.
  const two = gate()
  w.gates.push(two.closed)
  const again = t.set(ADDRESS)
  await settled()
  const github = await t.set('acme/shop')
  two.open()
  assert.deepEqual(await again, github)
  assert.equal(t.track()?.repo, 'acme/shop')
  await t.worker.deactivate()
})

test('forgets the last answer when the address changes', async () => {
  const [one, two] = [gate(), gate()]
  const w = world()
  const t = await onGitLab(w, other({ gates: [one.closed] }))
  await t.set(ADDRESS)
  void t.set(OTHER)
  await settled()
  w.gates.push(two.closed)
  const back = watch(t.set(ADDRESS))
  await settled()
  const get = watch(t.get())
  await settled()
  assert.deepEqual([back.done, get.done, reads(w)], [false, false, 2])
  two.open()
  assert.equal(await get.request, await back.request)
  one.open()
  await t.worker.deactivate()
})

test('a read of the stored address counts, even if the owner left and came back', async () => {
  const one = gate()
  const w = world({ gates: [one.closed] })
  const t = await onGitLab(w, other())
  const first = t.set(ADDRESS)
  await settled()
  await t.set(OTHER)
  const back = t.set(ADDRESS)
  await settled()
  one.open()
  assert.equal(await first, await back)
  assert.equal(reads(w), 1)
  await t.worker.deactivate()
})

const outside = () => item(12, ['idea'])

test('brings a GitLab issue in with one PUT, and only an issue the board lists outside', async () => {
  for (const [to, label] of [['po', 'factory:intake'], ['discovery', 'feedback']]) {
    const w = world({ items: [outside(), item(9, ['factory:intake'])], profile: `support_label: feedback\n${profileOf(URL_)}` })
    const t = await onGitLab(w)
    await t.set(ADDRESS)
    const before = w.calls.length
    const { code } = await failureOf(t.ask('issues.bringIn', { numbers: [9, 42], to }))
    assert.deepEqual([code, w.calls.length], ['invalid_params', before])
    const posts = t.worker.posts.length
    const board = await t.ask('issues.bringIn', { numbers: [12], to })
    assert.deepEqual(w.calls[before], [
      'api', '--hostname', HOST, '--method', 'PUT', '--raw-field', `add_labels=${label}`, `${API}/issues/12`
    ])
    assert.equal(w.calls.filter((c) => c.includes('PUT')).length, 1)
    assert.ok(board.state === 'ok' && board.outside.length === 0)
    assert.deepEqual([reads(w), t.worker.posts.length, t.gh.length], [2, posts + 1, 0])
    // No argument holds a token, and none is a shell's.
    for (const c of w.calls) assert.ok(Array.isArray(c) && !/token|authorization/i.test(c.join(' ')))
    await t.worker.deactivate()
  }
})

test('the read of a bring-in replaces the one that runs', async () => {
  const [old, fresh] = [gate(), gate()]
  const w = world({ items: [outside()] })
  const t = await onGitLab(w)
  await t.set(ADDRESS)
  w.gates.push(old.closed, fresh.closed)
  const early = watch(t.get(true))
  await settled()
  const brought = watch(t.ask('issues.bringIn', { numbers: [12], to: 'po' }))
  await settled()
  assert.equal(reads(w), 3, 'it does not wait for the one that runs')
  const late = watch(t.get(true))
  const posts = t.worker.posts.length
  const status = t.host.callsOf('statusBar.update').length
  old.open()
  await settled()
  assert.deepEqual([early.done, brought.done, late.done], [false, false, false])
  assert.deepEqual([t.worker.posts.length, t.host.callsOf('statusBar.update').length], [posts, status], 'dropped')
  fresh.open()
  const board = await brought.request
  assert.ok(board.state === 'ok' && board.outside.length === 0)
  assert.equal(await early.request, board)
  assert.equal(await late.request, board)
  assert.deepEqual([reads(w), t.worker.posts.length], [3, posts + 1])
  await t.worker.deactivate()
})

test('says why GitLab did not add the label', async () => {
  for (const [put, why] of [
    ['glab: 401 Unauthorized (HTTP 401)', NOT_SIGNED_IN],
    ['glab: 403 Forbidden (HTTP 403)', 'glab: 403 Forbidden (HTTP 403)'],
    [{ labels: ['idea'] }, 'GitLab did not add it: this account may not set labels on the project.']
  ] as const) {
    const w = world({ items: [outside()] })
    const t = await onGitLab(w)
    await t.set(ADDRESS)
    const glab = main.deps.glab
    main.deps.glab = async (args) => {
      if (!args.includes('PUT')) return glab(args)
      if (typeof put === 'string') throw new Error(put)
      return JSON.stringify(put)
    }
    const posts = t.worker.posts.length
    const { code, message } = await failureOf(t.ask('issues.bringIn', { numbers: [12], to: 'po' }))
    assert.deepEqual([code, message], ['action_failed', `Could not add factory:intake to #12: ${why}`])
    assert.deepEqual([reads(w), t.worker.posts.length], [2, posts + 1], 'read and posted again all the same')
    await t.worker.deactivate()
  }
})
