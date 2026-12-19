// Draws the board as HTML. Pure: the panel calls it on each answer and on each change of what the
// person chose to see (`Ui`), the tests call it directly.
// Everything that comes from GitHub (titles, comments, labels) is escaped: it is data written by
// anyone who can open an issue.
import { STATIONS, type Board, type Card, type Role, type Shipped, type Station } from './board'
import type { BoardAnswer } from './protocol'

const AMP = /[&<>"']/g
const ENTITIES: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }
export const esc = (value: unknown) => String(value ?? '').replace(AMP, (c) => ENTITIES[c])

/** Only GitHub pages open from the board. */
const safeUrl = (url: string) => (/^https:\/\/github\.com\//.test(url) ? url : '#')

/** "just now", "12 min", "3 h", "2 days": how long a topic has waited. */
export function duration(ms: number): string {
  const min = Math.floor(Math.max(0, ms) / 60_000)
  if (min < 1) return 'less than a minute'
  if (min < 60) return `${min} min`
  const h = Math.floor(min / 60)
  if (h < 24) return `${h} h`
  const d = Math.floor(h / 24)
  return d === 1 ? '1 day' : `${d} days`
}

const avatar = (bot: Role | null, size: 'xs' | 'sm' | 'lg', lit = false) =>
  bot
    ? `<span class="avatar ${size}${lit ? ' lit' : ''}"><img src="../assets/bots/${bot}.png" alt="" width="96" height="96"></span>`
    : ''

const link = (url: string, text: string, cls = '') =>
  `<a class="${cls}" href="${esc(safeUrl(url))}" data-external>${text}</a>`

function prChip(card: Card): string {
  const pr = card.pr
  if (!pr) return ''
  const state = { draft: 'draft', open: 'ready', merged: 'merged', closed: 'closed' }[pr.state]
  const checks =
    pr.checks === 'pass'
      ? '<span class="check pass" title="Checks pass">checks pass</span>'
      : pr.checks === 'fail'
        ? '<span class="check fail" title="Checks fail">checks fail</span>'
        : pr.checks === 'running'
          ? '<span class="check running" title="Checks running">checks running</span>'
          : ''
  return `<span class="chip pr">${link(pr.url, `PR #${pr.number}`)} ${state}</span>${checks ? `<span class="chip">${checks}</span>` : ''}<span class="chip diff"><ins>+${pr.additions}</ins> <del>−${pr.deletions}</del></span>`
}

function rounds(card: Card): string {
  const out: string[] = []
  if (card.specRounds > 0) out.push(`<span class="chip">spec round ${card.specRounds + 1}</span>`)
  if (card.reviewRounds > 0) out.push(`<span class="chip">review round ${card.reviewRounds + 1}</span>`)
  return out.join('')
}

/** What the person chose to see; the panel keeps it between two visits. */
export type Ui = {
  view: 'line' | 'bots'
  filter: 'all' | 'you' | 'wrong' | 'working'
  query: string
  /** Topics shown whole in a station drawn compact. */
  open: number[]
  shippedOpen: boolean
  /** Why bringing issues in failed, shown above them. */
  bringError?: string
  /** Moves after this time are marked (the panel's previous visit, or "Mark as seen"). */
  seenAt: number
}
export const DEFAULT_UI: Ui = { view: 'line', filter: 'all', query: '', open: [], shippedOpen: false, seenAt: 0 }

/** Past this many topics (those waiting for you aside), a station shows one line per topic. */
export const COMPACT_AFTER = 3

const FILTERS: { id: Ui['filter']; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'you', label: 'For me' },
  { id: 'wrong', label: 'Stuck or failing' },
  { id: 'working', label: 'At work' }
]

