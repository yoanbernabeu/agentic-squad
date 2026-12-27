// The panel's page: asks the worker for the board, draws it with src/view.ts, and redraws when
// the worker posts a change or the person changes what they see (a topic shown whole, the issues
// no bot picks up shown one by one). Links open in the browser through Orca, on a click. What the person chose
// is kept in the plugin's storage, with the time of their last visit, to mark what moved since.
import type { BoardAnswer } from './protocol'
import type { Decision } from './ask'
import type { Crew, LiveAnswer } from './live'
import { buildScene } from './scene'
import { Stage } from './stage'
import { DEFAULT_UI, floorOf, openableUrl, render, type Ui } from './view'

const UI = 'ui'
const SEEN = 'seenAt'
/** The longest Orca lets a request last: a GitLab project takes one call per list and per topic. */
const PATIENCE = { timeoutMs: 120_000 }

const root = document.getElementById('board') as HTMLElement
let answer: BoardAnswer | null = null
let formError = ''
let ui: Ui = { ...DEFAULT_UI, seenAt: Date.now(), view: 'building', floor: null }
let live: LiveAnswer | null = null
/** How often the panel asks what the bots do, while it is shown: Orca closes a hidden panel. */
const LIVE_MS = 12_000
/** The building: one canvas for the whole visit, put back in each new page. */
let stage: Stage | null = null
/** True while the person types a repo: a redraw would wipe the field. */
let editing = false

function draw(): void {
  if (editing) return
  const now = Date.now()
  const scene = answer?.state === 'ok' && ui.view === 'building' ? buildScene(answer, live, now) : null
  // A redraw replaces the page: keep the floor that has the focus, and how far a question was read.
  const focused = document.activeElement?.closest('.stage') ? (document.activeElement as HTMLElement) : null
  const scrolled = root.querySelector('.prose')?.scrollTop ?? 0
  root.innerHTML = render(answer, now, formError, ui, scene, live)
  const prose = root.querySelector('.prose')
  if (prose) prose.scrollTop = scrolled
  const slot = root.querySelector('[data-stage]')
  if (slot && scene) {
    stage ??= new Stage(document, (floor) => choose({ floor, openError: undefined }))
    slot.replaceWith(stage.root)
    stage.show(scene, floorOf(scene, ui))
    focused?.focus()
  }
}

/** Asks what the bots do now, and draws it when it changed. */
async function look(): Promise<void> {
  if (answer?.state !== 'ok' || ui.view !== 'building') return
  const before = JSON.stringify(live)
  try {
    live = (await orca.plugin.request('live.get', {}, PATIENCE)) as LiveAnswer
  } catch (error) {
    live = { state: 'none', reason: error instanceof Error ? error.message : String(error) }
  }
  if (JSON.stringify(live) === before) return
  // While a question is open, only the building moves: nothing shifts under the owner's pointer.
  if (ui.answering && stage && answer?.state === 'ok') {
    const scene = buildScene(answer, live, Date.now())
    stage.show(scene, floorOf(scene, ui))
  } else draw()
}

const said = (error: unknown) => (error instanceof Error ? error.message : String(error))

/** Opens the question of a topic, read again on GitHub: what is shown is what will be answered. */
async function openQuestion(number: number): Promise<void> {
  choose({ answering: { number, step: 'reading' } })
  try {
    const question = await orca.plugin.request('topic.question', { number }, PATIENCE)
    if (ui.answering?.number === number) choose({ answering: { number, step: 'ask', question } })
  } catch (error) {
    if (ui.answering?.number === number) choose({ answering: { number, step: 'failed', error: said(error) } })
  }
}

async function send(decision: Decision): Promise<void> {
  const a = ui.answering
  if (!a?.question || a.step === 'sending') return
  choose({ answering: { ...a, step: 'sending' } })
  try {
    answer = (await orca.plugin.request('topic.decide', { number: a.number, token: a.question.token, decision }, PATIENCE)) as BoardAnswer
    choose({ answering: null })
  } catch (error) {
    choose({ answering: { number: a.number, step: 'failed', error: said(error) } })
  }
}

async function openBot(bot: Crew): Promise<void> {
  choose({ openError: undefined })
  try {
    await orca.plugin.request('bot.open', { bot }, PATIENCE)
  } catch (error) {
    choose({ openError: said(error) })
  }
}

function save(): void {
  const { shippedOpen, view } = ui
  void orca.storage.set(UI, { shippedOpen, view }).catch(() => undefined)
}

/** Changes what the person sees, draws it, and keeps it for the next visit. */
function choose(change: Partial<Ui>): void {
  ui = { ...ui, ...change }
  draw()
  save()
}

async function load(force = false): Promise<void> {
  root.classList.add('busy')
  try {
    answer = (await orca.plugin.request('board.get', { force }, PATIENCE)) as BoardAnswer
  } finally {
    root.classList.remove('busy')
    draw()
  }
}

