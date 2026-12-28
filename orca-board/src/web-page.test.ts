// The web page (specs/142-web-board-look.md): what it draws, lets through and keeps. No browser: the
// page is drawn by src/page.ts on a stand-in for the document. The criteria (AC) are those of that spec.
import { assert, test } from 'orca/testing'
import { closeFloor, connection, languageFor, memory, press, pressFloor, readOnly, startUi, unfolded } from '../web/page'
import { buildBoard } from './board'
import { answer, issue, labeled, NOW } from './fixtures'
import { FORGE, page as gitlabPage } from './gitlab-fixtures'
import type { LiveView } from './live'
import { pageOn } from './page'
import type { BoardAnswer, Forge } from './protocol'
import type { FullQuestion, Ui } from './view'
import { speak, t } from './words'

const FORGES: [string, Forge | undefined][] = [['GitHub', undefined], ['GitLab', FORGE]]
const at = (n: number, forge?: Forge) => (forge ? gitlabPage('issues', n) : `https://github.com/acme/shop/issues/${n}`)

/** A board with every kind of topic; `text` is written wherever a person or a bot can write. */
function boardOf(forge?: Forge, text = '', language = ''): BoardAnswer & { state: 'ok' } {
  const one = (n: number, labels: string[], extra = {}) => issue(n, labels, { title: `Topic ${n} ${text}`, url: at(n, forge), ...extra })
  const pr = { number: 30, url: forge ? gitlabPage('merge_requests', 30) : 'https://github.com/acme/shop/pull/30', state: 'OPEN' as const, isDraft: false, additions: 1, deletions: 2, statusCheckRollup: null }
  const built = buildBoard('acme/shop', answer([
    one(1, ['factory:needs-human', 'factory:gate'], { comments: { nodes: [{ body: `**Rule:** r · **Question:** THE-LINE ${text}`, createdAt: '2026-12-13T09:00:00Z' }] } }),
    one(2, ['factory:ready-for-dev', 'factory:in-progress'], { timelineItems: { nodes: [labeled('factory:ready-for-dev', '2026-12-13T11:00:00Z')] }, closedByPullRequestsReferences: { nodes: [pr] } }),
    one(3, ['factory:intake', 'factory:blocked'], { body: 'Depends on #2' })
  ], {
    ...(language && { profile: { text: `language: ${language}\n` } }),
    shipped: { nodes: [{ number: 4, title: `Topic 4 ${text}`, url: at(4, forge), closedAt: '2026-12-13T11:30:00Z', comments: { nodes: [] } }] },
    everything: { nodes: [5, 6].map((n) => ({ number: n, title: `Topic ${n} ${text}`, url: at(n, forge), createdAt: '2026-12-13T09:00:00Z', author: { login: text || 'ann' }, labels: { nodes: [] } })) }
  }), NOW)
  return { state: 'ok', ...built, ...(forge && { forge }) }
}
const working: LiveView = { state: 'ok', jobs: [{ bot: 'dev', topic: 2, since: NOW - 300_000, tool: 'Bash' }], last: { dev: { text: 'Pushed the fix.', at: NOW - 60_000 } } }

function store(from: Record<string, string> = {}) {
  const data = { ...from }
  return { data, kept: memory(() => ({ getItem: (k) => data[k] ?? null, setItem: (k, v) => void (data[k] = v) })) }
}
const start = (from?: Record<string, string>): Ui => startUi(store(from).kept, NOW)

/** What the page and the open floor hold, once src/page.ts has put it there. */
function drawn(board: BoardAnswer | null, ui: Ui, live: LiveView | null = null, clean = true) {
  const doc = { activeElement: null }
  const root = { ownerDocument: doc, innerHTML: '', dataset: {} as Record<string, string>, querySelector: () => null }
  const drawer = { innerHTML: '', contains: () => false }
  const stage = { root: { contains: () => false }, drawer, show: () => undefined }
  const forge = board && board.state !== 'no-repo' ? board.forge : undefined
  pageOn(root as never, stage as never, clean ? (html) => readOnly(html, forge) : undefined).draw(board, NOW, ui, live)
  return { page: root.innerHTML, room: drawer.innerHTML, all: root.innerHTML + drawer.innerHTML }
}
const inFrench = <T>(job: () => T): T => {
  speak('fr')
  try {
    return job()
  } finally {
    speak('en')
  }
}
/** A press on an element that has these `data-` attributes. */
const on = (dataset: Record<string, string>) => (selector: string) => {
  const key = selector.slice('[data-'.length, -1).replace(/-(\w)/g, (_, c: string) => c.toUpperCase())
  return key in dataset ? { dataset } : null
}
const pressed = (ui: Ui, dataset: Record<string, string>, kept = store().kept) => {
  const done = press(ui, on(dataset), kept, NOW)
  if (!done) throw new Error('nothing happened')
  return done.ui
}

