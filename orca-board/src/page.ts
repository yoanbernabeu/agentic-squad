// Puts what src/view.ts draws in the page, with the building (src/stage.ts) in its place: the same for
// Orca's panel (src/panel.ts) and for the web page (web/client.ts), which filters the HTML first.
import type { LiveView } from './live'
import type { BoardAnswer } from './protocol'
import { buildScene } from './scene'
import type { Stage } from './stage'
import { floorPanel, render, type Ui } from './view'

const PRESSED = 'button, a'

/** The page on `root`. `clean` is what every HTML goes through before it is written there. */
export function pageOn(root: HTMLElement, stage: Pick<Stage, 'root' | 'drawer' | 'show'>, clean: (html: string) => string = (html) => html) {
  /** What the page and the open floor show now: written again only when it changes. */
  let page = ''
  let room = ''
  const active = () => root.ownerDocument.activeElement as HTMLElement | null

  /** The building and its open floor, in place: the page around does not move. */
  function building(answer: BoardAnswer | null, now: number, ui: Ui, live: LiveView | null): void {
    if (answer?.state !== 'ok' || ui.view !== 'building') return
    const scene = buildScene(answer, live, now)
    const html = floorPanel(answer, scene, live, now, ui)
    if (html !== room) {
      room = html
      const { drawer } = stage
      const had = drawer.contains(active()) ? [...drawer.querySelectorAll(PRESSED)].indexOf(active() as Element) : -1
      drawer.innerHTML = clean(html)
      if (had >= 0) (drawer.querySelectorAll(PRESSED)[had] as HTMLElement | undefined)?.focus({ preventScroll: true })
    }
    stage.show(scene, html ? (ui.floor ?? null) : null)
  }

  function draw(answer: BoardAnswer | null, now: number, ui: Ui, live: LiveView | null, formError = ''): void {
    const html = render(answer, now, formError, ui, live)
    if (html !== page) {
      page = html
      const inside = stage.root.contains(active()) ? active() : null
      const scrolled = root.querySelector('.prose')?.scrollTop ?? 0
      root.innerHTML = clean(html)
      root.dataset.shows = answer?.state === 'ok' ? ui.view : 'list'
      // The building first: without it the page is short, and reading a scroll would move it.
      root.querySelector('[data-stage]')?.replaceWith(stage.root)
      const prose = root.querySelector('.prose')
      if (prose && scrolled) prose.scrollTop = scrolled
      inside?.focus({ preventScroll: true })
    }
    building(answer, now, ui, live)
  }

  return { draw, building }
}
