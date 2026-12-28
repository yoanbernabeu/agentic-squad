// Draws the board as HTML. Pure: the panel and the web page call it on each answer and on each change
// of what the person chose to see (`Ui`), the tests call it directly.
// Everything that comes from the forge (titles, comments, labels) is escaped: it is data written by
// anyone who can open an issue.
//
// It shows what matters at a glance and nothing else: what waits for the owner and why, then every
// topic the squad has in hand, each with a small track of the flow and the face of the bot at work.
// The look is Orca's own (its theme variables, in src/panel.css): amber only for what waits for the
// owner, red only for what is wrong.
import type { Question } from './ask'
import { RED_PHASE, STATIONS, type Board, type Card, type Outside, type Role, type Shipped } from './board'
import type { Crew, LiveView } from './live'
import type { BoardAnswer, Forge } from './protocol'
import { DOES, HOME, short, type Job, type Scene } from './scene'
import { t, type Word } from './words'

const AMP = /[&<>"']/g
const ENTITIES: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }
export const esc = (value: unknown) => String(value ?? '').replace(AMP, (c) => ENTITIES[c])

/** Whether a link opens from the board: only the pages of the forge it was read from, GitHub when
 *  the answer names none, else the squad's GitLab instance. */
export function openableUrl(url: string, forge?: Forge): boolean {
  return url.startsWith(forge ? `${forge.url.replace(/\/$/, '')}/` : 'https://github.com/')
}
const href = (url: string, forge?: Forge) => esc(openableUrl(url, forge) ? url : '#')

/** "just now", "12 min", "3 h", "2 days": how long a topic has waited. */
export function duration(ms: number): string {
  const min = Math.floor(Math.max(0, ms) / 60_000)
  if (min < 1) return t('less than a minute')
  if (min < 60) return t('{n} min', { n: min })
  const h = Math.floor(min / 60)
  if (h < 24) return t('{n} h', { n: h })
  const d = Math.floor(h / 24)
  return d === 1 ? t('1 day') : t('{n} days', { n: d })
}
/** The short form, right-aligned in a row: "now", "12m", "3h", "2d". */
const age = short

const avatar = (bot: Role) =>
  `<img class="avatar" src="../assets/bots/${bot}.png" alt="" width="20" height="20">`

const link = (url: string, text: string, forge?: Forge) =>
  `<a href="${href(url, forge)}" data-external>${text}</a>`

/** What the person chose to see; the panel keeps it between two visits. */
export type Ui = {
  /** Topics shown with their details. */
  open: number[]
  /** The issues no bot picks up, shown one by one. */
  outsideOpen: boolean
  shippedOpen: boolean
  /** Why bringing issues in failed, shown above them. */
  bringError?: string
  /** Moves after this time are marked (the panel's previous visit, or "Mark as seen"). */
  seenAt: number
  /** The building, or the list, in pixels. Absent: the plain list, which neither page shows today. */
  view?: 'building' | 'list'
  /** The open floor: its details stand in the building, under it. */
  floor?: string | null
  /** The question being answered, and where that stands. Only Orca's panel answers. */
  answering?: Answering | null
  /** What the last press on "Decide in Orca", "Go to the agent" or "Open in Orca" gave. */
  went?: Went | null
  /** The questions as the bots ask them in Orca, in the owner's language, by topic. */
  asks?: Record<number, string>
  /** On the web page only, which shows each question in full and sends no answer: what its server
   *  read, by topic. A topic that is not there is still being read. */
  questions?: Record<number, FullQuestion>
  /** The topics whose text on the forge is unfolded there. */
  folds?: number[]
}
/** A question the web board's server read in full, from a trusted comment (web/live.ts), or null when
 *  it could not. `comment`: the text on the forge, when `text` is Orca's. */
export type FullQuestion = { text: string; comment?: string; rule: string | null } | null
export type Answering = {
  number: number
  step: 'reading' | 'ask' | 'no-go' | 'sending' | 'failed'
  question?: Question
  error?: string
}
export type Went = { bot: string; topic?: number; text: string; bad?: boolean }
export const DEFAULT_UI: Ui = { open: [], outsideOpen: false, shippedOpen: false, seenAt: 0 }

const stationTitle = (id: string) => t((STATIONS.find((s) => s.id === id)?.title ?? id) as Word)

/** "from Review", "new", "you answered": a move younger than the person's last look. */
function moved(card: Card, ui: Ui): string {
  const m = card.moved
  if (!m || m.at <= ui.seenAt) return ''
  return m.from === 'new'
    ? t('new')
    : m.from === 'asked'
      ? t('new question')
      : m.from === 'you'
        ? t('you answered')
        : m.from === 'off'
          ? t('back on the line')
          : t('from {step}', { step: stationTitle(m.from) })
}

