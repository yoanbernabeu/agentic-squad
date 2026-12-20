// The board page in a plain browser: same drawing as the plugin (view.ts), live through SSE, read-only.
import { DEFAULT_UI, render, type Ui } from '../src/view'

const root = document.getElementById('board') as HTMLElement
let answer: any = null
const SEEN = 'squad-board.seenAt'
let ui: Ui = { ...DEFAULT_UI, seenAt: Number(localStorage.getItem(SEEN)) || Date.now() }
localStorage.setItem(SEEN, String(Date.now()))

function draw(): void {
  root.innerHTML = render(answer, Date.now(), '', ui)
  // Read-only: no buttons that change GitHub, no other repo.
  root.querySelectorAll('[data-bring], [data-change-repo]').forEach((el) => el.remove())
  root.querySelectorAll('a[data-external]').forEach((a) => { a.setAttribute('target', '_blank'); a.setAttribute('rel', 'noopener') })
}

root.addEventListener('click', (event) => {
  const t = event.target as HTMLElement
  const el = (s: string) => t.closest(s) as HTMLElement | null
  if (el('[data-outside]')) { ui = { ...ui, outsideOpen: !ui.outsideOpen }; return draw() }
  const toggle = el('[data-toggle]')
  if (toggle) {
    const n = Number(toggle.dataset.toggle)
    ui = { ...ui, open: ui.open.includes(n) ? ui.open.filter((o) => o !== n) : [...ui.open, n] }
    return draw()
  }
  if (el('[data-seen]')) { ui = { ...ui, seenAt: Date.now() }; localStorage.setItem(SEEN, String(ui.seenAt)); return draw() }
  if (el('[data-refresh]')) void fetch('/board.json', { cache: 'no-store' }).then((r) => r.json()).then((a) => { answer = a; draw() })
})
root.addEventListener('toggle', (e) => {
  const d = e.target as HTMLDetailsElement
  if (d.matches('[data-shipped]')) ui = { ...ui, shippedOpen: d.open }
}, true)

function connect(): void {
  const es = new EventSource('/events')
  es.addEventListener('board', (e) => { answer = JSON.parse((e as MessageEvent).data); draw() })
  es.onerror = () => { es.close(); setTimeout(connect, 5000) }
}
connect()
setInterval(draw, 30_000)
