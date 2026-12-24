// The board of a GitLab project: the reader over a canned `glab`, the glab runner, and what the web
// board's server takes from web/gitlab.ts. The criteria (AC) are those of specs/47-board-gitlab.md.
import { assert, test } from 'orca/testing'
import { answerOf, failure, gitlabBoard, oneAtATime, settings } from '../web/gitlab'
import { buildBoard } from './board'
import { answer, NOW } from './fixtures'
import { glab } from './glab'
import { readGitLab } from './gitlab'
import { added, API, at, fakeGlab, FORGE, item, mr, note, onGitHub, page, REPO, URL_, type Item } from './gitlab-fixtures'

async function read(items: Item[], profile: string | null = null, calls: string[][] = []) {
  const repository = (await readGitLab(fakeGlab(items, profile, calls), URL_, REPO)).data.repository
  if (!repository) throw new Error('no repository')
  return repository
}
/** The one topic of a project. */
const readTopic = async (extra: Partial<Item>, labels = ['factory:in-review']) => (await read([item(3, labels, extra)])).topics.nodes[0]
const numbers = (list: { nodes: { number: number }[] } | undefined) => list?.nodes.map((i) => i.number)

test('AC5: the same issues make the same board as on GitHub', async () => {
  const ask = '### 🛡️ Needs a human\n**Rule:** product-go-no-go · **Question:** Shall we do it?'
  const depends = 'Depends on #45, #46'
  const topics = [
    item(1, ['factory:intake'], { title: 'Été <b>', updated_at: at(610) }),
    item(2, ['factory:spec-review', 'factory:in-progress'], {
      events: [added('factory:ready-for-spec', 60), added('factory:spec-review', 70), added('factory:spec-changes', 80), added('factory:spec-review', 90)]
    }),
    item(3, ['factory:in-review'], {
      events: [added('factory:ready-for-dev', 100), added('factory:in-review', 110), added('factory:ready-for-dev', 120), added('factory:in-review', 130)],
      notes: [note('### 🛠️ dev — Fixes made\nDone.', 125), note('By a person', 126)]
    }),
    item(4, ['factory:gate'], { events: [added('factory:gate', 200)] }),
    item(5, ['factory:ready-for-tests']),
    item(6, ['factory:ready-for-dev'], { updated_at: '2026-12-11T10:00:00Z' }),
    item(7, ['factory:ready-to-release'], { events: [added('factory:ready-to-release', 300)] }),
    item(8, ['factory:needs-human'], { events: [added('factory:intake', 310), added('factory:needs-human', 320)], notes: [note(ask, 320)] }),
    item(9, ['factory:needs-human', 'human:go', 'factory:gate'], { events: [added('factory:gate', 330)], notes: [note(ask, 335)] }),
    item(10, ['factory:intake', 'factory:blocked'], { description: depends }),
    item(11, ['factory:gate'], { events: [added('factory:in-review', 340), added('factory:gate', 350)] })
  ]
  const releasing = item(12, ['factory:ready-to-release'], { state: 'closed', closed_at: at(600) })
  const shipped = item(13, ['factory:released'], {
    state: 'closed', closed_at: at(500), updated_at: at(500), notes: [note('### 🚀 release — Shipped in v1.2.0', 500)]
  })
  const inbox = [item(14, ['feedback']), item(15, ['feedback', 'feedback:triaged'])]
  const outside = [item(16, ['idea'], { created_at: at(20) }), item(17, [], { author: null, created_at: at(10) })]
  const profile = 'repo: acme/sub/shop\nsupport_label: feedback # é\n'

  const github = answer(
    topics.map((t) =>
      onGitHub(t, t.iid === 3
        ? { number: 30, url: page('merge_requests', 30), state: 'OPEN', isDraft: true, additions: 3, deletions: 1, statusCheckRollup: { state: 'FAILURE' } }
        : undefined)
    ),
    {
      profile: { text: profile },
      releasing: { nodes: [onGitHub(releasing)] },
      shipped: { nodes: [{ ...onGitHub(shipped), closedAt: at(500) }] },
      inbox: { nodes: inbox.map((i) => onGitHub(i)) },
      everything: {
        nodes: outside.map((i) => ({ ...onGitHub(i), createdAt: i.created_at, author: i.author && { login: i.author.username } }))
      }
    }
  )
  // On GitLab only: what the reader must leave out, and the merge request with its diffs.
  const noisy = topics.map((t) => ({
    ...t,
    events: t.events.flatMap((e) => [e, { ...e, action: 'remove' }]),
    notes: t.notes.flatMap((n) => [n, note('changed the description', 500, true)]),
    mrs: t.iid === 3 ? [mr(30, 'opened', { draft: true, head_pipeline: { status: 'failed' }, diffs: [{ diff: '@@ -1 +1,3 @@\n-a\n+b\n+c\n' }, { diff: '@@ -0,0 +1 @@\n+d\n' }] })] : []
  }))
  const built = await gitlabBoard(REPO, FORGE, NOW, fakeGlab([...noisy, releasing, shipped, ...inbox, ...outside], profile))
  assert.deepEqual(built, buildBoard(REPO, github, NOW))

  // The pair covers what it says: a board empty on both sides would be equal too.
  assert.deepEqual(built.stations.map((s) => s.cards.length), [3, 1, 2, 1, 1, 2, 2])
  assert.deepEqual(built.waiting.map((c) => [c.number, c.bot, c.rule, c.question]), [[8, 'po', 'product-go-no-go', 'Shall we do it?']])
  const card = (n: number) => built.stations.flatMap((s) => s.cards).find((c) => c.number === n)
  assert.deepEqual([card(9)?.decided, card(10)?.waitsFor, card(11)?.gateCheck, card(3)?.reviewRounds, card(2)?.specRounds], ['go', [45, 46], true, 1, 1])
  assert.deepEqual([card(6)?.flags, card(3)?.flags, card(3)?.pr?.additions], [['stuck'], ['checks'], 3])
  assert.deepEqual([built.shipped[0].version, built.inbox, built.outside.length, built.supportLabel], ['v1.2.0', 1, 2, 'feedback'])
})