/** The one line under a topic's title: who has it, what is wrong, its PR, what changed. */
function subline(card: Card, now: number, ui: Ui, step: string | null): string {
  const asks = card.bot ? t('{bot} asks you', { bot: card.bot }) : t('The squad asks you')
  const rule = ui.questions ? ui.questions[card.number]?.rule : card.rule
  const who = card.decided
    ? t('You said {answer}, the gatekeeper relays it', { answer: card.decided === 'go' ? 'Go' : 'No-go' })
    : card.needsYou
      ? rule
        ? t('{asks}, rule {rule}', { asks, rule: esc(rule) })
        : asks
      : card.bot
        ? card.working
          ? `<span class="doing">${t('{bot} is working on it', { bot: card.bot })}</span>`
          : t('next: {bot}', { bot: card.bot })
        : t('waiting for the next step')
  const parts = [who]
  if (card.gateCheck && !card.needsYou) parts.push(t('release check'))
  if (card.flags.includes('stuck')) parts.push(`<span class="bad">${t('here for {time}', { time: duration(now - card.since) })}</span>`)
  // Only what is not as it should be: a PR in draft with checks passing is the normal course, and
  // so are failing checks at Tests and Dev (the red phase): said plainly, not in red.
  if (card.pr?.checks === 'fail')
    parts.push(step && RED_PHASE.includes(step) ? t('tests fail, as planned') : `<span class="bad">${t('checks fail')}</span>`)
  if (card.flags.includes('rounds')) parts.push(`<span class="bad">${t('review round {n}', { n: card.reviewRounds + 1 })}</span>`)
  const m = moved(card, ui)
  if (m) parts.push(`<span class="new">${esc(m)}</span>`)
  return parts.join(', ')
}

const whereToAnswer = (card: Card) =>
  `<p>${t(card.bot ? 'Answer {bot} in Orca, under Needs you, or add {go} or {nogo} on the issue.' : 'Answer in Orca, under Needs you, or add {go} or {nogo} on the issue.', { bot: esc(card.bot), go: '<code>human:go</code>', nogo: '<code>human:no-go</code>' })}</p>`