test('#142 AC2: starts on the building, or on the view chosen last, and keeps a new choice', () => {
  assert.equal(start().view, 'building')
  assert.equal(start({ 'squad-board.view': 'cellar' }).view, 'building')
  assert.equal(start({ 'squad-board.view': 'list' }).view, 'list')
  const s = store()
  let ui = startUi(s.kept, NOW)
  for (const view of ['list', 'building']) {
    ui = pressed(ui, { view }, s.kept)
    assert.deepEqual([ui.view, s.data['squad-board.view']], [view, view])
  }
})

test('#142 AC2: both views have the one-line top bar; no floor is open and what shipped is folded', () => {
  for (const view of ['building', 'list']) {
    // The last visit was before topic 4 shipped.
    const ui = start({ 'squad-board.view': view, 'squad-board.seenAt': String(NOW - 7200_000) })
    const { page, room } = drawn(boardOf(), ui)
    assert.ok(page.includes('<header class="top bar">') && page.includes('data-view="building"') && page.includes('data-view="list"'), view)
    assert.ok(!page.includes('class="status"'), view)
    assert.ok(page.includes('Topic 4') && page.includes('data-shipped>') && !page.includes('data-shipped open'), view)
    assert.equal(ui.floor, null)
    assert.equal(room, '')
    assert.equal(page.includes('data-stage'), view === 'building')
  }
})

test('#142 AC2: without storage, the defaults apply and nothing fails', () => {
  const refused = memory(() => { throw new Error('SecurityError') })
  const full = memory(() => ({ getItem: () => null, setItem: () => { throw new Error('QuotaExceededError') } }))
  for (const kept of [refused, full]) {
    const ui = startUi(kept, NOW)
    assert.deepEqual([ui.view, ui.floor, ui.shippedOpen, ui.seenAt], ['building', null, false, NOW])
    assert.equal(pressed(ui, { view: 'list' }, kept).view, 'list')
    assert.equal(pressed(ui, { seen: '' }, kept).seenAt, NOW)
    assert.equal(languageFor(boardOf(undefined, '', 'fr'), kept), 'fr')
  }
})

test('#142 AC3: an open floor shows its bots, what each does and last wrote, then its topics and links', () => {
  for (const [name, forge] of FORGES) {
    const { room } = drawn(boardOf(forge), { ...start(), floor: 'dev' }, working)
    const order = ['data-face="dev"', 'writes the code of #2, for 5 min (running a command)', 'Pushed the fix.', 'Topic 2', `href="${at(2, forge)}"`, forge ? 'MR #30' : 'PR #30']
    const places = order.map((text) => room.indexOf(text))
    assert.ok(places.every((p, i) => p > (places[i - 1] ?? -1)), `${name}: ${places}`)
    assert.ok(room.includes('data-floor-close'), name)
    const spec = drawn(boardOf(forge), { ...start(), floor: 'spec' }, working).room
    assert.ok(spec.includes('data-face="spec"') && spec.includes('data-face="spec-review"'), name)
  }
})

test('#142 AC3: the open floor, its close button and Escape close it', () => {
  const open = pressFloor(start(), 'dev')
  assert.equal(open.floor, 'dev')
  assert.equal(pressFloor(open, 'spec').floor, 'spec')
  assert.equal(pressFloor(open, 'dev').floor, null)
  assert.equal(pressed(open, { floorClose: '' }).floor, null)
  assert.deepEqual([closeFloor(open)?.ui.floor, closeFloor(open)?.floor], [null, 'dev']) // Escape
  assert.equal(closeFloor(start()), null)
})