test('AC6: maps the fields, the last 20 labels added and the last comments', async () => {
  const events = Array.from({ length: 25 }, (_, i) => added(`l${i}`, 100 + i))
  events[24].label = null
  events.splice(3, 0, { action: 'remove', created_at: at(400), label: { name: 'gone' } })
  const notes = [1, 2, 3, 4, 5, 6].map((i) => note(`n${i}`, i))
  // Newer than the comments, and more than a page of them.
  const system = Array.from({ length: 120 }, (_, i) => note('system', 500 + i, true))
  const { topics, shipped, everything } = await read([
    item(3, ['factory:gate', 'x'], { description: null, events: [...events].reverse(), notes: [...system, ...notes] }),
    item(4, ['factory:released'], { state: 'closed', closed_at: at(300), notes }),
    item(5, ['idea'], { author: null, created_at: at(9) })
  ])
  const { timelineItems, ...topic } = topics.nodes[0]
  assert.deepEqual(topic, {
    number: 3,
    title: 'Topic 3',
    url: page('issues', 3),
    updatedAt: at(600),
    body: '',
    labels: { nodes: [{ name: 'factory:gate' }, { name: 'x' }] },
    comments: { nodes: [3, 4, 5, 6].map((i) => ({ body: `n${i}`, createdAt: at(i) })) },
    closedByPullRequestsReferences: { nodes: [] }
  })
  assert.deepEqual(timelineItems.nodes, [
    ...Array.from({ length: 19 }, (_, i) => ({ createdAt: at(105 + i), label: { name: `l${5 + i}` } })),
    { createdAt: at(124) }
  ])
  assert.equal(shipped.nodes[0].closedAt, at(300))
  assert.deepEqual(shipped.nodes[0].comments.nodes.map((c) => c.body), ['n5', 'n6'])
  assert.deepEqual(everything?.nodes.map((i) => [i.number, i.author, i.createdAt]), [[5, null, at(9)], [3, { login: 'someone' }, at(0)]])
})

test('AC7: picks the merge request, and reads the details of that one only', async () => {
  const picked = async (...mrs: Item['mrs']) => {
    const calls: string[][] = []
    const { topics } = await read([item(3, ['factory:gate'], { mrs })], null, calls)
    const nodes = topics.nodes[0].closedByPullRequestsReferences?.nodes ?? []
    const details = calls.map((c) => /\/merge_requests\/(\d+)$/.exec(c[3])?.[1]).filter(Boolean).map(Number)
    assert.deepEqual(details, nodes.map((n) => n.number))
    return nodes.map((n) => [n.number, n.state])
  }
  assert.deepEqual(await picked(), [])
  assert.deepEqual(await picked(mr(1, 'closed')), [[1, 'CLOSED']])
  assert.deepEqual(await picked(mr(1, 'merged'), mr(2, 'opened')), [[2, 'OPEN']])
  assert.deepEqual(await picked(mr(1, 'closed'), mr(2, 'locked')), [[2, 'OPEN']])
  assert.deepEqual(await picked(mr(1, 'closed'), mr(2, 'merged')), [[2, 'MERGED']])
  assert.deepEqual(await picked(mr(1, 'opened', { project_id: 8 }), mr(2, 'merged')), [[2, 'MERGED']], 'not one of another project')
})