/** The details of an open topic: where to answer, the links, the last step. */
function details(card: Card, ui: Ui, forge?: Forge): string {
  const where = card.needsYou && !ui.questions ? whereToAnswer(card) : '' // the web page says it above
  const pr = card.pr
    ? `<span>${link(card.pr.url, `PR #${card.pr.number}`, forge)} <span class="diff">+${card.pr.additions} −${card.pr.deletions}</span></span>`
    : ''
  const spec = card.specRounds > 0 ? `<span>${t('spec round {n}', { n: card.specRounds + 1 })}</span>` : ''
  return `<div class="details">
  ${card.lastStep ? `<p class="last">${t('Last step: {step}', { step: esc(card.lastStep.text) })}</p>` : ''}
  ${where}
  <p class="links">${link(card.url, `Issue #${card.number}`, forge)}${pr}${spec}</p>
</div>`
}

/** The state of a topic, before its title: an arc turning while a bot works on it. */
const ICONS = {
  working: '<svg class="mark" viewBox="0 0 12 12" aria-hidden="true"><circle cx="6" cy="6" r="4.5" class="track-ring"/><path d="M6 1.5a4.5 4.5 0 0 1 4.5 4.5a4.5 4.5 0 0 1-2.25 3.9" class="arc"/></svg>',
  needs: '<svg class="mark" viewBox="0 0 12 12" aria-hidden="true"><circle cx="6" cy="6" r="5"/></svg>',
  wrong: '<svg class="mark" viewBox="0 0 12 12" aria-hidden="true"><circle cx="6" cy="6" r="5"/><path d="M6 3.2v3.3M6 8.4v.1" class="glyph"/></svg>',
  queued: '<svg class="mark" viewBox="0 0 12 12" aria-hidden="true"><circle cx="6" cy="6" r="4.5"/></svg>',
  blocked: '<svg class="mark" viewBox="0 0 12 12" aria-hidden="true"><circle cx="6" cy="6" r="4.5" class="dashed"/><path d="M4.8 4.2v3.6M7.2 4.2v3.6" class="pause"/></svg>',
  shipped: '<svg class="mark" viewBox="0 0 12 12" aria-hidden="true"><circle cx="6" cy="6" r="5"/><path d="M3.6 6.2l1.6 1.6 3.2-3.4" class="glyph"/></svg>',
  outside: '<svg class="mark" viewBox="0 0 12 12" aria-hidden="true"><circle cx="6" cy="6" r="4.5"/></svg>'
} as const
const STATE_TEXT = { working: 'In progress', needs: 'Needs you', wrong: 'Stuck or failing', queued: 'Queued', blocked: 'Waits for another topic', shipped: 'Shipped', outside: 'Not in the flow' } as const
/** While a bot works on a topic: its face, in the turning arc. */
const RING = '<svg class="ring" viewBox="0 0 20 20" aria-hidden="true"><circle cx="10" cy="10" r="9" class="track-ring"/><path d="M10 1a9 9 0 0 1 9 9a9 9 0 0 1-4.5 7.8" class="arc"/></svg>'
/** Between two steps: the face of the bot that takes it next, faded, in a slow dotted ring. */
const WAIT_RING = '<svg class="ring" viewBox="0 0 20 20" aria-hidden="true"><circle cx="10" cy="10" r="9" class="wait"/></svg>'
/** A bot in pixels, moving as it does now: src/stage.ts draws it. */
const face = (bot: Crew, mode: string, big = false) =>
  `<canvas class="face${big ? ' big' : ''}" width="24" height="26" data-face="${bot}" data-mode="${mode}" aria-hidden="true"></canvas>`
const MODES: Partial<Record<keyof typeof ICONS, string>> = { working: 'work', needs: 'joy', wrong: 'bad', queued: 'sleep' }
const mark = (state: keyof typeof ICONS, bot?: Role | null, pixel = false) =>
  pixel
    ? `<span class="state ${state}" title="${t(STATE_TEXT[state])}">${bot && MODES[state] ? face(bot, MODES[state]) : '<i class="pix"></i>'}<span class="sr">${t(STATE_TEXT[state])}: </span></span>`
    : state === 'working' && bot
    ? `<span class="state at-work" title="${t('{bot} is working on it', { bot: esc(bot) })}">${avatar(bot)}${RING}<span class="sr">In progress: </span></span>`
    : state === 'queued' && bot
      ? `<span class="state at-work next" title="Waiting for ${esc(bot)} to pick it up">${avatar(bot)}${WAIT_RING}<span class="sr">Between two steps: </span></span>`
      : `<span class="state" title="${t(STATE_TEXT[state])}">${ICONS[state]}<span class="sr">${t(STATE_TEXT[state])}: </span></span>`

/** Where a topic stands on the flow, as seven small steps: those done, this one, those to come.
 *  Hovering a step shows, at once, its name and the faces of its bots. */
function pips(step: string | null): string {
  const at = STATIONS.findIndex((s) => s.id === step)
  const name = at < 0 ? t('Without a step') : t(STATIONS[at].title as Word)
  const tip = (i: number) =>
    `<span class="tip"><span class="tip-step">${esc(t(STATIONS[i].title as Word))}</span>${[...new Set(Object.values(STATIONS[i].labels))]
      .map((bot) => `<span class="tip-bot">${avatar(bot)}${esc(bot)}</span>`)
      .join('')}</span>`
  return `<span class="where"><span class="pips">${STATIONS.map(
    (_, i) => `<i class="${i < at ? 'done' : i === at ? 'here' : ''}">${tip(i)}</i>`
  ).join('')}</span><span class="step-name" title="${esc(at < 0 ? name : t('Step {i} of {n}: {name}', { i: at + 1, n: STATIONS.length, name }))}">${esc(name)}</span></span>`
}

/** Where a topic another one waits for stands now, as the board knows it. */
export type DepState = { label: string; tone: 'work' | 'needs' | 'wait' | 'done' | 'off' }
type DepLookup = (n: number) => DepState

function depLookup(board: Board): DepLookup {
  return (n) => {
    if (board.waiting.some((c) => c.number === n)) return { label: t('needs you'), tone: 'needs' }
    for (const s of board.stations) {
      const c = s.cards.find((x) => x.number === n)
      if (!c) continue
      if (c.waitsFor && !c.working) return { label: t('waiting too'), tone: 'wait' }
      return { label: c.working ? t('{step}, at work', { step: stationTitle(s.id) }) : stationTitle(s.id), tone: 'work' }
    }
    const shipped = board.shipped.find((x) => x.number === n)
    if (shipped) return { label: shipped.version ? t('shipped in {version}', { version: shipped.version }) : t('shipped'), tone: 'done' }
    return { label: t('not on the line'), tone: 'off' }
  }
}

/** A topic waiting for others: what it waits for, each with where it stands now, instead of the
 *  track of steps (it has not started). */
function blockedTopic(card: Card, now: number, ui: Ui, dep: DepLookup, forge?: Forge): string {
  const base = card.url.replace(/\/\d+$/, '/')
  const refs = card.waitsFor ?? []
  const chips = refs.length
    ? refs
        .map((n) => {
          const d = dep(n)
          return `<a class="dep ${d.tone}" href="${href(`${base}${n}`, forge)}" data-external><span class="dep-num">#${n}</span><span class="dep-state">${esc(d.label)}</span></a>`
        })
        .join('')
    : `<span class="dep off"><span class="dep-state">${t('another topic')}</span></span>`
  const m = moved(card, ui)
  return `<li class="topic blocked" id="topic-${card.number}">
  <a class="row" href="${href(card.url, forge)}" data-external>
    ${mark('blocked', null, Boolean(ui.view))}
    <span class="title"><span class="num">${card.number}</span>${esc(card.title)}</span>
    <span class="age" title="${t('Waiting for {time}', { time: duration(now - card.since) })}">${age(now - card.since)}</span>
  </a>
  <p class="sub deps"><span class="after">${t('after')}</span>${chips}${m ? `<span class="new">${esc(m)}</span>` : ''}</p>
</li>`
}

