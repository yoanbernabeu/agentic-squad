// The panel's page: asks the worker for the board, draws it with src/view.ts, and redraws when
// the worker posts a change or the person changes what they see (line or bots, filter, search,
// a topic shown whole). Links open in the browser through Orca, on a click. What the person chose
// is kept in the plugin's storage, with the time of their last visit, to mark what moved since.
import type { BoardAnswer } from './protocol'
import { DEFAULT_UI, render, type Ui } from './view'

const UI = 'ui'
const SEEN = 'seenAt'

const root = document.getElementById('board') as HTMLElement
let answer: BoardAnswer | null = null
let formError = ''
let ui: Ui = { ...DEFAULT_UI, seenAt: Date.now() }
/** True while the person types a repo: a redraw would wipe the field. */
let editing = false

function draw(): void {
  if (editing) return
  // The search field is drawn again on each key: keep its focus and caret.
  const active = document.activeElement as HTMLInputElement | null
  const keep = active?.id === 'search' ? { start: active.selectionStart, end: active.selectionEnd } : null
  root.innerHTML = render(answer, Date.now(), formError, ui)
  if (keep) {
    const search = root.querySelector('#search') as HTMLInputElement | null
    search?.focus()
    search?.setSelectionRange(keep.start, keep.end)
  }
}

/** Changes what the person sees, draws it, and keeps it for the next visit. */
function choose(change: Partial<Ui>): void {
  ui = { ...ui, ...change }
  draw()
  const { view, filter, shippedOpen } = ui
  void orca.storage.set(UI, { view, filter, shippedOpen }).catch(() => undefined)
}

/** Brings a topic or a station into view and lights it for a moment. */
function jump(selector: string): void {
  const target = root.querySelector(selector) as HTMLElement | null
  if (!target) return
  target.scrollIntoView({ behavior: 'smooth', block: 'center', inline: 'center' })
  target.focus({ preventScroll: true })
  target.classList.remove('flash')
  void target.offsetWidth
  target.classList.add('flash')
}

async function load(force = false): Promise<void> {
  root.classList.add('busy')
  try {
    answer = (await orca.plugin.request('board.get', { force })) as BoardAnswer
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
    answer = (await orca.plugin.request('issues.bringIn', { numbers, to })) as BoardAnswer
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
    answer = (await orca.plugin.request('repo.set', { repo })) as BoardAnswer
  } catch (error) {
    formError = error instanceof Error ? error.message : String(error)
  }
  draw()
}

root.addEventListener('click', (event) => {
  const target = event.target as HTMLElement
  const el = (selector: string) => target.closest(selector) as HTMLElement | null

  const topic = el('[data-jump]')
  if (topic) {
    event.preventDefault()
    // A filter may hide it: show everything first.
    if (ui.filter !== 'all' || ui.query) choose({ filter: 'all', query: '' })
    jump(`#topic-${CSS.escape(topic.dataset.jump ?? '')}`)
    return
  }
  const station = el('[data-jump-station]')
  if (station) {
    if (ui.view !== 'line') choose({ view: 'line' })
    jump(`#station-${CSS.escape(station.dataset.jumpStation ?? '')}`)
    return
  }
  const toggle = el('[data-toggle]')
  if (toggle) {
    const n = Number(toggle.dataset.toggle)
    choose({ open: ui.open.includes(n) ? ui.open.filter((o) => o !== n) : [...ui.open, n] })
    ;(root.querySelector(`#topic-${n} [data-toggle]`) as HTMLElement | null)?.focus()
    return
  }
  const bring = el('[data-bring]') as HTMLButtonElement | null
  if (bring) {
    void bringIn(bring)
    return
  }
  const view = el('[data-view]')
  if (view) return choose({ view: view.dataset.view as Ui['view'] })
  const filter = el('[data-filter]')
  if (filter) return choose({ filter: filter.dataset.filter as Ui['filter'] })
  if (el('[data-seen]')) {
    choose({ seenAt: Date.now() })
    void orca.storage.set(SEEN, ui.seenAt).catch(() => undefined)
    return
  }

  const anchor = el('a[data-external]') as HTMLAnchorElement | null
  if (anchor) {
    event.preventDefault()
    const url = anchor.getAttribute('href') ?? ''
    if (url.startsWith('https://github.com/')) void orca.shell?.openExternal(url)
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

root.addEventListener('input', (event) => {
  const input = event.target as HTMLInputElement
  if (input.id === 'search') choose({ query: input.value })
})

// <details> opens by itself: remember it, without a redraw that would fight the click.
root.addEventListener(
  'toggle',
  (event) => {
    const details = event.target as HTMLDetailsElement
    if (details.matches('[data-shipped]') && details.open !== ui.shippedOpen) {
      ui = { ...ui, shippedOpen: details.open }
      const { view, filter, shippedOpen } = ui
      void orca.storage.set(UI, { view, filter, shippedOpen }).catch(() => undefined)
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
      view: saved?.view === 'bots' ? 'bots' : 'line',
      filter: ['all', 'you', 'wrong', 'working'].includes(saved?.filter as string) ? (saved?.filter as Ui['filter']) : 'all',
      shippedOpen: saved?.shippedOpen === true,
      seenAt: typeof seenAt === 'number' ? seenAt : Date.now()
    }
    await orca.storage.set(SEEN, Date.now())
  } catch {
    // No storage: the defaults do.
  }
}

void restore().then(() => load())
