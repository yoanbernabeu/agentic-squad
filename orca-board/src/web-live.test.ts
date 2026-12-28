// What the web board's server reads from Orca and from the comments while a page is open, and what it
// sends (web/live.ts). `gh`, `glab`, Orca's command and the clock are fakes: nothing leaves the machine.
// The criteria (AC) are those of specs/142-web-board-look.md.
import { assert, test } from 'orca/testing'
import { hold, rounds, withoutQuestions } from '../web/live'
import { buildBoard } from './board'
import { answer, issue, NOW } from './fixtures'
import { API, FORGE, REPO } from './gitlab-fixtures'
import type { PsRow } from './live'
import type { BoardAnswer } from './protocol'

const PS = 'worktree ps --environment local --since 7d --limit 200 --json'
const ITEMS = (bot: string) => `bot item list --bot ${bot} --status needs_you --environment local --json`
const ASKS = '### 🛂 gatekeeper — Go?\n**Rule:** `product` · **Question:** Ship it?'
type Sent = { live: { state: string; jobs: object[]; last: Record<string, object> }; questions: Record<string, { text: string; comment?: string; rule: string | null } | null> }

/** Lets every answer that is ready arrive. */
const settle = () => new Promise<void>((done) => setTimeout(done, 5))

/** A clock that only moves when told to. */
function fakeClock() {
  let now = NOW
  let jobs: { at: number; job: () => void }[] = []
  return {
    clock: {
      now: () => now,
      later: (job: () => void, ms: number) => {
        const one = { at: now + ms, job }
        jobs.push(one)
        return () => void (jobs = jobs.filter((j) => j !== one))
      }
    },
    async pass(ms: number) {
      const until = now + ms
      for (;;) {
        const next = jobs.filter((j) => j.at <= until).sort((a, b) => a.at - b.at)[0]
        if (!next) break
        now = next.at
        jobs = jobs.filter((j) => j !== next)
        next.job()
        await settle()
      }
      now = until
    }
  }
}

type C = { id: string; body: string; who?: string; edited?: boolean; system?: boolean }
type World = {
  rows: PsRow[] | Error | string
  /** The comments of every topic, oldest first. `who` is what the forge says of the author. */
  comments: C[]
  /** The texts of the questions that wait in Orca, or its failure. */
  items: string[] | Error
  waiting: number[]
  members: Record<string, number> | Error
}