test('AC7: maps the pipeline, the draft mark and the line counts', async () => {
  const pr = async (extra: Partial<Item['mrs'][number]>) =>
    (await readTopic({ mrs: [mr(30, 'opened', extra)] })).closedByPullRequestsReferences?.nodes[0]
  const states = {
    SUCCESS: ['success'],
    FAILURE: ['failed', 'canceled'],
    PENDING: ['created', 'waiting_for_resource', 'preparing', 'pending', 'running', 'scheduled', 'canceling', 'manual', 'skipped']
  }
  for (const [state, all] of Object.entries(states))
    for (const status of all) assert.deepEqual((await pr({ head_pipeline: { status } }))?.statusCheckRollup, { state }, status)
  const none = await pr({ draft: true })
  assert.deepEqual([none?.statusCheckRollup, none?.isDraft, none?.additions], [null, true, 0])
  // Over a page of files; a line of code that starts with `--` or `++` counts too.
  const diffs = Array.from({ length: 101 }, () => ({ diff: '@@ -1,2 +1,2 @@\n same\n--- a\n+++ b\n+c\n' }))
  const big = await pr({ diffs: [{ diff: '', too_large: true }, { diff: '', collapsed: true }, ...diffs] })
  assert.deepEqual([big?.additions, big?.deletions, big?.isDraft], [202, 101, false])
})

test('AC8: decodes the profile; without one, the feedback label is support', async () => {
  const feedback = [item(1, ['feedback']), item(2, ['support']), item(3, ['support'])]
  const named = await read(feedback, 'support_label: "feedback" # déjà\n')
  assert.equal(named.profile?.text, 'support_label: "feedback" # déjà\n')
  assert.equal(named.inbox.nodes.length, 1)
  const none = await read(feedback)
  assert.equal(none.profile, null)
  assert.equal(none.inbox.nodes.length, 2)
})

/** `glab` over a project, failing on the calls whose URL holds `part`. */
const failing = (part: string, message: string) => {
  const run = fakeGlab([item(3, ['factory:gate'], { mrs: [mr(30, 'opened')] })])
  return async (args: string[]) => {
    if (args[3].includes(part)) throw new Error(message)
    return run(args)
  }
}
async function rejects(read: Promise<unknown>, message: string) {
  assert.equal(await read.then(() => 'no error', (e: Error) => e.message), message)
}

test('AC8: any other failed call fails the whole read', async () => {
  await rejects(readGitLab(failing('/repository/', 'glab: 403 Forbidden (HTTP 403)'), URL_, REPO), 'glab: 403 Forbidden (HTTP 403)')
  for (const part of ['shop', 'state=closed', 'resource_label_events', '/notes', '/closed_by', '/merge_requests/30', '/diffs'])
    await rejects(readGitLab(failing(part === 'shop' ? API : part, 'glab: 404 Not Found (HTTP 404)'), URL_, REPO), 'glab: 404 Not Found (HTTP 404)')
})

test('AC9: finds the topics over the pages, newest first, at most 50', async () => {
  const pagesRead = (calls: string[][]) => calls.filter((c) => /state=opened&order_by=updated_at/.test(c[3])).length
  const many = (count: number, every: number) =>
    Array.from({ length: count }, (_, i) => item(i + 1, i % every === 0 ? ['factory:gate'] : ['bug'], { updated_at: at(5000 - i) }))
  const sparse: string[][] = []
  assert.deepEqual(numbers((await read(many(250, 60), null, sparse)).topics), [1, 61, 121, 181, 241])
  assert.equal(pagesRead(sparse), 3)
  const full: string[][] = []
  assert.deepEqual(numbers((await read(many(250, 1), null, full)).topics), Array.from({ length: 50 }, (_, i) => i + 1))
  assert.equal(pagesRead(full), 1, 'stops once it has 50')
  const long: string[][] = []
  assert.deepEqual(numbers((await read(many(1101, 1100), null, long)).topics), [1], 'the 1101st is past 10 pages')
  assert.equal(pagesRead(long), 10)
  // Issue 91 was pushed to the second page by another one that changed between the two calls.
  const items = many(150, 30)
  const moving = async (args: string[]) => {
    const out = await fakeGlab(items)(args)
    return /updated_at.*&page=2$/.test(args[3]) ? JSON.stringify([items[90], ...JSON.parse(out)]) : out
  }
  assert.deepEqual(numbers((await readGitLab(moving, URL_, REPO)).data.repository?.topics), [1, 31, 61, 91, 121])
})