test('#142 AC4: made-up HTML goes through the allow-list', () => {
  for (const html of [
    '<button data-approve="9">x</button>',
    '<button>x</button>',
    '<button type="button" class="btn">x</button>',
    '<button data-toggle="9" data-approve>x</button>',
    "<button data-toggle='9' DATA-APPROVE='1'>x</button>",
    '<BUTTON data-approve="9">x</BUTTON>',
    '<button data-approve><button data-toggle="1">x</button></button>',
    '<button data-approve>never closed',
    '<a href="https://github.com/a/b">x</a>',
    '<a href="https://github.com/a/b" data-external data-go>x</a>',
    '<form data-repo-form><button data-toggle="1">x</button></form>',
    '<form><form></form>x</form>',
    '<select><option>x</option></select>',
    '<textarea>x</textarea>',
    '<input data-toggle="1">'
  ])
    assert.equal(readOnly(`<p>a</p>${html}`), '<p>a</p>', html)
  assert.equal(readOnly('<input name="x"><p>b</p>'), '<p>b</p>', 'an input holds nothing')
  for (const data of ['view="list"', 'floor-close', 'goto="1"', 'toggle="1"', 'outside', 'seen', 'refresh']) {
    const html = `<button type="button" data-${data} aria-label="a > b">x</button>`
    assert.equal(readOnly(html), html)
  }
  // What is not written as the drawing writes it is text.
  assert.equal(readOnly('<button data-approve="9"/x>y'), '&lt;button data-approve="9"/x>y')
  assert.equal(readOnly('a < b <!-- c -->'), 'a &lt; b &lt;!-- c -->')
  assert.ok(!readOnly(`<a class='x" onclick="y' href="https://github.com/a" data-external>x</a>`).includes('" onclick="'))
})

test('#142 AC4: every state of the page, on both forges, keeps only the buttons and links that show something', () => {
  const allowed = /^data-(view|floor-close|goto|toggle|outside|seen|refresh)$/
  const moved = (b: BoardAnswer & { state: 'ok' }) => ({ ...b, stations: b.stations.map((s) => ({ ...s, cards: s.cards.map((c) => ({ ...c, moved: { from: 'new', at: NOW } })) })) })
  const seen = new Set<string>()
  let before = ''
  for (const [name, forge] of FORGES) {
    const base = { ...start(), seenAt: NOW - 1, open: [1, 2], questions: { 1: { text: 'Go?', comment: '**Question:** Go?', rule: 'r' } } }
    const states: [BoardAnswer, Ui][] = [
      ...['roof', 'intake', 'spec', 'gate', 'tests', 'dev', 'review', 'release', 'machines', null].map((floor): [BoardAnswer, Ui] => [moved(boardOf(forge)), { ...base, floor }]),
      [moved(boardOf(forge)), { ...base, view: 'list' }],
      [moved(boardOf(forge)), { ...base, view: 'list', outsideOpen: true, bringError: 'x' }],
      [moved(boardOf(forge)), { ...base, outsideOpen: true }],
      [{ state: 'error', repo: 'acme/shop', message: 'no', ...(forge && { forge }) }, base]
    ]
    for (const [board, ui] of states) {
      before += drawn(board, ui, working, false).all
      const { all } = drawn(board, ui, working)
      assert.ok(!/<(form|input|select|textarea)/.test(all), name)
      for (const [, tag, attributes] of all.matchAll(/<(button|a)\b((?:"[^"]*"|[^">])*)>/g)) {
        const data = [...attributes.replace(/"[^"]*"/g, '').matchAll(/\bdata-[\w-]+/g)].map((m) => m[0])
        if (tag === 'a') assert.deepEqual(data, ['data-external'], attributes)
        else assert.ok(data.length > 0 && data.every((d) => allowed.test(d)), attributes)
        data.forEach((d) => seen.add(d))
      }
    }
  }
  assert.equal(seen.size, 8, `each one was drawn: ${[...seen]}`)
  // And the shared drawing did hold what was taken away.
  for (const gone of ['data-open-bot', 'data-bring', 'data-change-repo', '<form', '<input']) assert.ok(before.includes(gone), gone)
})