/** Adds the label that brings issues outside the squad in, then shows the board read again. */
async function bringIn(button: HTMLButtonElement): Promise<void> {
  const numbers = (button.dataset.bring ?? '').split(',').map(Number).filter(Boolean)
  const to = button.dataset.to === 'po' ? 'po' : 'discovery'
  root.querySelectorAll<HTMLButtonElement>('[data-bring]').forEach((b) => (b.disabled = true))
  button.textContent = 'Adding the label…'
  try {
    answer = (await orca.plugin.request('issues.bringIn', { numbers, to }, PATIENCE)) as BoardAnswer
    ui = { ...ui, bringError: undefined }
  } catch (error) {
    ui = { ...ui, bringError: error instanceof Error ? error.message : String(error) }
    await load(true)
    return
  }
  draw()
}

async function follow(repo: string): Promise<void> {
  formError = ''
  editing = false
  try {
    answer = (await orca.plugin.request('repo.set', { repo }, PATIENCE)) as BoardAnswer
  } catch (error) {
    formError = error instanceof Error ? error.message : String(error)
  }
  draw()
}

root.addEventListener('click', (event) => {
  const target = event.target as HTMLElement
  const el = (selector: string) => target.closest(selector) as HTMLElement | null

  if (el('[data-outside]')) return choose({ outsideOpen: !ui.outsideOpen })
  const toggle = el('[data-toggle]')
  if (toggle) {
    const n = Number(toggle.dataset.toggle)
    choose({ open: ui.open.includes(n) ? ui.open.filter((o) => o !== n) : [...ui.open, n] })
    ;(root.querySelector(`#topic-${n} [data-toggle]`) as HTMLElement | null)?.focus()
    return
  }
  const view = el('[data-view]')
  if (view) {
    choose({ view: view.dataset.view === 'list' ? 'list' : 'building' })
    ;(root.querySelector(`[data-view="${ui.view}"]`) as HTMLElement | null)?.focus()
    void look()
    return
  }
  const asked = el('[data-answer]')
  if (asked) return void openQuestion(Number(asked.dataset.answer))
  if (el('[data-answer-close]')) return choose({ answering: null })
  if (el('[data-decide-no]') && ui.answering) return choose({ answering: { ...ui.answering, step: 'no-go' } })
  if (el('[data-decide-back]') && ui.answering) return choose({ answering: { ...ui.answering, step: 'ask' } })
  const decided = el('[data-decide]')
  if (decided) return void send(decided.dataset.decide === 'go' ? 'go' : 'no-go')
  const opened = el('[data-open-bot]')
  if (opened) return void openBot(opened.dataset.openBot as Crew)
  const bring = el('[data-bring]') as HTMLButtonElement | null
  if (bring) {
    void bringIn(bring)
    return
  }
  if (el('[data-seen]')) {
    choose({ seenAt: Date.now() })
    void orca.storage.set(SEEN, ui.seenAt).catch(() => undefined)
    return
  }

  const anchor = el('a[data-external]') as HTMLAnchorElement | null
  if (anchor) {
    event.preventDefault()
    const url = anchor.getAttribute('href') ?? ''
    const forge = answer && answer.state !== 'no-repo' ? answer.forge : undefined
    if (openableUrl(url, forge)) void orca.shell?.openExternal(url)
    return
  }
  if (el('[data-refresh]')) void load(true)
  if (el('[data-change-repo]')) {
    answer = { state: 'no-repo' }
    formError = ''
    draw()
    ;(root.querySelector('#repo') as HTMLInputElement | null)?.focus()
  }
})

// <details> opens by itself: remember it, without a redraw that would fight the click.
root.addEventListener(
  'toggle',
  (event) => {
    const details = event.target as HTMLDetailsElement
    if (details.matches('[data-shipped]') && details.open !== ui.shippedOpen) {
      ui = { ...ui, shippedOpen: details.open }
      save()
    }
  },
  true
)

root.addEventListener('focusin', (event) => {
  if ((event.target as HTMLElement).id === 'repo') editing = true
})
root.addEventListener('focusout', (event) => {
  if ((event.target as HTMLElement).id === 'repo') editing = false
})

root.addEventListener('submit', (event) => {
  const form = (event.target as HTMLElement).closest('[data-repo-form]') as HTMLFormElement | null
  if (!form) return
  event.preventDefault()
  const value = (form.elements.namedItem('repo') as HTMLInputElement).value
  void follow(value)
})

// The worker looks again every minute and posts the board when it changed.
orca.plugin.on('board.changed', (next) => {
  answer = next as BoardAnswer
  draw()
})

// Keep "for 12 min" honest between two answers.
setInterval(draw, 30_000)

/** What the person chose last time, and when they last looked: moves after it are marked. */
async function restore(): Promise<void> {
  try {
    const saved = (await orca.storage.get(UI)) as Partial<Ui> | null
    const seenAt = await orca.storage.get(SEEN)
    ui = {
      ...ui,
      shippedOpen: saved?.shippedOpen === true,
      view: saved?.view === 'list' ? 'list' : 'building',
      seenAt: typeof seenAt === 'number' ? seenAt : Date.now()
    }
    await orca.storage.set(SEEN, Date.now())
  } catch {
    // No storage: the defaults do.
  }
}

void restore()
  .then(() => load())
  .then(() => look())
setInterval(() => void look(), LIVE_MS)