test('AC9: reads the other lists, each with its labels, order and size', async () => {
  const closed = (iid: number, labels: string[], minute: number) => item(iid, labels, { state: 'closed', updated_at: at(minute), closed_at: at(minute) })
  const range = <T>(n: number, of: (i: number) => T) => Array.from({ length: n }, (_, i) => of(i))
  const list = await read([
    ...range(8, (i) => closed(100 + i, ['factory:in-progress'], 10 + 2 * i)),
    ...range(8, (i) => closed(200 + i, ['factory:ready-to-release'], 11 + 2 * i)),
    closed(300, ['factory:in-progress', 'factory:ready-to-release'], 99),
    ...range(7, (i) => closed(400 + i, ['factory:released'], 10 + i)),
    ...range(60, (i) => item(500 + i, ['support'], { created_at: at(i) }))
  ])
  assert.deepEqual(numbers(list.releasing), [300, 207, 107, 206, 106, 205, 105, 204, 104, 203])
  assert.deepEqual(numbers(list.shipped), [406, 405, 404, 403, 402])
  assert.equal(list.inbox.nodes.length, 50)
  assert.deepEqual(numbers(list.everything), range(50, (i) => 559 - i))
})

test('AC10: every call is a GET of the project, on the instance', async () => {
  const calls: string[][] = []
  await read([item(3, ['factory:gate'], { mrs: [mr(30, 'opened')] }), item(4, ['factory:released'], { state: 'closed' })], '', calls)
  for (const c of calls) {
    assert.deepEqual(c.slice(0, 3), ['api', '--hostname', 'gitlab.example.com:8443'])
    assert.equal(c.length, 4)
    assert.ok(c[3].startsWith(API), c[3])
  }
  const issues = (query: string) => `/issues?state=${query}&page=1`
  const all = 'per_page=100&page=1'
  assert.deepEqual(calls.map((c) => c[3].slice(API.length)).sort(), [
    '',
    '/repository/files/.factory%2Fproject.yaml?ref=trunk',
    issues('opened&order_by=updated_at&sort=desc&per_page=100'),
    issues('closed&labels=factory%3Ain-progress&order_by=updated_at&sort=desc&per_page=10'),
    issues('closed&labels=factory%3Aready-to-release&order_by=updated_at&sort=desc&per_page=10'),
    issues('closed&labels=factory%3Areleased&order_by=updated_at&sort=desc&per_page=5'),
    issues('opened&labels=support&order_by=created_at&sort=desc&per_page=50'),
    issues('opened&order_by=created_at&sort=desc&per_page=50'),
    `/issues/3/resource_label_events?${all}`,
    `/issues/3/notes?sort=desc&order_by=created_at&${all}`,
    `/issues/3/closed_by?${all}`,
    '/merge_requests/30',
    `/merge_requests/30/diffs?${all}`,
    `/issues/4/notes?sort=desc&order_by=created_at&${all}`
  ].sort())
})

const env = { BOARD_FORGE: 'gitlab', BOARD_REPO: REPO, BOARD_FORGE_URL: URL_ }

test('AC11, AC17, AC18: each answer names the forge; a failed read says why, and the next one brings the board back', async () => {
  const source = settings(env)
  if ('exit' in source) return assert.fail(source.message)
  assert.deepEqual(source, { repo: REPO, forge: FORGE })
  assert.deepEqual(failure(source, 'Reading the line…'), { state: 'error', repo: REPO, forge: FORGE, message: 'Reading the line…' })
  const good = fakeGlab([item(3, ['factory:gate'])])
  const board = await gitlabBoard(REPO, FORGE, NOW, good)
  const served = (run: typeof good) => answerOf(source, () => gitlabBoard(REPO, FORGE, NOW, run))
  assert.deepEqual(await served(good), { state: 'ok', ...board, forge: FORGE })
  const message = 'glab: 404 Project Not Found (HTTP 404)'
  assert.deepEqual(await served(failing(API, message)), { state: 'error', repo: REPO, forge: FORGE, message })
  assert.deepEqual(await served(failing(API, 'x'.repeat(300))), { state: 'error', repo: REPO, forge: FORGE, message: 'x'.repeat(200) })
  assert.deepEqual(await served(good), { state: 'ok', ...board, forge: FORGE })
})