test('#142 AC6: speaks the language of the board, and keeps it for when there is none', () => {
  const s = store()
  assert.equal(languageFor(null, s.kept), 'en')
  assert.equal(languageFor(boardOf(undefined, '', 'fr'), s.kept), 'fr')
  assert.equal(s.data['squad-board.language'], 'fr')
  assert.equal(languageFor(null, s.kept), 'fr')
  const error = { state: 'error' as const, repo: 'acme/shop', message: 'glab: 401 Unauthorized (HTTP 401)' }
  assert.equal(languageFor(error, s.kept), 'fr')
  inFrench(() => {
    const page = drawn(boardOf(undefined, '', 'fr'), start(), { state: 'none' }).page
    for (const text of ['Immeuble', 'En attente de toi', 'Lecture de la question…', "Pas d'activité en direct\u00a0: le serveur de la squad n&#39;a pas répondu. Voici ce que dit GitHub."]) assert.ok(page.includes(text), text)
    const failed = drawn(error, start()).page
    assert.ok(failed.includes('Impossible de lire GitHub.') && failed.includes(error.message), 'what the command says is as written')
  })
  assert.equal(languageFor(boardOf(), s.kept), 'en')
  assert.equal(s.data['squad-board.language'], 'en')
  assert.ok(drawn(boardOf(), start()).page.includes('Waiting for you'))
})

test('#142 AC6: the new words, in both languages', () => {
  const pairs = [
    ['The text on {forge}', 'Le texte sur {forge}'],
    ['The question could not be read here. Read it on {forge}.', "La question n'a pas pu être lue ici. Lis-la sur {forge}."],
    ["Live from the squad's server. Press a floor to look inside.", "En direct du serveur de la squad. Touche un étage pour voir l'intérieur."],
    ["the squad's server did not answer", "le serveur de la squad n'a pas répondu"]
  ] as const
  for (const [en, fr] of pairs) {
    assert.equal(t(en), en)
    assert.equal(inFrench(() => t(en)), fr)
  }
})