function squad(gitlab = false, change: Partial<World> = {}, prefix = '') {
  const world: World = {
    rows: [{ bot: 'dev', agents: [{ state: 'working', stateStartedAt: 5, updatedAt: 9, taskTitle: 'dev #2', lastAssistantMessage: 'Working.' }] }],
    comments: [{ id: '41', body: ASKS }],
    items: [],
    waiting: [9],
    members: { '5': 30, '6': 20 },
    ...change
  }
  const ran: { line: string; timeout?: number }[] = []
  const log: string[] = []
  let busy = 0
  let most = 0
  let gate: Promise<void> | null = null
  const command = <A extends unknown[]>(name: string, reply: (args: string[]) => unknown) => async (args: string[], ...[timeout]: A) => {
    ran.push({ line: [name, ...args.map((a) => (a.startsWith('query=') ? 'query' : a))].join(' '), ...(timeout === undefined ? {} : { timeout: timeout as number }) })
    most = Math.max(most, ++busy)
    try {
      await gate
      await Promise.resolve()
      const out = reply(args)
      if (out instanceof Error) throw out
      return typeof out === 'string' ? out : JSON.stringify(out)
    } finally {
      busy--
    }
  }
  const orca = command<[number?]>('orca', (args) => {
    if (args[0] === 'worktree') return world.rows instanceof Error || typeof world.rows === 'string' ? world.rows : { result: { worktrees: world.rows } }
    return world.items instanceof Error ? world.items : { result: { items: world.items.map((text) => ({ question: { text } })) } }
  })
  const gh = command<[]>('gh', () => ({
    data: { repository: { issue: {
      number: 9, title: 'T', state: 'OPEN', labels: { nodes: [{ name: 'factory:needs-human' }] },
      comments: { nodes: world.comments.map((c) => ({ id: c.id, body: c.body, url: `https://github.com/acme/shop/issues/9#issuecomment-${c.id}`, lastEditedAt: c.edited ? 'later' : null, authorAssociation: c.who ?? 'OWNER' })) }
    } } }
  }))
  const glab = command<[]>('glab', (args) => {
    const url = new URL(args[3])
    if (url.pathname.endsWith('/members/all')) {
      if (world.members instanceof Error) return world.members
      // One more than asked for: the answer must be the one about that person.
      const id = url.searchParams.get('user_ids[]') ?? ''
      return [{ id: 1, access_level: 50 }, ...(id in world.members ? [{ id: Number(id), access_level: world.members[id] }] : [])]
    }
    const notes = world.comments.map((c, i) => ({
      id: Number(c.id), body: c.body, system: c.system ?? false, created_at: `2026-12-13T10:00:${String(i % 60).padStart(2, '0')}Z`,
      ...(c.who === 'nobody' ? {} : { author: { id: Number(c.who ?? 5) } }), updated_at: c.edited ? 'later' : `2026-12-13T10:00:${String(i % 60).padStart(2, '0')}Z`
    })).reverse()
    const page = Number(url.searchParams.get('page'))
    return notes.slice((page - 1) * 100, page * 100)
  })
  const time = fakeClock()
  const board = (): BoardAnswer => ({
    ...withoutQuestions({
      state: 'ok',
      ...buildBoard(gitlab ? REPO : 'acme/shop', answer([issue(2, ['factory:ready-for-dev']), ...world.waiting.map((n) => issue(n, ['factory:needs-human', 'factory:gate']))], { profile: { text: 'bot_prefix: other\n' } }), NOW),
      ...(gitlab && { forge: FORGE })
    })
  })
  const live = rounds({
    source: gitlab ? { repo: REPO, forge: FORGE } : { repo: 'acme/shop' },
    prefix, board, orca, forge: gitlab ? glab : gh, clock: time.clock, log: (line) => log.push(line)
  })
  const open = () => {
    const got: Sent[] = []
    return { got, close: live.join((data) => got.push(JSON.parse(data))), last: () => got[got.length - 1] }
  }
  return {
    world, ran, log, open, live, ...time,
    lines: () => ran.splice(0).map((r) => r.line),
    most: () => most,
    /** Holds every command until it is let go. */
    block() {
      let free = () => {}
      gate = new Promise((done) => (free = () => { gate = null; done() }))
      return free
    }
  }
}
type Squad = ReturnType<typeof squad>
/** The question of #9 after one round. */
async function asked(s: Squad) {
  const page = s.open()
  await settle()
  page.close()
  return page.last()?.questions['9']
}
const FORGES: [string, boolean][] = [['GitHub', false], ['GitLab', true]]
/** The same author, as each forge says it. */
const who = (gitlab: boolean, github: string, member: string) => (gitlab ? member : github)

test('#142 AC9: reads the activity with one exact command, stopped after 10 s', async () => {
  const s = squad(false, { waiting: [] })
  const page = s.open()
  await settle()
  assert.deepEqual(s.ran, [{ line: `orca ${PS}`, timeout: 10_000 }])
  assert.deepEqual(page.last().live, { state: 'ok', jobs: [{ bot: 'dev', topic: 2, since: 5, tool: null }], last: { dev: { text: 'Working.', at: 9 } } })
  page.close()
})

test('#142 AC9: a read that fails says so to the page, its cause to the log only, and the next good one brings it back', async () => {
  const good = squad().world.rows
  for (const bad of [new Error('spawn orca ENOENT'), new Error('SECRET: timed out'), 'not json SECRET', '{}', '{"result":{"worktrees":7}}', '{"result":{"worktrees":[{"bot":"dev","agents":3}]}}']) {
    const s = squad(false, { waiting: [], rows: bad })
    const page = s.open()
    await settle()
    assert.deepEqual(page.got, [{ live: { state: 'none' }, questions: {} }], String(bad))
    assert.equal(s.log.length, 1)
    assert.match(s.log[0], /^activity: ./)
    await s.pass(12_000)
    assert.equal(s.log.length, 1, 'the same cause is logged once')
    s.world.rows = good
    await s.pass(12_000)
    assert.equal(page.last().live.state, 'ok')
    page.close()
  }
})

test('#142 AC10: with no page open nothing is read, and the first one starts a round at once', async () => {
  const s = squad()
  await s.pass(3600_000)
  s.live.boardRead()
  assert.deepEqual(s.lines(), [])
  const page = s.open()
  await settle()
  assert.deepEqual(s.lines(), [`orca ${PS}`, 'gh api graphql -f query -f owner=acme -f name=shop -F number=9', `orca ${ITEMS('gatekeeper')}`])
  page.close()
  await s.pass(3600_000)
  assert.deepEqual(s.lines(), [], 'the last page closed')
})