/** The text of a question as the bot wrote it, readable: bold, code, links, line breaks. Everything
 *  is escaped first, and only links to the forge open. */
export function prose(text: string, forge?: Forge): string {
  return text
    .replace(/<!--[\s\S]*?-->/g, '')
    .trim()
    .split(/^ {0,3}```[^\n`]*\n([\s\S]*?)^ {0,3}```[ \t]*(?:\n|$)/m)
    .map((part, i) => (i % 2 ? `<pre>${esc(part.trimEnd())}</pre>` : lines(part, forge)))
    .join('')
}

/** Text outside a block of code. */
function lines(text: string, forge?: Forge): string {
  return esc(text.trim())
    .replace(/^#{1,6} +(.*)$/gm, '<b>$1</b>')
    .replace(/\[([^\]\n]+)\]\((https:\/\/[^\s)]+)\)/g, (_, label: string, url: string) =>
      openableUrl(url.replace(/&amp;/g, '&'), forge) ? `<a href="${url}" data-external>${label}</a>` : `${label} (${url})`)
    .replace(/\*\*([^*\n]+)\*\*/g, '<b>$1</b>')
    .replace(/`([^`\n]+)`/g, '<code>$1</code>')
    .replace(/\n/g, '<br>')
}

/** Under the button that was pressed: what Orca was asked to show, or why it was not. */
const went = (ui: Ui, bot: string | null | undefined, topic?: number) =>
  ui.went && ui.went.bot === bot && ui.went.topic === topic ? `<p class="${ui.went.bad ? 'error' : 'hint'} went" role="${ui.went.bad ? 'alert' : 'status'}">${esc(ui.went.text)}</p>` : ''

/** Under a topic that waits for the owner: answer here (GitHub), or go where it waits. */
function answerTools(card: Card, ui: Ui, forge?: Forge): string {
  const a = ui.answering?.number === card.number ? ui.answering : null
  const go = card.bot ? `<button type="button" class="btn quiet" data-open-bot="${card.bot}" data-topic="${card.number}" data-decision>${t('Decide in Orca')}</button>` : ''
  const see = `<a class="btn quiet" href="${href(card.url, forge)}" data-external>${t('See on {forge}', { forge: forge ? 'GitLab' : 'GitHub' })}</a>`
  if (!a) return `<p class="actions">${forge ? '' : `<button type="button" class="btn" data-answer="${card.number}">${t('Answer')}</button>`}${go}${see}</p>${went(ui, card.bot, card.number)}`
  const close = `<button type="button" class="btn quiet" data-answer-close>${t('Close')}</button>`
  if (a.step === 'reading') return `<p class="sheet calm" role="status">${t('Reading the question…')}</p>`
  if (a.step === 'failed' || !a.question)
    return `<div class="sheet"><p class="error" role="alert">${esc(a.error)}</p><p class="actions"><button type="button" class="btn" data-answer="${card.number}">${t('Read it again')}</button>${close}</p></div>`
  const busy = a.step === 'sending' ? ' disabled' : ''
  const buttons =
    a.step === 'no-go'
      ? `<p class="warn">${t('A No-go usually closes the topic and its pull request. The question above says what it does.')}</p>
  <p class="actions"><button type="button" class="btn danger" data-decide="no-go">${t('Confirm No-go')}</button><button type="button" class="btn quiet" data-decide-back>${t('Back')}</button></p>`
      : `<p class="actions"><button type="button" class="btn" data-decide="go"${busy}>${busy ? t('Sending…') : t('Go')}</button><button type="button" class="btn quiet" data-decide-no${busy}>${t('No-go…')}</button>${close}</p>
  <p class="hint">${t('Sent with your GitHub account. To add a condition or ask something, answer the bot in Orca. The question may stay a while under Needs you there: it is answered all the same.')}</p>`
  // The question as the bot asks it in Orca, when it is the same one; the text on GitHub stays at hand.
  const text = a.question.orca
    ? `<div class="prose">${prose(a.question.orca, forge)}</div><details class="on-forge"><summary>${t('The text on GitHub, the one you answer')}</summary><div class="prose">${prose(a.question.body, forge)}</div></details>`
    : `<div class="prose">${prose(a.question.body, forge)}</div>`
  return `<div class="sheet">${text}${buttons}</div>`
}

/** Under a topic that waits for the owner, on the web page: the question in full, then where to
 *  answer it. Never the one line of the board: nobody checked who wrote it. */
function fullQuestion(card: Card, ui: Ui, forge?: Forge): string {
  const at = forge ? 'GitLab' : 'GitHub'
  const q = ui.questions?.[card.number]
  const text =
    q === undefined
      ? `<p class="calm" role="status">${t('Reading the question…')}</p>`
      : q === null
        ? `<p class="error">${t('The question could not be read here. Read it on {forge}.', { forge: at })}</p>`
        : `<div class="prose">${prose(q.text, forge)}</div>${q.comment === undefined ? '' : `<details class="on-forge" data-fold="${card.number}"${ui.folds?.includes(card.number) ? ' open' : ''}><summary>${t('The text on {forge}', { forge: at })}</summary><div class="prose">${prose(q.comment, forge)}</div></details>`}`
  return `<div class="sheet">${text}<div class="hint">${whereToAnswer(card)}</div><p class="actions"><a class="btn quiet" href="${href(card.url, forge)}" data-external>${t('See on {forge}', { forge: at })}</a></p></div>`
}

/** One topic: a row, where it stands and who has it, the owner's question when there is one. */
function topic(card: Card, now: number, ui: Ui, step: string | null, forge?: Forge): string {
  const open = ui.open.includes(card.number)
  // Working wins over wrong: what a bot is doing now matters most; the red stays in the line below.
  const state = card.needsYou
    ? 'needs'
    : card.working
      ? 'working'
      : card.flags.length
        ? 'wrong'
        : card.waitsFor
          ? 'blocked'
          : 'queued'
  const question = ui.asks?.[card.number] ?? card.question ?? t('A decision is needed on this topic.')
  const since = `<span class="age" title="${t('At this step for {time}', { time: duration(now - card.since) })}">${age(now - card.since)}</span>`
  return `<li class="topic ${state}" id="topic-${card.number}">
  <button type="button" class="row" data-toggle="${card.number}" aria-expanded="${open}">
    ${mark(state, card.bot, Boolean(ui.view))}
    <span class="title"><span class="num">${card.number}</span>${esc(card.title)}</span>
  </button>
  <p class="sub">${pips(step)}<span class="what">${subline(card, now, ui, step)}</span>${since}</p>
  ${card.needsYou && !ui.questions ? `<p class="question">${ui.view ? prose(question, forge) : esc(question)}</p>` : ''}
  ${card.needsYou && ui.view ? (ui.questions ? fullQuestion(card, ui, forge) : answerTools(card, ui, forge)) : ''}
  ${open ? details(card, ui, forge) : ''}
</li>`
}

/** What left the line lately: the end of it, so a released topic does not seem to vanish. */
function shippedRows(items: Shipped[], now: number, forge?: Forge, pixel = false): string {
  if (items.length === 0) return ''
  return `<ul class="topics">${items
    .map(
      (s) => `<li class="topic shipped">
  <a class="row" href="${href(s.url, forge)}" data-external>
    ${mark('shipped', null, pixel)}
    <span class="title"><span class="num">${s.number}</span>${esc(s.title)}</span>
    <span class="age">${age(now - s.at)}</span>
  </a>
  <p class="sub">${s.version ? t('shipped in {version}', { version: esc(s.version) }) : t('shipped')}</p>
</li>`
    )
    .join('')}</ul>`
}

/** The issues no bot picks up, as one decision: bring them all in, or one by one. */
function outsideAsk(board: Board, now: number, ui: Ui, forge?: Forge): string {
  const items = board.outside
  const n = items.length
  const who = (i: Outside) => (i.author ? t('by {author}', { author: esc(i.author) }) : t('opened'))
  const one = (i: Outside) => `<li>
  <a class="row" href="${href(i.url, forge)}" data-external><span class="title"><span class="num">${i.number}</span>${esc(i.title)}</span><span class="age">${age(now - i.at)}</span></a>
  <p class="sub">${i.labels.length ? t('{who}, labelled {labels}', { who: who(i), labels: i.labels.map(esc).join(', ') }) : who(i)}</p>
  <p class="actions"><button type="button" class="btn quiet" data-bring="${i.number}" data-to="discovery">${t('Send to discovery')}</button><button type="button" class="btn quiet" data-bring="${i.number}" data-to="po">${t('Send to the PO')}</button></p>
</li>`
  const first = items
    .slice(0, 3)
    .map((i) => `<span class="num">${i.number}</span>${esc(i.title)}`)
    .join(', ')
  return `<li class="topic needs ask">
  <button type="button" class="row" data-outside aria-expanded="${ui.outsideOpen}">
    ${mark('needs', null, Boolean(ui.view))}
    <span class="title">${n === 1 ? t('1 issue no bot picks up') : t('{n} issues no bot picks up', { n })}</span>
  </button>
  ${
    ui.outsideOpen
      ? `<p class="sub">${t('Discovery triages them (label {support}); the PO takes them as topics ({intake}).', { support: `<code>${esc(board.supportLabel)}</code>`, intake: '<code>factory:intake</code>' })}</p>
  <ul class="outside-list">${items.map(one).join('')}</ul>`
      : `<p class="sub">${n > 3 ? t('{list}, and {n} more', { list: first, n: n - 3 }) : first}</p>`
  }
  ${ui.bringError ? `<p class="error" role="alert">${esc(ui.bringError)}</p>` : ''}
  ${
    ui.outsideOpen && n === 1
      ? ''
      : `<p class="actions"><button type="button" class="btn" data-bring="${items.map((i) => i.number).join(',')}" data-to="discovery">${n === 1 ? t('Send to discovery') : t('Send all {n} to discovery', { n })}</button>${
          ui.outsideOpen ? '' : `<button type="button" class="btn quiet" data-outside>${n === 1 ? t('Look at it') : t('Look at them')}</button>`
        }</p>`
  }
</li>`
}

/** What waits for the owner: the topics, then the issues no bot picks up. */
function needsSection(board: Board, now: number, ui: Ui, forge?: Forge): string {
  const asks = board.waiting.length + (board.outside.length ? 1 : 0)
  return asks
    ? `<section class="focus needs-block" aria-labelledby="needs-title">
  <h2 id="needs-title">${t('Waiting for you')}<span class="count">${asks}</span></h2>
  <ul class="topics">${board.waiting.map((c) => topic(c, now, ui, c.stationOf, forge)).join('')}${board.outside.length ? outsideAsk(board, now, ui, forge) : ''}</ul>
</section>`
    : ui.view === 'building'
      ? '' // the building says it: no floor asks
      : `<p class="calm">${t('Nothing waits for you.')}</p>`
}

/** What the owner sees first: what waits for them and why, then everything the squad has in hand. */
function focus(board: Board, now: number, ui: Ui, forge?: Forge): string {
  const stepOf = (c: Card) => board.stations.find((s) => s.cards.includes(c))?.id ?? null
  // Everything the squad handles, not only what a bot holds right now: a topic between two bots
  // (one done, the next not started yet) is in progress too. At work first, then what is wrong,
  // then what changes hands.
  const rank = (c: Card) => (c.working ? 0 : c.flags.length ? 1 : 2)
  const working = board.stations
    .flatMap((s) => s.cards)
    .filter((c) => !c.needsYou && !(c.waitsFor && !c.working))
    .sort((a, b) => rank(a) - rank(b) || a.since - b.since)
  // Topics filed in advance that wait for another one to ship: no bot takes them meanwhile.
  const blocked = board.stations
    .flatMap((s) => s.cards)
    .filter((c) => !c.needsYou && c.waitsFor && !c.working)
    .sort((a, b) => a.number - b.number)
  const atWork = working.filter((c) => c.working).length
  return `${needsSection(board, now, ui, forge)}
<section class="focus" aria-labelledby="work-title">
  <h2 id="work-title">${t('In progress')}${working.length ? `<span class="count">${atWork && atWork < working.length ? t('{n}, {m} at work', { n: working.length, m: atWork }) : working.length}</span>` : ''}</h2>
  ${working.length ? `<ul class="topics">${working.map((c) => topic(c, now, ui, stepOf(c), forge)).join('')}</ul>` : `<p class="calm">${t('Nothing in the flow.')}</p>`}
</section>${
    blocked.length
      ? `
<section class="focus blocked-block" aria-labelledby="blocked-title">
  <h2 id="blocked-title">${t('Waiting for another topic')}<span class="count">${blocked.length}</span></h2>
  <ul class="topics">${blocked.map((c) => blockedTopic(c, now, ui, depLookup(board), forge)).join('')}</ul>
</section>`
      : ''
  }`
}

const TOOLS: Record<string, Word> = { Read: 'reading files', Grep: 'searching', Glob: 'searching', Edit: 'editing a file', Write: 'writing a file', Bash: 'running a command', WebSearch: 'searching the web', WebFetch: 'reading a page', Agent: 'with a helper', Task: 'with a helper' }

/** One topic on an open floor: everything the board knows of it. */
function job(card: Card, now: number, ui: Ui, step: string, board: Board, at: Job | undefined, forge?: Forge): string {
  const state = card.working ? 'working' : card.flags.some((x) => x !== 'rounds') ? 'wrong' : card.waitsFor ? 'blocked' : 'queued'
  const dep = depLookup(board)
  const waits = card.waitsFor && !card.working ? card.waitsFor.map((n) => `#${n} (${esc(dep(n).label)})`).join(', ') || t('another topic') : ''
  const facts: [string, string][] = [
    [t('Now'), waits ? t('waits for {topics}', { topics: waits }) : subline(card, now, ui, step)],
    [t('At this step'), duration(now - card.since)]
  ]
  if (card.pr) facts.push([t('Changes'), `<span class="add">+${card.pr.additions}</span> <span class="del">−${card.pr.deletions}</span>`])
  if (card.lastStep) facts.push([t('Last step'), t('{step}, {time} ago', { step: esc(card.lastStep.text), time: duration(now - card.lastStep.at) })])
  return `<li class="job ${state}">
  <h3><i class="pix folder" aria-hidden="true"></i><span><span class="num">${card.number}</span>${esc(card.title)}</span></h3>
  ${pips(step)}
  <dl>${facts.map(([k, v]) => `<dt>${k}</dt><dd>${v}</dd>`).join('')}</dl>
  <p class="actions">${at?.live ? `<button type="button" class="btn" data-open-bot="${at.bot}" data-topic="${card.number}">${t('Go to the agent')}</button>` : ''}<a class="btn quiet" href="${href(card.url, forge)}" data-external>Issue #${card.number}</a>${card.pr ? `<a class="btn quiet" href="${href(card.pr.url, forge)}" data-external>${forge ? 'MR' : 'PR'} #${card.pr.number}</a>` : ''}</p>
  ${at?.live ? went(ui, at.bot, card.number) : ''}
</li>`
}

/** "writes the code of #42, for 5 min (running a command)". */
function doingNow(bot: Crew, j: Job, now: number): string {
  let what = t(DOES[bot])
  if (j.topic !== null) what = t('{does} of #{n}', { does: what, n: j.topic })
  if (j.since !== null) what = t('{what}, for {time}', { what, time: duration(now - j.since) })
  return j.tool && TOOLS[j.tool] ? `${what} (${t(TOOLS[j.tool])})` : what
}

/** What is inside an open floor: its bots, what each does and last said, then its topics. */
export function floorPanel(board: Board, scene: Scene, live: LiveView | null, now: number, ui: Ui): string {
  const f = [...scene.floors, scene.roof].find((x) => x.id === ui.floor)
  if (!f) return ''
  const forge = (board as Board & { forge?: Forge }).forge
  const station = board.stations.find((s) => s.id === f.id)
  const at = f === scene.roof ? -1 : scene.floors.indexOf(f)
  const crew = (Object.keys(HOME) as Crew[]).filter((k) => HOME[k] === at || (k === 'gatekeeper' && scene.gatekeeper === at))
  const bots = crew
    .map((k) => {
      const jobs = f.jobs.filter((j) => j.bot === k)
      const said = live?.state === 'ok' ? live.last[k] : undefined
      const asks = f.asks.some((a) => a.bot === k)
      const doing = jobs.length
        ? jobs.map((j) => doingNow(k, j, now)).map(esc).join('<br>')
        : asks
          ? t('waits for your answer')
          : k === 'discovery' && board.inbox
            ? board.inbox === 1 ? t('1 message to sort') : t('{n} messages to sort', { n: board.inbox })
            : k === 'gatekeeper' && scene.gatekeeper !== at
              ? t('on another floor')
              : t('resting')
      const mode = jobs.length ? 'work' : asks ? 'joy' : f.wrong.length ? 'bad' : 'sleep'
      return `<li class="crew">
  ${face(k, mode, true)}
  <div><h3>${esc(k)}</h3><p class="doing">${doing}</p>
  ${said ? `<p class="said" title="${t('What it last wrote in Orca')}">${esc(said.text)} <span class="age">${short(now - said.at)}</span></p>` : ''}
  <p class="actions"><button type="button" class="btn quiet" data-open-bot="${k}">${t('Open in Orca')}</button></p>${went(ui, k)}</div>
</li>`
    })
    .join('')
  const asks = f.asks
    .map((a) => `<li class="job needs"><h3><i class="pix bang" aria-hidden="true"></i><span>${t('#{n} waits for you', { n: a.topic })}</span></h3><p class="actions"><button type="button" class="btn" data-goto="${a.topic}">${t('See the question')}</button><button type="button" class="btn quiet" data-open-bot="${a.bot}" data-topic="${a.topic}" data-decision>${t('Decide in Orca')}</button></p>${went(ui, a.bot, a.topic)}</li>`)
    .join('')
  const cards = station?.cards.filter((c) => !c.needsYou) ?? []
  return `<section class="room" aria-label="${esc(f.title)}">
  <header><h2>${esc(f.title)}</h2>${station ? `<p>${esc(t(station.hint as Word))}</p>` : ''}<button type="button" class="btn quiet" data-floor-close aria-label="${t('Close {floor}', { floor: esc(f.title) })}">X</button></header>
  <ul class="crew-list">${bots}</ul>
  ${asks || cards.length ? `<ul class="jobs">${asks}${cards.map((c) => job(c, now, ui, f.id, board, f.jobs.find((j) => j.topic === c.number), forge)).join('')}</ul>` : station ? `<p class="empty">${t('No topic here now.')}</p>` : ''}
</section>`
}

/** What left the flow this week, folded until it is opened. */
function shippedList(items: Shipped[], now: number, open: boolean, forge?: Forge, pixel = false): string {
  if (items.length === 0) return ''
  return `<details class="focus shipped-week" data-shipped${open ? ' open' : ''}>
  <summary><h2>${t('Shipped this week')}<span class="count">${items.length}</span></h2></summary>
  ${shippedRows(items, now, forge, pixel)}
</details>`
}

const refresh = (title = t('Refresh now')) => `<button class="icon" type="button" data-refresh aria-label="${t('Refresh now')}" title="${title}">
  <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M13.5 7.5a5.5 5.5 0 1 1-1.6-3.9M13.5 2v3.6H9.9"/></svg>
</button>`

const changeRepo = () => `<button type="button" class="link" data-change-repo>${t('Follow another repository')}</button>`

function repoForm(value = '', error = ''): string {
  return `<form class="repo-form" data-repo-form>
  <label for="repo">${t('GitHub repository or GitLab project address')}</label>
  <div class="field">
    <input id="repo" name="repo" placeholder="owner/name" value="${esc(value)}" aria-describedby="repo-hint" autocomplete="off" spellcheck="false" ${error ? 'aria-invalid="true"' : ''}>
    <button type="submit" class="btn">${t('Follow')}</button>
  </div>
  <p class="hint" id="repo-hint">${t('Like acme/shop, or https://gitlab.com/group/project.')}</p>
  ${error ? `<p class="error" role="alert">${esc(error)}</p>` : ''}
</form>`
}

/** The whole panel for one answer of the worker. */
export function render(answer: BoardAnswer | null, now: number, formError = '', ui: Ui = DEFAULT_UI, live: LiveView | null = null): string {
  if (answer === null) return `<p class="quiet-text">${t('Loading…')}</p>`

  if (live?.state === 'ok' && live.asks) ui = { ...ui, asks: live.asks }

  if (answer.state === 'no-repo') {
    return `<section class="welcome">
  <h1>Squad board</h1>
  <p>${t('Where each topic of your squad stands, step by step, and what needs your decision. Experimental: it may break with any release.')}</p>
  ${repoForm('', formError)}
</section>`
  }

  const head = (status: string) => `<header class="top">
  <h1 title="${esc(answer.repo)}">${esc(answer.repo)}</h1>
  ${refresh()}
  <p class="status">${status}</p>
</header>`

  if (answer.state === 'error') {
    const why = `<p class="error" role="alert">${esc(answer.message)}</p>`
    // The web page draws this too: web/page.ts takes the button and the form away.
    if (answer.forge) return `${head(t('Cannot read GitLab.'))}\n${why}\n${changeRepo()}`
    return `${head(t('Cannot read GitHub.'))}
${why}
${repoForm(answer.repo, formError)}`
  }

  const read = duration(now - answer.fetchedAt)
  const movedCount = answer.stations.flatMap((s) => s.cards).filter((c) => c.moved && c.moved.at > ui.seenAt).length
  const updated = now - answer.fetchedAt < 60_000 ? t('Updated just now.') : t('Updated {time} ago.', { time: read })
  // Orca's panel is narrow and the building comes first: one line above it, the rest under it.
  const bar = `<header class="top bar">
  <h1 title="${esc(answer.repo)}">${esc(answer.repo.split('/').pop())}</h1>
  ${movedCount > 0 ? `<button type="button" class="link" data-seen title="${t('{n} changed since your last look. Press to mark as seen.', { n: movedCount })}" aria-label="${t('{n} changed since your last look, mark as seen', { n: movedCount })}">${movedCount === 1 ? t('1 new') : t('{n} new', { n: movedCount })}</button>` : ''}
  <span class="tabs">${(['building', 'list'] as const).map((v) => `<button type="button" data-view="${v}" aria-pressed="${ui.view === v}">${v === 'building' ? t('Building') : t('List')}</button>`).join('')}</span>${refresh(t('{updated} Refresh now', { updated }))}
</header>`
  const status = `${updated}${
    movedCount > 0 ? ` <button type="button" class="link" data-seen>${t('{n} changed since your last look, mark as seen', { n: movedCount })}</button>` : ''
  }`

  const shipped = shippedList(answer.shipped, now, ui.shippedOpen, answer.forge, Boolean(ui.view))
  const foot = `<p class="foot">${changeRepo()}<span>${ui.view === 'list' ? `${updated} ` : ''}${t('Experimental')}</span></p>`
  if (ui.view === 'building') {
    // src/page.ts puts the building (src/stage.ts) in the place of `data-stage`: the sky above, what
    // shipped in the ground below.
    const source =
      live === null
        ? t("Looking for the squad's server…")
        : live.state === 'ok'
          ? live.server === undefined
            ? t("Live from the squad's server. Press a floor to look inside.")
            : t('Live from {server}. Press a floor to look inside.', { server: esc(live.server) })
          : t('No live activity: {reason}. Showing what {forge} says.', { reason: esc(live.reason ?? t("the squad's server did not answer")), forge: answer.forge ? 'GitLab' : 'GitHub' })
    return `<div class="sky">${bar}
${needsSection(answer, now, ui, answer.forge)}</div>
<div data-stage></div>
<div class="soil"><p class="hint live-source">${updated} ${source}</p>
${shipped}
${foot}</div>`
  }
  return `${ui.view ? bar : head(status)}
${focus(answer, now, ui, answer.forge)}
${shipped}
${foot}`
}