test('#142 AC9: the page says which bot works, on what and since when, or that the server did not answer', () => {
  for (const [name, forge] of FORGES) {
    const ui = { ...start(), floor: 'dev' }
    const live = drawn(boardOf(forge), ui, working)
    assert.ok(live.page.includes("Live from the squad's server. Press a floor to look inside.") && live.room.includes('writes the code of #2, for 5 min'), name)
    const none = drawn(boardOf(forge), ui, { state: 'none' })
    assert.ok(none.page.replace(/&#39;/g, "'").includes(`No live activity: the squad's server did not answer. Showing what ${name} says.`), name)
    assert.ok(none.page.includes('data-stage') && none.room.includes('writes the code of #2<'), `${name}: the building, from the forge alone`)
  }
})

test('#142 AC10: connected while shown, not while hidden, and again 5 s after a lost connection', () => {
  const log: string[] = []
  let lose = () => {}
  let timer: { job: () => void; ms: number } | null = null
  const c = connection(
    (lost) => { log.push('open'); lose = lost; return () => log.push('close') },
    (job, ms) => { timer = { job, ms }; return () => (timer = null) }
  )
  const wait = () => timer as { job: () => void; ms: number } | null
  c.shown(false)
  assert.deepEqual(log, [])
  c.shown(true)
  c.shown(false)
  assert.deepEqual(log.splice(0), ['open', 'close'])
  c.shown(true)
  lose()
  assert.deepEqual([log.splice(0), wait()?.ms], [['open', 'close'], 5000])
  wait()?.job()
  assert.deepEqual(log.splice(0), ['open'])
  lose()
  c.shown(false)
  assert.deepEqual([log.splice(0), wait()], [['close'], null], 'no retry while hidden')
  c.shown(true)
  lose()
  c.shown(true)
  assert.deepEqual([log.splice(0), wait()], [['open', 'close', 'open'], null], 'at once when shown, and one connection only')
})

test('#142 AC13: shows the question in full, then where to answer, in both views and on both forges', () => {
  const long = `**Question:** Ship it?\n\n${'All of it. '.repeat(60)}THE-END`
  for (const [name, forge] of FORGES)
    for (const view of ['building', 'list'] as const) {
      const show = (questions: Record<number, FullQuestion>, more: Partial<Ui> = {}) => drawn(boardOf(forge), { ...start(), view, questions, ...more }).page
      const html = show({ 1: { text: long, rule: 'product' } })
      const where = 'Answer gatekeeper in Orca, under Needs you, or add <code>human:go</code> or <code>human:no-go</code> on the issue.'
      assert.ok(html.indexOf('THE-END') > 0 && html.indexOf('THE-END') < html.indexOf(where) && html.indexOf(where) < html.indexOf(`See on ${name}`), `${name}, ${view}`)
      assert.ok(html.includes(`href="${at(1, forge)}"`) && html.includes('rule product'))
      assert.equal(show({ 1: { text: long, rule: null } }, { open: [1] }).split(where).length, 2, 'said once, details open or not')
      assert.ok(show({}).includes('Reading the question…'))
      const failed = show({ 1: null })
      assert.ok(failed.includes(`The question could not be read here. Read it on ${name}.`) && failed.includes(where))
      for (const page of [html, show({}), failed]) assert.ok(!page.includes('THE-LINE'), 'never the line nobody checked')
    }
})

test('#142 AC13: a fold the owner opened stays open when the page is drawn again', () => {
  const ui: Ui = { ...start(), questions: { 1: { text: 'Go ?', comment: 'Go?', rule: null } } }
  assert.ok(drawn(boardOf(), ui).page.includes('data-fold="1"><summary>The text on GitHub</summary>'))
  const open = unfolded(ui, { dataset: { fold: '1' }, open: true })
  assert.ok(drawn(boardOf(), open).page.includes('data-fold="1" open>'))
  assert.deepEqual(unfolded(open, { dataset: { fold: '1' }, open: true }).folds, [1], 'drawn open: said again by the browser')
  assert.deepEqual(unfolded(open, { dataset: { fold: '1' }, open: false }).folds, [])
  assert.equal(unfolded(ui, { dataset: { shipped: '' }, open: true }).shippedOpen, true)
})

test('#142 AC18: nothing written on the forge or by a bot makes a tag or a link', () => {
  const bad = '<img src=x onerror=alert(1)> [a](javascript:alert(1)) [b](https://evil.example/)'
  for (const [name, forge] of FORGES) {
    const good = `[c](${at(7, forge)})`
    const live: LiveView = { state: 'ok', jobs: [], last: { dev: { text: bad, at: NOW } } }
    const questions = { 1: { text: `Orca ${bad} ${good}`, comment: `Forge ${bad}`, rule: bad } }
    const all = (['building', 'list'] as const).map((view) => drawn(boardOf(forge, bad), { ...start(), view, floor: 'dev', open: [1, 2], outsideOpen: true, questions }, live).all).join('')
    assert.ok(all.includes('Orca &lt;img') && all.includes('Forge &lt;img') && all.includes('Topic 2 &lt;img') && all.includes('class="said"'), name)
    assert.ok(!all.includes('<img src=x') && !/<[^>]*(onerror|javascript:|evil\.example)/.test(all.replace(/"[^"]*"/g, (v) => (/^"(https?|javascript):/.test(v) ? v : '""'))), name)
    const links = [...all.matchAll(/<a\b[^>]*>/g)].map((m) => m[0])
    assert.ok(links.some((l) => l.includes(at(7, forge))), name)
    for (const link of links) {
      assert.ok(link.includes(`href="${forge ? `${forge.url}/` : 'https://github.com/'}`), link)
      assert.ok(link.includes('target="_blank" rel="noopener"'), link)
    }
  }
  // A link to anywhere else is text, even when the forge's own answer gave it.
  assert.equal(readOnly('<a class="row" href="https://evil.example/" data-external><b>t</b></a><p>u</p>'), '<span class="row"><b>t</b></span><p>u</p>')
  assert.equal(readOnly('<a href="https://github.com/a" data-external>t</a>', FORGE), '<span>t</span>')
})