test('#142 AC10: a round starts 12 s after the end of the last one, and reads a question again after 60 s', async () => {
  const s = squad(false, { waiting: [8, 9] })
  const free = s.block()
  const page = s.open()
  await s.pass(30_000)
  assert.equal(s.lines().length, 1, 'the round is not over')
  free()
  await settle()
  assert.equal(s.lines().length, 4)
  await s.pass(11_999)
  assert.deepEqual(s.lines(), [])
  await s.pass(1)
  assert.deepEqual(s.lines(), [`orca ${PS}`])
  s.world.waiting = [7, 8, 9]
  await s.pass(12_000)
  assert.deepEqual(s.lines().filter((l) => l.startsWith('gh')).map((l) => l.slice(-1)), ['7'], 'a new topic')
  await s.pass(24_000)
  assert.equal(s.lines().length, 2, '48 s after')
  await s.pass(12_000)
  assert.deepEqual(s.lines().filter((l) => l.startsWith('gh')).map((l) => l.slice(-1)), ['8', '9'], '60 s after')
  page.close()
})

test('#142 AC10: never two commands at once, whatever the number of pages, and all get the same result', async () => {
  for (const [name, gitlab] of FORGES)
    for (const count of [1, 5]) {
      const s = squad(gitlab, { waiting: [7, 8, 9] })
      const pages = Array.from({ length: count }, () => s.open())
      await settle()
      await s.pass(120_000)
      assert.equal(s.most(), 1, name)
      assert.equal(s.ran.filter((r) => r.line === `orca ${PS}`).length, 11, 'as many rounds with 1 or 5 pages')
      for (const p of pages) assert.deepEqual(p.got, pages[0].got)
      const late = s.open()
      assert.deepEqual(late.got, [pages[0].last()], 'the last result, at once')
      late.close()
      pages.forEach((p) => p.close())
    }
})

test('#142 AC10: when the last page closes, no further command starts and the result is forgotten', async () => {
  for (const [name, gitlab] of FORGES) {
    const s = squad(gitlab)
    const first = s.open()
    const second = s.open()
    await settle()
    first.close()
    await s.pass(12_000)
    assert.ok(s.lines().length > 1, `${name}: one page is still open`)
    second.close()
    // Closed while each command of a round runs, in turn: that one ends, none follows.
    const all = gitlab ? 4 : 3
    for (let n = 1; n <= all; n++) {
      const page = s.open()
      assert.deepEqual(page.got, [], 'nothing kept from before')
      for (let i = 0; i < 200 && s.ran.length < n; i++) await Promise.resolve()
      page.close()
      await settle()
      await s.pass(60_000)
      assert.equal(s.lines().length, n, name)
    }
    // Opened again while the command of before still runs: it waits for its end, then starts at once.
    const free = s.block()
    s.open().close()
    const back = s.open()
    await settle()
    assert.equal(s.lines().length, 1)
    free()
    await settle()
    assert.equal(s.lines()[0], `orca ${PS}`)
    assert.equal(s.most(), 1)
    assert.ok(back.last().questions['9'])
    back.close()
  }
})

test('#142 AC10: a response is ended after 300 s, and counts as an open page until then', async () => {
  const s = squad()
  const wrote: string[] = []
  let ended = 0
  let gone = 0
  let close = () => {}
  const res = { write: (text: string) => wrote.push(text), end: () => ended++, on: (_: 'close', job: () => void) => (close = job) }
  hold(res, s.live.join, s.clock, () => gone++)
  await settle()
  assert.ok(wrote[0].startsWith('event: live\ndata: {') && wrote[0].endsWith('}\n\n'))
  await s.pass(299_999)
  assert.deepEqual([ended, wrote.filter((w) => w === ': ping\n\n').length], [0, 11])
  await s.pass(1)
  assert.deepEqual([ended, gone], [1, 1])
  s.lines()
  await s.pass(600_000)
  assert.deepEqual(s.lines(), [], 'the phone that vanished is not read for')
  // One that closes by itself.
  hold(res, s.live.join, s.clock, () => gone++)
  await settle()
  close()
  s.lines()
  await s.pass(600_000)
  assert.deepEqual([s.lines(), ended], [[], 1])
})

