// The board as a building: one floor per station, who works there, what waits there. Pure: it joins
// what the forge says (src/board.ts) and what the server says (src/live.ts), for src/stage.ts to draw.
import { STATIONS, type Board, type Card } from './board'
import type { Crew, LiveAnswer } from './live'
import { t, type Word } from './words'

export type Job = { bot: Crew; topic: number | null; since: number | null; tool: string | null; /** The server sees its agent. */ live?: boolean }
export type Floor = {
  id: string
  title: string
  jobs: Job[]
  /** Topics that wait for a bot of this floor, the longest wait first. */
  queue: number[]
  /** Topics that wait for another topic to ship. */
  held: number[]
  /** Topics that wait for the owner, and who asked. */
  asks: { topic: number; bot: Crew }[]
  /** Topics that look wrong here. */
  wrong: number[]
  /** The bubble: one short line, empty when the floor is quiet. */
  say: string
  tone: 'plain' | 'ask' | 'bad'
}
export type Scene = {
  /** The seven stations, then the machine room (the foreman's). */
  floors: Floor[]
  roof: Floor
  /** The floor each topic is on. */
  place: Record<number, number>
  /** The floor the gatekeeper is on: its own, or the one where it checks a release. */
  gatekeeper: number
  shipped: { topic: number; version: string | null }[]
}

export const GATE_FLOOR = STATIONS.findIndex((s) => s.id === 'gate')
export const MACHINES = STATIONS.length
export const HOME: Record<Crew, number> = {
  po: 0, spec: 1, 'spec-review': 1, gatekeeper: GATE_FLOOR, tests: 3, dev: 4, review: 5, release: 6, foreman: MACHINES, discovery: -1
}
export const DOES: Record<Crew, Word> = {
  po: 'writes the brief',
  spec: 'writes the spec',
  'spec-review': 'reads the spec',
  gatekeeper: 'applies your policy',
  tests: 'writes the tests',
  dev: 'writes the code',
  review: 'reviews the code',
  release: 'ships it',
  discovery: 'sorts the feedback',
  foreman: 'looks after the squad'
}

/** "now", "12m", "3h", "2d". */
export function short(ms: number): string {
  const min = Math.floor(Math.max(0, ms) / 60_000)
  if (min < 1) return t('now')
  if (min < 60) return t('{n}m', { n: min })
  const h = Math.floor(min / 60)
  return h < 24 ? t('{n}h', { n: h }) : t('{n}d', { n: Math.floor(h / 24) })
}

function bubble(f: Floor, now: number): Pick<Floor, 'say' | 'tone'> {
  if (f.asks.length) return { say: f.asks.length === 1 ? t('#{n} needs you', { n: f.asks[0].topic }) : t('{n} need you', { n: f.asks.length }), tone: 'ask' }
  if (f.wrong.length) return { say: f.wrong.length === 1 ? t('#{n} looks stuck', { n: f.wrong[0] }) : t('{n} look stuck', { n: f.wrong.length }), tone: 'bad' }
  const rest = f.queue.length
  const queued = rest ? `, ${t('{n} queued', { n: rest })}` : ''
  if (f.jobs.length === 1) {
    const j = f.jobs[0]
    const what = `${j.topic === null ? t('at work') : `#${j.topic}`}${j.since === null ? '' : `, ${short(now - j.since)}`}`
    return { say: what + queued, tone: 'plain' }
  }
  if (f.jobs.length) return { say: t('{n} at work', { n: f.jobs.length }) + queued, tone: 'plain' }
  if (rest) return { say: rest === 1 ? t('#{n} is next', { n: f.queue[0] }) : t('{n} queued', { n: rest }), tone: 'plain' }
  if (f.held.length) return { say: t('{n} on hold', { n: f.held.length }), tone: 'plain' }
  return { say: '', tone: 'plain' }
}

export function buildScene(board: Board, live: LiveAnswer | null, now: number): Scene {
  const empty = (id: string, title: string): Floor => ({ id, title, jobs: [], queue: [], held: [], asks: [], wrong: [], say: '', tone: 'plain' })
  const floors = [...board.stations.map((s) => empty(s.id, t(s.title as Word))), empty('machines', t('Machine room'))]
  const roof = empty('roof', t('Feedback'))
  const place: Record<number, number> = {}

  board.stations.forEach((s, i) => {
    const f = floors[i]
    for (const c of s.cards as Card[]) {
      place[c.number] = i
      const bot: Crew | null = c.gateCheck ? 'gatekeeper' : c.bot
      if (c.needsYou) f.asks.push({ topic: c.number, bot: bot ?? 'gatekeeper' })
      else if (c.working && bot) f.jobs.push({ bot, topic: c.number, since: null, tool: null })
      else if (c.waitsFor) f.held.push(c.number)
      else f.queue.push(c.number)
      if (!c.needsYou && !c.working && c.flags.some((x) => x !== 'rounds')) {
        f.wrong.push(c.number)
        f.queue = f.queue.filter((n) => n !== c.number)
      }
    }
  })

  // The server knows since when; and it sees a bot at work before, or without, a lock on the forge.
  if (live?.state === 'ok') {
    for (const j of live.jobs) {
      const mine = floors.flatMap((f) => f.jobs).filter((x) => x.bot === j.bot)
      const known = mine.find((x) => x.topic === j.topic) ?? (j.topic === null && mine.length === 1 ? mine[0] : undefined)
      if (known) {
        known.since = j.since
        known.tool = j.tool
        known.live = true
        continue
      }
      if (j.topic === null && mine.length) continue
      const at = j.topic === null ? undefined : place[j.topic]
      // A topic that already left this bot, or waits for the owner: its run is only finishing.
      if (at !== undefined && at !== HOME[j.bot] && j.bot !== 'gatekeeper') continue
      const floor = j.bot === 'discovery' ? roof : floors[j.bot === 'gatekeeper' && at !== undefined ? at : HOME[j.bot]]
      if (floor.asks.some((a) => a.topic === j.topic)) continue
      floor.queue = floor.queue.filter((n) => n !== j.topic)
      floor.wrong = floor.wrong.filter((n) => n !== j.topic)
      floor.jobs.push({ bot: j.bot, topic: j.topic, since: j.since, tool: j.tool, live: true })
    }
  }

  for (const f of [...floors, roof]) Object.assign(f, bubble(f, now))
  if (!roof.say && board.inbox) roof.say = t('{n} to sort', { n: board.inbox })

  const asked = floors.findIndex((f) => f.asks.some((a) => a.bot === 'gatekeeper'))
  const busy = floors.findIndex((f) => f.jobs.some((j) => j.bot === 'gatekeeper'))
  return {
    floors,
    roof,
    place,
    gatekeeper: asked >= 0 ? asked : busy >= 0 ? busy : GATE_FLOOR,
    shipped: board.shipped.map((s) => ({ topic: s.number, version: s.version }))
  }
}