test('AC2: on GitHub the settings and the answers are those of before, with no forge', async () => {
  const source = settings({ BOARD_REPO: 'acme/shop', BOARD_FORGE_URL: URL_ })
  assert.deepEqual(source, { repo: 'acme/shop' })
  assert.deepEqual(settings({ BOARD_REPO: 'acme/shop', BOARD_FORGE: '' }), { repo: 'acme/shop' })
  for (const BOARD_REPO of [undefined, 'shop', REPO]) assert.deepEqual(settings({ BOARD_REPO }), { exit: 2, message: 'Set BOARD_REPO=owner/name' })
  const board = buildBoard('acme/shop', answer([]), NOW)
  assert.ok(!('forge' in (await answerOf({ repo: 'acme/shop' }, async () => board))))
  assert.deepEqual(Object.keys(failure({ repo: 'acme/shop' }, 'no\nmore')), ['state', 'repo', 'message'])
})

test('AC17: refuses to start on a bad project, instance or forge', () => {
  const refused = { exit: 2, message: 'Set BOARD_REPO=group/project and BOARD_FORGE_URL=https://<host>[:<port>][/<path>]' }
  for (const BOARD_REPO of ['a/b', 'a_1/b.c/d-e/.f']) assert.ok(!('exit' in settings({ ...env, BOARD_REPO })), BOARD_REPO)
  for (const BOARD_REPO of [undefined, '', 'shop', '/a/b', 'a/b/', 'a//b', 'a/./b', '../b', 'a/-b', 'a/b c', 'a/b?c', 'a/é', 'a/b\n'])
    assert.deepEqual(settings({ ...env, BOARD_REPO }), refused, BOARD_REPO)
  for (const BOARD_FORGE_URL of ['https://gitlab.com', 'https://g.io:65535', 'https://g.io/a/~b_c.d-e']) assert.ok(!('exit' in settings({ ...env, BOARD_FORGE_URL })), BOARD_FORGE_URL)
  for (const BOARD_FORGE_URL of [
    undefined, '', 'http://g.io', 'https://', 'https://u@g.io', 'https://g.io/', 'https://g.io/a/', 'https://g.io//a', 'https://g.io?q', 'https://g.io#f',
    'https://g.io/a b', 'https://g.io:0', 'https://g.io:080', 'https://g.io:65536', 'https://g.io:', 'https://g_h.io', 'https://g.io\n'
  ])
    assert.deepEqual(settings({ ...env, BOARD_FORGE_URL }), refused, BOARD_FORGE_URL)
  for (const BOARD_FORGE of ['github', 'GitLab', 'gitea']) assert.deepEqual(settings({ ...env, BOARD_FORGE }), refused, BOARD_FORGE)
})

test('reads never pile up: a tick is skipped while one runs', async () => {
  let started = 0
  let end = () => {}
  const tick = oneAtATime(() => { started++; return new Promise<void>((done) => { end = done }) })
  const first = tick()
  void tick()
  assert.equal(started, 1)
  end()
  await first
  void tick()
  assert.equal(started, 2)
})

type Sys = NonNullable<Parameters<typeof glab>[1]>
/** Runs `glab` on a machine that has these files; it ends with `error` and `stderr`. */
async function start(files: string[], error: Error | null = null, stderr = '') {
  const started: unknown[] = []
  const execFile: Sys['execFile'] = (bin, args, options, done) => {
    started.push(bin, args, options)
    done(error, 'out', stderr)
    return undefined
  }
  const result = await glab(['api', 'x'], { existsSync: (p) => files.includes(p), execFile }).catch((e: Error) => e.message)
  return { started, result }
}

test('AC12: starts the first glab there is, with a time and an output limit', async () => {
  const [brew, local, usr] = ['/opt/homebrew/bin/glab', '/usr/local/bin/glab', '/usr/bin/glab']
  for (const [files, bin] of [[[usr, local, brew], brew], [[usr, local], local], [[usr], usr], [[], 'glab']] as const) {
    const { started, result } = await start([...files])
    assert.deepEqual(started, [bin, ['api', 'x'], { timeout: 20_000, maxBuffer: 8 * 1024 * 1024 }])
    assert.equal(result, 'out')
  }
})

test("AC18: a failure is glab's own message, on one line", async () => {
  const failed = async (stderr: string, error = 'Command failed: glab api x\n') => (await start([], new Error(error), stderr)).result
  assert.equal(await failed('', 'spawn glab ENOENT'), 'spawn glab ENOENT')
  assert.equal(await failed('glab: 401 Unauthorized (HTTP 401)\n'), 'glab: 401 Unauthorized (HTTP 401)')
  assert.equal(await failed('\n   ERROR  \n\n  Get "https://g.io/x": tls: failed to verify\n  certificate: ERROR 1  \n\n'), 'Get "https://g.io/x": tls: failed to verify certificate: ERROR 1')
  assert.equal(await failed(' \n ERROR\n'), 'Command failed: glab api x')
})