/** Whether a topic shows under the chosen filter and search. */
export function matches(card: Card, ui: Ui): boolean {
  if (ui.filter === 'you' && !card.needsYou) return false
  if (ui.filter === 'wrong' && card.flags.length === 0) return false
  if (ui.filter === 'working' && !card.working) return false
  const q = ui.query.trim().toLowerCase().replace(/^#/, '')
  if (!q) return true
  return String(card.number) === q || card.title.toLowerCase().includes(q)
}

const stationTitle = (id: string) => STATIONS.find((s) => s.id === id)?.title ?? id

/** "new", "from Review", "you answered": a move younger than the person's last look. */
function movedTag(card: Card, ui: Ui): string {
  const m = card.moved
  if (!m || m.at <= ui.seenAt) return ''
  const text =
    m.from === 'new' ? 'new' : m.from === 'asked' ? 'new question' : m.from === 'you' ? 'you answered' : m.from === 'off' ? 'back on the line' : `from ${stationTitle(m.from)}`
  return ` <span class="moved" title="Moved ${esc(text)}">${esc(text)}</span>`
}

const FLAG_TEXT: Record<Card['flags'][number], string> = { stuck: 'stuck', checks: 'checks fail', rounds: 'many rounds' }

const gateChip = (card: Card) =>
  card.gateCheck ? '<span class="chip gate" title="The gatekeeper checks it again before the release">gate check</span>' : ''

function flagChips(card: Card, now: number): string {
  return card.flags.includes('stuck')
    ? `<span class="chip flag">stuck here ${duration(now - card.since)}</span>`
    : ''
}

/** A topic on the line: a cardboard box with the bot whose turn it is. */
function box(card: Card, now: number, ui: Ui, collapsible = false): string {
  const who = card.decided
    ? `You said <strong>${card.decided === 'go' ? 'Go' : 'No-go'}</strong>: the gatekeeper relays it within 2 minutes`
    : card.bot
      ? card.working
        ? `<strong>${card.bot}</strong> is working on it`
        : `Waiting for <strong>${card.bot}</strong>`
      : 'Waiting'
  const chips = gateChip(card) + flagChips(card, now) + prChip(card) + rounds(card)
  return `<li class="box${card.working ? ' working' : ''}${card.flags.length ? ' wrong' : ''}" id="topic-${card.number}" tabindex="-1">
  ${avatar(card.bot, 'sm', card.working)}
  <div class="box-body">
    <p class="box-title">${link(card.url, `<span class="num">#${card.number}</span> ${esc(card.title)}`)}${movedTag(card, ui)}</p>
    <p class="box-who">${who}, for ${duration(now - card.since)}</p>
    ${chips ? `<p class="chips">${chips}</p>` : ''}
    ${card.lastStep ? `<p class="box-last">${esc(card.lastStep.text)}</p>` : ''}
  </div>
  ${collapsible ? `<button type="button" class="fold" data-toggle="${card.number}" aria-expanded="true" aria-label="Show #${card.number} on one line" title="One line"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 15l6-6 6 6"/></svg></button>` : ''}
</li>`
}

/** A topic on one line, in a busy station: a click shows it whole. */
function row(card: Card, now: number, ui: Ui): string {
  const flags = card.flags.map((f) => `<span class="dot ${f}" title="${FLAG_TEXT[f]}"></span>`).join('')
  return `<li class="row${card.flags.length ? ' wrong' : ''}" id="topic-${card.number}" tabindex="-1">
  <button type="button" data-toggle="${card.number}" aria-expanded="false" title="Show #${card.number} whole">
    ${avatar(card.bot, 'xs', card.working)}
    <span class="row-title"><span class="num">#${card.number}</span> ${esc(card.title)}</span>
    ${movedTag(card, ui)}${flags}
    <span class="row-time">${duration(now - card.since)}</span>
  </button>
</li>`
}

/** The cards of a station or a bot: sheets for the owner, boxes, or rows past COMPACT_AFTER. */
function cardList(cards: Card[], now: number, ui: Ui, forceCompact = false): string {
  const others = cards.filter((c) => !c.needsYou).length
  const compact = forceCompact || others > COMPACT_AFTER
  return cards
    .map((c) =>
      c.needsYou
        ? sheet(c, now, ui)
        : compact && !ui.open.includes(c.number)
          ? row(c, now, ui)
          : box(c, now, ui, compact)
    )
    .join('')
}

/** A topic waiting for the owner: a printed sheet, lit like a window, where it stopped on the
 *  line. */
function sheet(card: Card, now: number, ui: Ui): string {
  const asker = card.bot ? `<strong>${card.bot}</strong> asks` : 'The squad asks'
  const decided =
    card.decided === 'go'
      ? '<p class="decided go">You said Go. The gatekeeper relays it within 2 minutes.</p>'
      : card.decided === 'no-go'
        ? '<p class="decided nogo">You said No-go. The gatekeeper closes the topic within 2 minutes.</p>'
        : ''
  const where = card.bot
    ? `Answer <strong>${card.bot}</strong> in Orca, under Needs you, or add <code>human:go</code> or <code>human:no-go</code> on GitHub.`
    : 'Answer in Orca, under Needs you, or add <code>human:go</code> or <code>human:no-go</code> on GitHub.'
  return `<li class="sheet" id="topic-${card.number}" tabindex="-1">
  <div class="sheet-head">
    ${avatar(card.bot, 'lg')}
    <p class="sheet-asker"><span class="needs">Waiting for you${movedTag(card, ui)}</span><span>${asker}</span>${card.rule ? `<span class="rule">rule ${esc(card.rule)}</span>` : ''}</p>
    <p class="sheet-wait">for ${duration(now - card.since)}</p>
  </div>
  <p class="question">${esc(card.question ?? 'A decision is needed on this topic.')}</p>
  <p class="sheet-topic">${link(card.url, `<span class="num">#${card.number}</span> ${esc(card.title)}`)}</p>
  ${gateChip(card) + prChip(card) ? `<p class="chips">${gateChip(card)}${prChip(card)}</p>` : ''}
  ${decided || `<p class="where">${where}</p>`}
  <p class="actions">${link(card.url, 'Open the topic on GitHub', 'button')}</p>
</li>`
}

/** How long a shipped topic stays at the end of the line, under Release. */
export const JUST_SHIPPED_MS = 24 * 3600 * 1000

/** What left the line lately: the end of it, so a released topic does not seem to vanish. */
function outList(items: Shipped[], now: number): string {
  if (items.length === 0) return ''
  return `<ul class="out" aria-label="Shipped lately">${items
    .map(
      (s) =>
        `<li><span class="version">${esc(s.version ?? 'shipped')}</span>${link(s.url, `<span class="num">#${s.number}</span> ${esc(s.title)}`)}<span class="ago">${duration(now - s.at)} ago</span></li>`
    )
    .join('')}</ul>`
}

function station(s: Station, now: number, ui: Ui, out: Shipped[] = []): string {
  const shown = s.cards.filter((c) => matches(c, ui))
  const hidden = s.cards.length - shown.length
  const busy = shown.length > 0
  const calls = s.waiting > 0
  const wrong = s.cards.some((c) => c.flags.length > 0)
  return `<li class="station${busy ? ' busy' : ''}${calls ? ' calls' : ''}${wrong ? ' has-wrong' : ''}${s.cards.length === 0 && out.length === 0 ? ' empty' : ''}" id="station-${s.id}">
  <div class="station-head">
    <span class="station-n" aria-hidden="true">${s.n}</span>
    <h3>${esc(s.title)}</h3>
    ${s.cards.length ? `<span class="count">${s.cards.length}</span>` : ''}
    ${calls ? `<span class="calls-tag">${s.waiting === 1 ? 'waits for you' : `${s.waiting} wait for you`}</span>` : ''}
    <p class="hint">${esc(s.hint)}</p>
  </div>
  ${busy ? `<ol class="boxes">${cardList(shown, now, ui)}</ol>` : ''}
  ${hidden > 0 ? `<p class="hidden-count">${hidden} hidden by the filter</p>` : ''}
  ${outList(out, now)}
</li>`
}

/** One stop per station, with its count and what is wrong there: the line at a glance. */
function summary(board: Board): string {
  return `<nav class="summary" aria-label="The line at a glance"><ol>${board.stations
    .map((s) => {
      const wrong = s.cards.some((c) => c.flags.length > 0)
      const cls = s.waiting > 0 ? 'calls' : wrong ? 'wrong' : s.cards.length > 0 ? 'busy' : 'empty'
      const what = [
        `${s.cards.length} topic${s.cards.length === 1 ? '' : 's'}`,
        s.waiting ? `${s.waiting} waiting for you` : '',
        wrong ? 'something stuck or failing' : ''
      ].filter(Boolean).join(', ')
      return `<li><button type="button" class="stop ${cls}" data-jump-station="${s.id}" title="${esc(`${s.title}: ${what}`)}"><span class="stop-n">${s.cards.length}</span><span class="stop-title">${esc(s.title)}</span></button></li>`
    })
    .join('')}</ol></nav>`
}

/** Line or bots, the filters, and the search. */
function toolbar(board: Board, ui: Ui): string {
  const all = board.stations.flatMap((s) => s.cards)
  const count = (f: Ui['filter']) => all.filter((c) => matches(c, { ...ui, filter: f, query: '' })).length
  return `<div class="toolbar">
  <div class="switch" role="group" aria-label="Show">
    <button type="button" data-view="line" aria-pressed="${ui.view === 'line'}">Line</button>
    <button type="button" data-view="bots" aria-pressed="${ui.view === 'bots'}">Bots</button>
  </div>
  <div class="filters" role="group" aria-label="Filter">
    ${FILTERS.map((f) => `<button type="button" data-filter="${f.id}" aria-pressed="${ui.filter === f.id}">${f.label}${f.id === 'all' ? '' : ` <span class="n">${count(f.id)}</span>`}</button>`).join('')}
  </div>
  <input id="search" type="search" placeholder="#number or title" value="${esc(ui.query)}" autocomplete="off" spellcheck="false" aria-label="Find a topic">
</div>`
}

/** The bots, each with the topics it carries: who is loaded, who is idle. */
function bots(board: Board, now: number, ui: Ui): string {
  const roles = [...new Set(STATIONS.flatMap((s) => Object.values(s.labels)))]
  const all = board.stations.flatMap((s) => s.cards)
  return `<section class="bots" aria-labelledby="bots-title">
  <h2 id="bots-title">The bots</h2>
  <ul class="bot-list">${roles
    .map((role) => {
      const mine = all.filter((c) => c.bot === role)
      const shown = mine.filter((c) => matches(c, ui))
      const working = mine.filter((c) => c.working)
      const asks = mine.filter((c) => c.needsYou).length
      const line = [
        mine.length === 0 ? 'nothing to do' : `${mine.length} topic${mine.length === 1 ? '' : 's'}`,
        working.length ? `working on ${working.map((c) => `#${c.number}`).join(', ')}` : '',
        asks ? `${asks} waiting for you` : ''
      ].filter(Boolean).join(' · ')
      return `<li class="bot${mine.length === 0 ? ' idle' : ''}${asks ? ' calls' : ''}">
  <div class="bot-head">${avatar(role, 'sm', working.length > 0)}<p><strong>${role}</strong><span>${line}</span></p></div>
  ${shown.length ? `<ol class="boxes">${cardList(shown, now, ui, true)}</ol>` : ''}
</li>`
    })
    .join('')}</ul>
</section>`
}

function line(board: Board, now: number, ui: Ui): string {
  const out = board.shipped.filter((s) => now - s.at < JUST_SHIPPED_MS)
  const at = (s: Station) => (s.id === 'release' ? out : [])
  const empty = board.stations.filter((s) => s.cards.length === 0 && at(s).length === 0)
  return `<section class="line" aria-labelledby="line-title">
  <h2 id="line-title">The line</h2>
  <ol class="stations" style="--line: ${board.stations
    .map((s) =>
      s.waiting > 0
        ? 'minmax(260px, 1.4fr)'
        : s.cards.length > 0 || at(s).length > 0
          ? `minmax(190px, ${(1 + Math.min(s.cards.length, 6) * 0.1).toFixed(1)}fr)`
          : 'minmax(68px, auto)'
    )
    .join(' ')}">${board.stations.map((s) => station(s, now, ui, at(s))).join('')}</ol>
  ${empty.length ? `<p class="empties">Nothing at ${empty.map((s) => esc(s.title)).join(', ')}.</p>` : ''}
</section>`
}

/** The topics waiting for the owner, named on top: a click goes to where each stands. */
function waitingStrip(board: Board, now: number): string {
  if (board.waiting.length === 0) return '<p class="calm">Nothing waits for you. The squad goes on alone.</p>'
  const title = (id: string | null) => board.stations.find((s) => s.id === id)?.title
  return `<nav class="waiting" aria-label="Waiting for you">
  <h2>${board.waiting.length === 1 ? 'One topic waits for you' : `${board.waiting.length} topics wait for you`}</h2>
  <ul>${board.waiting
    .map(
      (c) =>
        `<li><a href="#topic-${c.number}" data-jump="${c.number}">${avatar(c.bot, 'xs')}<span><span class="num">#${c.number}</span> ${esc(c.title)}</span><span class="at">${c.stationOf ? `at ${esc(title(c.stationOf))}, ` : ''}${duration(now - c.since)}</span></a></li>`
    )
    .join('')}</ul>
</nav>`
}

/** Open issues no bot will pick up: say so, and how to bring them in. */
function outsideList(board: Board, now: number, error: string): string {
  const items = board.outside
  if (items.length === 0) return ''
  return `<section class="outside" aria-labelledby="outside-title">
  <h2 id="outside-title">Outside the squad <span class="n">${items.length}</span></h2>
  <p class="outside-hint">No bot will pick ${items.length === 1 ? 'it' : 'these'} up. <strong>Send to discovery</strong> adds <code>${esc(board.supportLabel)}</code>: discovery groups the feedback and opens an opportunity for the PO. <strong>Straight to the PO</strong> adds <code>factory:intake</code>.</p>
  ${items.length > 1 ? `<p class="actions"><button type="button" class="button small" data-bring="${items.map((i) => i.number).join(',')}" data-to="discovery">Send all ${items.length} to discovery</button></p>` : ''}
  ${error ? `<p class="form-error" role="alert">${esc(error)}</p>` : ''}
  <ul>${items
    .map(
      (i) =>
        `<li>${link(i.url, `<span class="num">#${i.number}</span> ${esc(i.title)}`)}<span class="outside-meta">${i.author ? `by ${esc(i.author)}, ` : ''}${duration(now - i.at)} ago${i.labels.map((l) => ` <span class="label">${esc(l)}</span>`).join('')}</span>
  <span class="bring"><button type="button" class="button small" data-bring="${i.number}" data-to="discovery">Send to discovery</button><button type="button" class="button small ghost" data-bring="${i.number}" data-to="po">Straight to the PO</button></span></li>`
    )
    .join('')}</ul>
</section>`
}

function shippedList(items: Shipped[], now: number, open: boolean): string {
  if (items.length === 0) return ''
  return `<details class="shipped" data-shipped${open ? ' open' : ''}>
  <summary><h2>Shipped this week <span class="n">${items.length}</span></h2></summary>
  <ul>${items
    .map(
      (s) =>
        `<li>${s.version ? `<span class="version">${esc(s.version)}</span>` : ''}${link(s.url, `<span class="num">#${s.number}</span> ${esc(s.title)}`)}<span class="ago">${duration(now - s.at)} ago</span></li>`
    )
    .join('')}</ul>
</details>`
}

const refresh = `<button class="refresh" type="button" data-refresh aria-label="Refresh now" title="Refresh now">
  <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7"/></svg>
</button>`

function repoForm(value = '', error = ''): string {
  return `<form class="repo-form" data-repo-form>
  <label for="repo">The GitHub repo your squad works on</label>
  <div class="field">
    <input id="repo" name="repo" placeholder="owner/name" value="${esc(value)}" autocomplete="off" spellcheck="false" ${error ? 'aria-invalid="true"' : ''}>
    <button type="submit">Follow</button>
  </div>
  ${error ? `<p class="form-error" role="alert">${esc(error)}</p>` : ''}
</form>`
}

/** The whole panel for one answer of the worker. */
export function render(answer: BoardAnswer | null, now: number, formError = '', ui: Ui = DEFAULT_UI): string {
  if (answer === null) return '<p class="loading">Reading the line…</p>'

  if (answer.state === 'no-repo') {
    return `<section class="welcome">
  <h1>Squad board</h1>
  <p class="tag-line"><span class="tag">experimental</span> It may break with any release.</p>
  <p>Every topic your squad works on, station by station, and the ones waiting for you first.</p>
  ${repoForm('', formError)}
</section>`
  }

  const [owner, name] = answer.repo.split('/')
  const head = (status: string) => `<header class="top">
  <div>
    <h1>${esc(name)}</h1>
    <p class="owner">${esc(owner)}<span class="tag" title="This panel may break with any release">experimental</span></p>
  </div>
  ${refresh}
  <p class="status">${status}</p>
</header>`

  if (answer.state === 'error') {
    return `${head('The board cannot be read.')}
<section class="problem" role="alert">
  <h2>GitHub cannot be read</h2>
  <p>${esc(answer.message)}</p>
</section>
${repoForm(answer.repo, formError)}`
  }

  const onLine = answer.stations.reduce((n, s) => n + s.cards.length, 0)
  const parts = [
    onLine === 0 ? 'Nothing on the line' : `${onLine} topic${onLine === 1 ? '' : 's'} on the line`,
    answer.waiting.length > 0 ? `${answer.waiting.length} waiting for you` : '',
    answer.inbox > 0 ? `${answer.inbox} user report${answer.inbox === 1 ? '' : 's'} to triage` : '',
    answer.outside.length > 0 ? `${answer.outside.length} issue${answer.outside.length === 1 ? '' : 's'} outside the squad` : ''
  ].filter(Boolean)
  const read = duration(now - answer.fetchedAt)
  const moved = answer.stations.flatMap((s) => s.cards).filter((c) => c.moved && c.moved.at > ui.seenAt).length
  const status = `${parts.join(', ')}. Read ${read === 'less than a minute' ? 'just now' : `${read} ago`}.${
    moved > 0
      ? ` <span class="moved-count">${moved} moved since your last look</span> <button type="button" class="quiet" data-seen>Mark as seen</button>`
      : ''
  }`

  // A topic whose history names no step has no station: it waits off the line.
  const offLine = answer.waiting.filter((c) => c.stationOf === null)
  const desk =
    offLine.length > 0
      ? `<section class="desk" aria-labelledby="desk-title">
  <h2 id="desk-title">Off the line</h2>
  <ol class="sheets">${offLine.map((c) => sheet(c, now, ui)).join('')}</ol>
</section>`
      : ''

  return `${head(status)}
${waitingStrip(answer, now)}
${desk}
${summary(answer)}
${toolbar(answer, ui)}
${ui.view === 'bots' ? bots(answer, now, ui) : line(answer, now, ui)}
${outsideList(answer, now, ui.bringError ?? '')}
${shippedList(answer.shipped, now, ui.shippedOpen || answer.shipped.some((s) => s.at > ui.seenAt))}
<p class="other"><button type="button" class="quiet" data-change-repo>Follow another repo</button></p>`
}