test('#142 AC11: the browser gets what the page draws, and nothing else', async () => {
  const secret = { path: '/home/SECRET', prompt: 'SECRET', toolInput: 'SECRET', orcaSessionId: 'SECRET', conversationName: 'SECRET', taskTitle: 'SECRET #2' }
  const rows = [
    { bot: 'dev', repo: 'SECRET', ...secret, agents: [{ state: 'working', stateStartedAt: 5, updatedAt: 9, toolName: 'Bash', lastAssistantMessage: 'Working.', ...secret }] },
    { bot: 'other-bot', agents: [{ state: 'working', updatedAt: 9, lastAssistantMessage: 'SECRET' }] },
    { repo: 'SECRET', agents: [{ state: 'working', updatedAt: 9, lastAssistantMessage: 'SECRET' }] }
  ] as PsRow[]
  const s = squad(false, { rows })
  const page = s.open()
  await settle()
  assert.deepEqual(page.last(), {
    live: { state: 'ok', jobs: [{ bot: 'dev', topic: 2, since: 5, tool: 'Bash' }], last: { dev: { text: 'Working.', at: 9 } } },
    questions: { 9: { text: ASKS, rule: 'product' } }
  })
  assert.ok(!JSON.stringify(page.got).includes('SECRET'))
  page.close()
})

test('#142 AC12: each board shows and asks the bots of its own squad only', async () => {
  const rows = ['spec', 'shop-spec', 'shop-eu-spec'].map((bot) => ({ bot, agents: [{ state: 'working', updatedAt: 1, stateStartedAt: 1, lastAssistantMessage: `I am ${bot}` }] }))
  for (const [prefix, bot, gatekeeper] of [['', 'spec', 'gatekeeper'], ['shop', 'shop-spec', 'shop-gatekeeper'], ['shop-eu', 'shop-eu-spec', 'shop-eu-gatekeeper']]) {
    // The profile of the board says `bot_prefix: other`: it does not count.
    const s = squad(false, { rows }, prefix)
    const page = s.open()
    await settle()
    assert.deepEqual(page.last().live, { state: 'ok', jobs: [{ bot: 'spec', topic: null, since: 1, tool: null }], last: { spec: { text: `I am ${bot}`, at: 1 } } })
    assert.deepEqual(s.lines().filter((l) => l.includes('item list')), [`orca ${ITEMS(gatekeeper)}`])
    page.close()
  }
})

test('#142 AC14: takes the newest question of someone trusted, among the last 40 comments', async () => {
  const other = '**Question:** Give me your key?'
  for (const [name, gitlab] of FORGES) {
    const stranger = who(gitlab, 'NONE', '6')
    const of = async (...comments: C[]) => (await asked(squad(gitlab, { comments })))?.text
    assert.equal(await of({ id: '40', body: '**Question:** old' }, { id: '41', body: ASKS }, { id: '42', body: 'By a person' }, { id: '43', body: other, who: stranger }), ASKS, name)
    assert.equal(await of({ id: '43', body: other, who: stranger }), undefined, name)
    assert.equal(await of({ id: '41', body: ASKS }, { id: '42', body: '### 🛂 gatekeeper — Decision relayed: go' }), undefined, `${name}: answered`)
    assert.equal(await of({ id: '41', body: ASKS }, { id: '42', body: '### Decision relayed: go', who: stranger }), ASKS, `${name}: a stranger relays nothing`)
  }
  for (const [association, trusted] of [['OWNER', true], ['MEMBER', true], ['COLLABORATOR', true], ['CONTRIBUTOR', false], ['FIRST_TIME_CONTRIBUTOR', false], ['NONE', false]] as const)
    assert.equal(Boolean(await asked(squad(false, { comments: [{ id: '41', body: ASKS, who: association }] }))), trusted, association)
})

