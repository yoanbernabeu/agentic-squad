// The squad board in a plain browser: the drawing of Orca's panel (src/page.ts), live through SSE and
// read-only: web/page.ts filters what is drawn. The server reads the bots only while a page is
// connected, so a hidden page closes its connection.
import type { LiveView } from '../src/live'
import { pageOn } from '../src/page'
import type { BoardAnswer } from '../src/protocol'
import { Stage } from '../src/stage'
import type { FullQuestion } from '../src/view'
import { speak } from '../src/words'
import { closeFloor, connection, languageFor, memory, press, pressFloor, readOnly, startUi, unfolded, type Press } from './page'

const root = document.getElementById('board') as HTMLElement
const kept = memory(() => localStorage)
let answer: BoardAnswer | null = null
let live: LiveView | null = null
let ui = startUi(kept, Date.now())

const stage: Stage = new Stage(document, (floor) => {
  ui = pressFloor(ui, floor)
  draw()
  // Its floor at the top, its details under it: they are still unfolding, so their end is not known.
  if (ui.floor) stage.drawer.scrollIntoView({ block: 'start' })
})
const page = pageOn(root, stage, (html) => readOnly(html, answer && answer.state !== 'no-repo' ? answer.forge : undefined))

function draw(): void {
  const language = languageFor(answer, kept)
  speak(language)
  document.documentElement.lang = language
  page.draw(answer, Date.now(), ui, live)
}

function show(change: Press | null): void {
  if (!change) return
  ui = change.ui
  draw()
  if (change.floor) stage.focus(change.floor)
  if (change.focus) (root.querySelector(change.focus) as HTMLElement | null)?.focus({ preventScroll: true })
  if (change.goto) root.querySelector(`#topic-${change.goto}`)?.scrollIntoView({ block: 'start' })
  if (change.refresh)
    void fetch('/board.json', { cache: 'no-store' })
      .then((r) => r.json())
      .then(boardIs)
      .catch(() => undefined) // the connection says it when it is lost
}

function boardIs(next: BoardAnswer): void {
  answer = next
  if (next.state === 'ok') {
    // A topic that was answered and asks again has another question.
    const waiting = new Set(next.waiting.map((c) => String(c.number)))
    ui = { ...ui, questions: Object.fromEntries(Object.entries(ui.questions ?? {}).filter(([n]) => waiting.has(n))) }
  }
  draw()
}

root.addEventListener('click', (event) => show(press(ui, (selector) => (event.target as Element).closest<HTMLElement>(selector), kept, Date.now())))
document.addEventListener('keydown', (event) => { if (event.key === 'Escape') show(closeFloor(ui)) })
root.addEventListener('toggle', (event) => { ui = unfolded(ui, event.target as HTMLDetailsElement) }, true)

const server = connection(
  (lost) => {
    const events = new EventSource('/events')
    const on = <T>(name: string, got: (data: T) => void) => events.addEventListener(name, (e) => got(JSON.parse((e as MessageEvent).data)))
    on<BoardAnswer>('board', boardIs)
    on<{ live: LiveView; questions: Record<number, FullQuestion> }>('live', (next) => {
      live = next.live
      ui = { ...ui, questions: { ...ui.questions, ...next.questions } }
      draw()
    })
    events.onerror = lost
    return () => events.close()
  },
  (job, ms) => {
    const timer = setTimeout(job, ms)
    return () => clearTimeout(timer)
  }
)
function visible(): void {
  const shown = document.visibilityState === 'visible'
  // Back after a while, a question may be another one: it is read again before it is shown.
  if (!shown) ui = { ...ui, questions: {} }
  else draw()
  server.shown(shown)
}
document.addEventListener('visibilitychange', visible)
visible()

// Keep "for 12 min" honest between two answers.
setInterval(() => { if (document.visibilityState === 'visible') draw() }, 30_000)
