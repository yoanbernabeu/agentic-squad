// What the web page keeps, lets through and does on a press: without a browser, so the tests can
// import it. web/client.ts acts as soon as it is imported.
import type { BoardAnswer, Forge } from '../src/protocol'
import { DEFAULT_UI, openableUrl, type Ui } from '../src/view'
import type { Language } from '../src/words'

// ---------- read-only ----------

/** What a button of the web page may carry: what it shows, never what it changes. */
const PRESSES = ['data-view', 'data-floor-close', 'data-goto', 'data-toggle', 'data-outside', 'data-seen', 'data-refresh']
const NEVER = ['form', 'input', 'select', 'textarea']
const TAG = /<(\/?)([a-z][a-z0-9]*)((?:\s+[^\s"'<>\/=]+(?:\s*=\s*(?:"[^"]*"|'[^']*'))?)*)\s*\/?>|</gi
const ATTRIBUTE = /([^\s"'<>\/=]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'))?/g

/** The one way in for the HTML that both boards share (src/view.ts): the buttons and links of the
 *  list above stay, any other one goes with what it holds, and so does every form. A link opens a
 *  page of the forge, in a new tab; to anywhere else it is text. What is not written as the drawing
 *  writes it is text too. */
export function readOnly(html: string, forge?: Forge): string {
  let out = ''
  let from = 0
  /** The element being left out, and how many of its name are open. */
  let dropped = ''
  let depth = 0
  let plain = false
  for (const m of html.matchAll(TAG)) {
    if (!dropped) out += html.slice(from, m.index)
    from = m.index + m[0].length
    const [tag, end, written = '', attributes = ''] = m
    const name = written.toLowerCase()
    if (dropped) {
      if (name === dropped) depth += end ? -1 : 1
      if (depth === 0) dropped = ''
      continue
    }
    if (!name) {
      out += '&lt;'
      continue
    }
    if (end) {
      out += name === 'a' && plain ? '</span>' : NEVER.includes(name) ? '' : tag
      if (name === 'a') plain = false
      continue
    }
    const given = [...attributes.matchAll(ATTRIBUTE)].map((a) => [a[1].toLowerCase(), (a[2] ?? a[3] ?? '').replace(/"/g, '&quot;')])
    const data = given.map(([key]) => key).filter((key) => key.startsWith('data-'))
    const stays =
      name === 'button' ? data.length > 0 && data.every((key) => PRESSES.includes(key))
      : name === 'a' ? data.length === 1 && data[0] === 'data-external'
      : !NEVER.includes(name)
    if (!stays) {
      if (name !== 'input') [dropped, depth] = [name, 1]
    } else if (name === 'a') {
      const of = (key: string) => given.find(([k]) => k === key)?.[1]
      const look = of('class') ? ` class="${of('class')}"` : ''
      plain = !openableUrl((of('href') ?? '').replace(/&amp;/g, '&'), forge)
      out += plain ? `<span${look}>` : `<a${look} href="${of('href')}" data-external target="_blank" rel="noopener">`
    } else out += tag
  }
  return dropped ? out : out + html.slice(from)
}

// ---------- what the browser keeps ----------

type Store = Pick<Storage, 'getItem' | 'setItem'>
export type Memory = { get: (key: string) => string | null; set: (key: string, value: string) => void }

/** The browser's storage, which may be refused or full: then nothing is kept. */
export function memory(storage: () => Store): Memory {
  return {
    get(key) {
      try {
        return storage().getItem(key)
      } catch {
        return null
      }
    },
    set(key, value) {
      try {
        storage().setItem(key, value)
      } catch {
        // The page works without it.
      }
    }
  }
}

const VIEW = 'squad-board.view'
const LANGUAGE = 'squad-board.language'
const SEEN = 'squad-board.seenAt'

/** What the page shows when it starts: the view chosen last, no floor open, nothing unfolded. */
export function startUi(kept: Memory, now: number): Ui {
  const seenAt = Number(kept.get(SEEN)) || now
  kept.set(SEEN, String(now))
  return { ...DEFAULT_UI, view: kept.get(VIEW) === 'list' ? 'list' : 'building', floor: null, seenAt, questions: {}, folds: [] }
}

/** The owner's language: the board's, or the last one known while there is no board. */
export function languageFor(answer: BoardAnswer | null, kept: Memory): Language {
  if (answer?.state !== 'ok') return kept.get(LANGUAGE) === 'fr' ? 'fr' : 'en'
  const language = answer.language ?? 'en'
  if (kept.get(LANGUAGE) !== language) kept.set(LANGUAGE, language)
  return language
}

// ---------- what a press does ----------

/** What the page shows after a press, and what is left to do: put the keyboard back on `focus` or on
 *  the `floor` that was closed, go to a topic, read the board again. */
export type Press = { ui: Ui; focus?: string; floor?: string; goto?: number; refresh?: true }

const flip = (list: number[] = [], n: number) => (list.includes(n) ? list.filter((o) => o !== n) : [...list, n])

/** `find` gives the pressed element, or the one around it, that a selector names. */
export function press(ui: Ui, find: (selector: string) => { dataset: DOMStringMap } | null, kept: Memory, now: number): Press | null {
  const view = find('[data-view]')
  if (view) {
    const to = view.dataset.view === 'list' ? 'list' : 'building'
    kept.set(VIEW, to)
    return { ui: { ...ui, view: to }, focus: `[data-view="${to}"]` }
  }
  if (find('[data-floor-close]')) return closeFloor(ui)
  const goto = find('[data-goto]')
  if (goto) return { ui, goto: Number(goto.dataset.goto) }
  if (find('[data-outside]')) return { ui: { ...ui, outsideOpen: !ui.outsideOpen }, focus: '[data-outside]' }
  const toggle = find('[data-toggle]')
  if (toggle) {
    const n = Number(toggle.dataset.toggle)
    return { ui: { ...ui, open: flip(ui.open, n) }, focus: `#topic-${n} [data-toggle]` }
  }
  if (find('[data-seen]')) {
    kept.set(SEEN, String(now))
    return { ui: { ...ui, seenAt: now } }
  }
  return find('[data-refresh]') ? { ui, refresh: true } : null
}

/** A press on a floor of the building: opens it, or closes it when it is the open one. */
export const pressFloor = (ui: Ui, floor: string): Ui => ({ ...ui, floor: ui.floor === floor ? null : floor })

/** The close button of the open floor, or Escape. Null when no floor is open. */
export const closeFloor = (ui: Ui): Press | null => (ui.floor ? { ui: { ...ui, floor: null }, floor: ui.floor } : null)

/** What the person folds or unfolds by themselves, kept for the next drawing. */
export function unfolded(ui: Ui, { dataset, open }: { dataset: DOMStringMap; open: boolean }): Ui {
  if ('shipped' in dataset) return { ...ui, shippedOpen: open }
  const n = Number(dataset.fold)
  return n && Boolean(ui.folds?.includes(n)) !== open ? { ...ui, folds: flip(ui.folds, n) } : ui
}

// ---------- the connection ----------

const RETRY_MS = 5_000

/** One connection to the server while the page is shown, none while it is hidden: the server reads the
 *  bots only while a page is open. `open` starts one, calls back when it is lost, answers how to close. */
export function connection(open: (lost: () => void) => () => void, later: (job: () => void, ms: number) => () => void) {
  let close: (() => void) | null = null
  let cancel: (() => void) | null = null
  const stop = () => {
    cancel?.()
    close?.()
    cancel = close = null
  }
  const start = () => {
    stop()
    close = open(() => {
      stop()
      cancel = later(start, RETRY_MS)
    })
  }
  return { shown: (visible: boolean) => (visible ? start() : stop()) }
}