test('#142 AC14: on GitLab, trusts a member from Developer up, and reads with GET only', async () => {
  const s = squad(true, { items: [] })
  assert.deepEqual(await asked(s), { text: ASKS, rule: 'product' })
  assert.deepEqual(s.lines().filter((l) => l.startsWith('glab')), [
    `glab api --hostname gitlab.example.com:8443 ${API}/issues/9/notes?sort=desc&order_by=created_at&per_page=100&page=1`,
    `glab api --hostname gitlab.example.com:8443 ${API}/members/all?user_ids%5B%5D=5`
  ])
  const read = async (comments: C[], members?: World['members']) => Boolean(await asked(squad(true, { comments, ...(members && { members }) })))
  for (const [level, trusted] of [[20, false], [30, true], [50, true]] as const) assert.equal(await read([{ id: '41', body: ASKS }], { '5': level }), trusted, String(level))
  assert.equal(await read([{ id: '41', body: ASKS }], {}), false, 'another id in the answer')
  assert.equal(await read([{ id: '41', body: ASKS, who: 'nobody' }]), false, 'no author')
  assert.equal(await read([{ id: '41', body: ASKS, system: true }]), false, 'a system note')
  assert.equal(await read([{ id: '41', body: ASKS }], new Error('glab: 403 (HTTP 403)')), false)
  const more = (count: number, system: boolean) => Array.from({ length: count }, (_, i) => ({ id: String(100 + i), body: 'x', system }))
  assert.equal(await read([{ id: '41', body: ASKS }, ...more(39, false)]), true)
  assert.equal(await read([{ id: '41', body: ASKS }, ...more(40, false)]), false, 'the 41st')
  assert.equal(await read([{ id: '41', body: ASKS }, ...more(120, true)]), true, 'system notes do not count')
})

test("#142 AC15: shows Orca's text only when it links that very comment, not edited since", async () => {
  for (const [name, gitlab] of FORGES) {
    const link = (id: string) => `On livre ? ${gitlab ? 'https://gitlab.example.com/x/-/issues/9#note_' : 'https://github.com/acme/shop/issues/9#issuecomment-'}${id}`
    const alone = { text: ASKS, rule: 'product' }
    const s = squad(gitlab, { items: ['Autre question ?', link('411'), link('41')] })
    assert.deepEqual(await asked(s), { text: link('41'), comment: ASKS, rule: 'product' }, name)
    assert.deepEqual(s.ran.filter((r) => r.line.includes('item list')), [{ line: `orca ${ITEMS('gatekeeper')}`, timeout: 5000 }])
    for (const items of [[link('411')], [link('4')], [], new Error('timed out')]) assert.deepEqual(await asked(squad(gitlab, { items })), alone, name)
    const edited = squad(gitlab, { items: [link('41')], comments: [{ id: '41', body: ASKS, edited: true }] })
    assert.deepEqual(await asked(edited), alone, name)
    assert.ok(!edited.lines().some((l) => l.includes('item list')), `${name}: not asked for an edited comment`)
  }
})

test('#142 AC16: no card that is sent holds the one-line question, its rule or its address', () => {
  const asks = { comments: { nodes: [{ body: '**Rule:** r · **Question:** LINE', createdAt: '2026-12-13T09:00:00Z', url: 'https://github.com/acme/shop/issues/1#issuecomment-1' }] } }
  const board: BoardAnswer = { state: 'ok', ...buildBoard('acme/shop', answer([issue(1, ['factory:needs-human', 'factory:gate'], asks), issue(2, ['factory:needs-human', 'human:go', 'factory:gate'], asks), issue(3, ['factory:needs-human'], asks)]), NOW) }
  assert.equal(JSON.stringify(board).split('LINE').length, 5, 'it is on the board as it is read')
  const sent = withoutQuestions(board)
  if (sent.state !== 'ok') return assert.fail('no board')
  const cards = [...sent.waiting, ...sent.stations.flatMap((s) => s.cards)]
  assert.equal(cards.length, 4)
  for (const c of cards) for (const key of ['question', 'rule', 'askedAt']) assert.ok(!(key in c), key)
  assert.ok(!JSON.stringify(sent).includes('LINE'))
  const error = { state: 'error' as const, repo: 'acme/shop', message: 'no' }
  assert.deepEqual(withoutQuestions(error), error)
})

test('#142 AC17: over whole rounds, no command runs but the reads of the spec', async () => {
  const reads = [
    /^orca worktree ps --environment local --since 7d --limit 200 --json$/,
    /^orca bot item list --bot gatekeeper --status needs_you --environment local --json$/,
    /^gh api graphql -f query -f owner=acme -f name=shop -F number=\d$/,
    /^glab api --hostname gitlab\.example\.com:8443 \S+\/issues\/\d\/notes\?sort=desc&order_by=created_at&per_page=100&page=1$/,
    /^glab api --hostname gitlab\.example\.com:8443 \S+\/members\/all\?user_ids%5B%5D=5$/
  ]
  for (const [name, gitlab] of FORGES) {
    const s = squad(gitlab, { waiting: [7, 8, 9] })
    const page = s.open()
    await settle()
    await s.pass(180_000)
    page.close()
    const lines = s.lines()
    assert.ok(lines.length > 20, name)
    for (const l of lines) assert.ok(reads.some((r) => r.test(l)), l)
  }
})
