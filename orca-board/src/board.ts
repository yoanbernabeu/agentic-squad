// Turns what GitHub answers about the squad's issues into the board: one station per step of the
// flow (squad/FLOW.md), each topic at the station where it stands, those waiting for the owner
// included, and what shipped lately. Pure, so the tests can feed it GitHub answers.
import { languageOf, type Language } from './words'

/** The step labels, in the order of the flow. */
export const STEP_LABELS = [
  'factory:intake',
  'factory:ready-for-spec',
  'factory:spec-changes',
  'factory:spec-review',
  'factory:gate',
  'factory:ready-for-tests',
  'factory:ready-for-dev',
  'factory:in-review',
  'factory:ready-to-release'
] as const
export const NEEDS_HUMAN = 'factory:needs-human'
const IN_PROGRESS = 'factory:in-progress'
const RELEASED = 'factory:released'
/** Waits for other topics to ship (`Depends on #n`, squad/FLOW.md): no bot takes it meanwhile. */
export const BLOCKED = 'factory:blocked'

/** A bot role; its avatar is assets/bots/<role>.png. */
export type Role =
  | 'po'
  | 'spec'
  | 'spec-review'
  | 'gatekeeper'
  | 'tests'
  | 'dev'
  | 'review'
  | 'release'

type StationDef = { id: string; title: string; hint: string; labels: Record<string, Role> }

/** Each station of the line, the labels that put a topic there, and the bot each label wakes. */
export const STATIONS: StationDef[] = [
  { id: 'intake', title: 'Intake', hint: 'The PO writes the brief', labels: { 'factory:intake': 'po' } },
  {
    id: 'spec',
    title: 'Spec',
    hint: 'Written, then reviewed',
    labels: {
      'factory:ready-for-spec': 'spec',
      'factory:spec-changes': 'spec',
      'factory:spec-review': 'spec-review'
    }
  },
  { id: 'gate', title: 'Gate', hint: 'Your policy, applied', labels: { 'factory:gate': 'gatekeeper' } },
  { id: 'tests', title: 'Tests', hint: 'Failing tests, first', labels: { 'factory:ready-for-tests': 'tests' } },
  { id: 'dev', title: 'Dev', hint: 'The code that passes them', labels: { 'factory:ready-for-dev': 'dev' } },
  { id: 'review', title: 'Review', hint: 'One review, fresh eyes', labels: { 'factory:in-review': 'review' } },
  {
    id: 'release',
    title: 'Release',
    hint: 'Merge, tag, notes',
    labels: { 'factory:ready-to-release': 'release' }
  }
]

// ---------- what GitHub answers (the worker's GraphQL query) ----------

export type GhIssue = {
  number: number
  title: string
  url: string
  updatedAt: string
  body?: string
  labels: { nodes: { name: string }[] }
  timelineItems: { nodes: ({ createdAt: string; label?: { name: string } } | null)[] }
  /** `url` and `lastEditedAt` say which comment asks, to find the same question in Orca. */
  comments: { nodes: { body: string; createdAt: string; url?: string; lastEditedAt?: string | null }[] }
  closedByPullRequestsReferences?: {
    nodes: {
      number: number
      url: string
      state: 'OPEN' | 'CLOSED' | 'MERGED'
      isDraft: boolean
      additions: number
      deletions: number
      statusCheckRollup: { state: string } | null
    }[]
  }
}
export type GhShipped = {
  number: number
  title: string
  url: string
  closedAt: string
  comments: { nodes: { body: string }[] }
}
export type GhAnswer = {
  data: {
    repository: {
      profile: { text: string } | null
      topics: { nodes: GhIssue[] }
      /** Closed topics the release bot may still be shipping (see `RELEASING_LABELS`). */
      releasing?: { nodes: GhIssue[] }
      shipped: { nodes: GhShipped[] }
      inbox: { nodes: { labels: { nodes: { name: string }[] } }[] }
      everything?: {
        nodes: {
          number: number
          title: string
          url: string
          createdAt: string
          author: { login: string } | null
          labels: { nodes: { name: string }[] }
        }[]
      }
    } | null
  }
}

// ---------- the board ----------

export type PullRequest = {
  number: number
  url: string
  state: 'draft' | 'open' | 'merged' | 'closed'
  /** The CI checks of its last commit; null when there are none yet. */
  checks: 'pass' | 'fail' | 'running' | null
  additions: number
  deletions: number
}

export type Card = {
  number: number
  /** Stopped on `factory:needs-human`, and the owner has not answered yet (no `human:go` or
   *  `human:no-go`): the line waits for them. Once they answered, the topic only waits for the
   *  gatekeeper to relay it, and shows as a box with `decided`. */
  needsYou: boolean
  title: string
  url: string
  /** The bot whose turn it is, for its avatar. On a waiting topic, the bot that asked; null
   *  when the history does not say which. */
  bot: Role | null
  /** It holds the `factory:in-progress` lock: working on it right now. */
  working: boolean
  /** It carries `factory:blocked`: the topics it waits for, as its `Depends on` lines name them
   *  (empty when none is found in what the board reads); null when it is not blocked. */
  waitsFor: number[] | null
  /** When the topic reached this station (ms since the epoch). */
  since: number
  /** Round trips back to dev after a review (0 on the first pass). */
  reviewRounds: number
  /** Round trips back to spec after a spec review. */
  specRounds: number
  pr: PullRequest | null
  /** The heading of the last bot comment, such as "🔍 review — Fixes needed (round 1)". */
  lastStep: { text: string; at: number } | null
  /** Waiting topics: the question asked, and the policy rule that stopped the line. */
  question: string | null
  rule: string | null
  /** The comment that asks; absent when it was edited since. */
  askedAt?: string
  /** The owner already answered; the gatekeeper has not relayed it yet. */
  decided: 'go' | 'no-go' | null
  /** At `factory:gate` again, after it got past the Gate station (the check before release):
   *  it stays at the furthest station it reached, with the gatekeeper, and never goes back. */
  gateCheck: boolean
  /** What looks wrong: at this station for too long, failing checks, a third review round. */
  flags: Flag[]
  /** Where it was before it moved here, when it moved lately (`trackMoves`): a station id,
   *  `you` (it waited for the owner), `asked` (it stayed, and now waits for the owner), or `new`. */
  moved: { from: string; at: number } | null
}

export type Flag = 'stuck' | 'checks' | 'rounds'
/** A topic at the same station for longer than this looks stuck: the bots move every few minutes. */
export const STUCK_MS = 24 * 3600 * 1000

export type Station = {
  id: string
  n: number
  title: string
  hint: string
  /** The topics standing here, those waiting for the owner first. */
  cards: Card[]
  /** How many of them wait for the owner. */
  waiting: number
}

export type Shipped = { number: number; title: string; url: string; at: number; version: string | null }

export type Outside = { number: number; title: string; url: string; at: number; author: string | null; labels: string[] }

export type Board = {
  repo: string
  fetchedAt: number
  /** Every topic waiting for the owner, the longest wait first. Each also stands at its station,
   *  except one whose history names no step (`stationOf` null). */
  waiting: (Card & { stationOf: string | null })[]
  stations: Station[]
  shipped: Shipped[]
  /** User feedback not triaged yet: discovery's queue. */
  inbox: number
  /** Open issues no bot will ever pick up: no `factory:*` label, and not the feedback label. */
  outside: Outside[]
  /** The feedback label the profile names (`support_label`), read for the next refresh. */
  supportLabel: string
  /** What the names of the squad's bots start with (`bot_prefix`), empty when nothing. */
  botPrefix?: string
  /** The owner's language, when the board speaks it: absent for English. */
  language?: Language
}

const time = (iso: string | undefined, fallback: number) => (iso ? Date.parse(iso) || fallback : fallback)

/** The first line of a bot comment heading (`### <emoji> <bot> — <step>`), without the hashes. */
function heading(body: string): string | null {
  const first = body.split('\n', 1)[0]?.trim() ?? ''
  return first.startsWith('### ') ? first.slice(4).trim() : null
}

/** The policy rule a comment that asks names. */
export function ruleOf(body: string): string | null {
  const r = body.match(/\*\*R(?:ule|ègle)\s*:\*\*\s*([^·\n]+)/)
  return r ? r[1].replace(/`/g, '').trim() : null
}

/** The question and rule of the last escalation (format in .factory/policy.yaml). */
function escalation(comments: GhIssue['comments']['nodes']): Pick<Card, 'question' | 'rule' | 'askedAt'> {
  for (let i = comments.length - 1; i >= 0; i--) {
    const { body, url, lastEditedAt } = comments[i]
    const q = body.match(/\*\*Question\s*:\*\*\s*(.+?)\s*(?:·|\n|$)/)
    if (!q) continue
    return {
      question: q[1].trim(),
      rule: ruleOf(body),
      ...(url && !lastEditedAt ? { askedAt: url } : {})
    }
  }
  return { question: null, rule: null }
}

/** The topics a `Depends on #n` line names, as the squad reads it (squad/FLOW.md): the line starts
 *  with `Depends on` (a list mark and up to 3 spaces allowed), then `#n` references separated by
 *  commas, spaces or `and`, up to the first word that is not one. */
export function dependsOn(texts: string[]): number[] {
  const out: number[] = []
  for (const text of texts) {
    for (const line of text.split('\n')) {
      const m = line.match(/^ {0,3}(?:[-*] +)?depends on\s*:?\s+(.*)$/i)
      if (!m) continue
      for (const token of m[1].split(/\s*,\s*|\s+and\s+|\s+/i)) {
        const ref = token.replace(/[.;]$/, '').match(/^#([1-9]\d*)$/)
        if (!ref) break
        if (!out.includes(Number(ref[1]))) out.push(Number(ref[1]))
      }
    }
  }
  return out
}

function pullRequest(issue: GhIssue): PullRequest | null {
  const prs = issue.closedByPullRequestsReferences?.nodes ?? []
  const pr = prs.find((p) => p.state === 'OPEN') ?? prs.find((p) => p.state === 'MERGED') ?? prs[0]
  if (!pr) return null
  const rollup = pr.statusCheckRollup?.state
  return {
    number: pr.number,
    url: pr.url,
    state: pr.state === 'MERGED' ? 'merged' : pr.state === 'CLOSED' ? 'closed' : pr.isDraft ? 'draft' : 'open',
    checks:
      rollup === 'SUCCESS' ? 'pass' : rollup === 'FAILURE' || rollup === 'ERROR' ? 'fail' : rollup ? 'running' : null,
    additions: pr.additions,
    deletions: pr.deletions
  }
}

function card(issue: GhIssue, bot: Role | null, sinceLabels: string[], now: number): Card {
  const labels = new Set(issue.labels.nodes.map((l) => l.name))
  const events = issue.timelineItems.nodes.filter(
    (e): e is { createdAt: string; label: { name: string } } => Boolean(e?.label)
  )
  const entered = [...events].reverse().find((e) => sinceLabels.includes(e.label.name))
  const count = (name: string) => events.filter((e) => e.label.name === name).length
  const comments = issue.comments.nodes
  const last = [...comments].reverse().find((c) => heading(c.body))
  const asked = labels.has(NEEDS_HUMAN) ? escalation(comments) : { question: null, rule: null }
  return {
    number: issue.number,
    needsYou: labels.has(NEEDS_HUMAN) && !labels.has('human:go') && !labels.has('human:no-go'),
    title: issue.title,
    url: issue.url,
    bot,
    working: labels.has(IN_PROGRESS),
    waitsFor: labels.has(BLOCKED) ? dependsOn([issue.body ?? '', ...comments.map((c) => c.body)]) : null,
    since: time(entered?.createdAt, time(issue.updatedAt, now)),
    reviewRounds: Math.max(0, count('factory:ready-for-dev') - 1),
    specRounds: count('factory:spec-changes'),
    pr: pullRequest(issue),
    lastStep: last ? { text: heading(last.body) as string, at: time(last.createdAt, now) } : null,
    ...asked,
    decided: labels.has('human:go') ? 'go' : labels.has('human:no-go') ? 'no-go' : null,
    gateCheck: false,
    flags: [],
    moved: null
  }
}

const GATE = 'factory:gate'
const GATE_INDEX = STATIONS.findIndex((s) => GATE in s.labels)

/** The station of a step label. The gatekeeper checks twice, after the spec and before the
 *  release (squad/FLOW.md): a topic at the gate that already got further stays at the furthest
 *  station it reached, so the line never seems to go back. */
function stationOf(step: string, history: string[]): { index: number; gateCheck: boolean } {
  const index = STATIONS.findIndex((s) => step in s.labels)
  if (step !== GATE) return { index, gateCheck: false }
  const furthest = Math.max(-1, ...history.map((l) => STATIONS.findIndex((s) => l in s.labels)))
  return furthest > GATE_INDEX ? { index: furthest, gateCheck: true } : { index, gateCheck: false }
}

/** The stations where failing checks are the plan, not a fault: the tests bot pushes tests that
 *  fail before any code exists, and they fail until dev makes them pass (the red phase). */
export const RED_PHASE = ['tests', 'dev']

/** The flags of a topic on the line; one waiting for the owner, or for another topic, is not
 *  stuck: it waits. */
function flagsOf(c: Card, station: string, now: number): Flag[] {
  const out: Flag[] = []
  if (!c.needsYou && c.waitsFor === null && now - c.since > STUCK_MS) out.push('stuck')
  if (c.pr?.checks === 'fail' && !RED_PHASE.includes(station)) out.push('checks')
  if (c.reviewRounds >= 2) out.push('rounds')
  return out
}

/** The order of a station: waiting for the owner, then what looks wrong, then at work, then the
 *  queue, then what waits for another topic; the longest there first. */
const rank = (c: Card) =>
  c.needsYou ? 0 : c.flags.length > 0 ? 1 : c.working ? 2 : c.waitsFor === null ? 3 : 4

/** The bot behind a label, wherever it sits on the line. */
function roleOf(label: string): Role | null {
  for (const s of STATIONS) if (label in s.labels) return s.labels[label]
  return null
}

export function buildBoard(repo: string, answer: GhAnswer, now: number): Board {
  const r = answer.data.repository
  if (!r) throw new Error('Repo not found, or this GitHub account cannot see it.')

  const stations: Station[] = STATIONS.map((s, i) => ({
    id: s.id,
    n: i + 1,
    title: s.title,
    hint: s.hint,
    cards: [],
    waiting: 0
  }))
  const waiting: Board['waiting'] = []

  for (const issue of r.topics.nodes) {
    const labels = issue.labels.nodes.map((l) => l.name)
    // The step labels it got, oldest first.
    const steps = issue.timelineItems.nodes
      .map((e) => e?.label?.name)
      .filter((name): name is string => Boolean(name && roleOf(name)))
    if (labels.includes(NEEDS_HUMAN)) {
      // Where it stopped, and who asked: the step label it still carries, otherwise the last step
      // label it got before `factory:needs-human`. It stays at that station, lit.
      const step = labels.find((l) => roleOf(l)) ?? steps[steps.length - 1] ?? ''
      const { index, gateCheck } = stationOf(step, steps)
      const waits = card(issue, roleOf(step), [NEEDS_HUMAN], now)
      waits.gateCheck = gateCheck
      if (waits.needsYou) waiting.push({ ...waits, stationOf: index < 0 ? null : STATIONS[index].id })
      if (index >= 0) {
        stations[index].cards.push(waits)
        if (waits.needsYou) stations[index].waiting++
      }
      continue
    }
    const label = labels.find((l) => roleOf(l))
    if (!label) continue
    const { index, gateCheck } = stationOf(label, steps)
    if (index < 0) continue
    const c = card(issue, roleOf(label), gateCheck ? [GATE] : Object.keys(STATIONS[index].labels), now)
    c.gateCheck = gateCheck
    stations[index].cards.push(c)
  }

  // Merging the PR closes the issue before the release bot is done (tag, notes, `released`):
  // until then the topic stays at Release. A day without news means it was closed for good.
  const release = stations.findIndex((s) => s.id === 'release')
  const open = new Set(r.topics.nodes.map((i) => i.number))
  for (const issue of r.releasing?.nodes ?? []) {
    const labels = issue.labels.nodes.map((l) => l.name)
    if (open.has(issue.number) || labels.includes(RELEASED)) continue
    if (now - time(issue.updatedAt, 0) > STUCK_MS) continue
    stations[release].cards.push(card(issue, 'release', ['factory:ready-to-release'], now))
  }

  // The topics waiting for the owner first, then the longest wait: it is the one to look at.
  waiting.sort((a, b) => a.since - b.since)
  for (const s of stations) {
    for (const c of s.cards) c.flags = flagsOf(c, s.id, now)
    s.cards.sort((a, b) => rank(a) - rank(b) || a.since - b.since)
  }

  const profile = r.profile?.text ?? ''
  const supportLabel =
    profile.match(/^support_label:\s*["']?([\w:.-]+)/m)?.[1] ?? 'support'
  const language = languageOf(profile)
  const botPrefix = profile.match(/^bot_prefix:\s*["']?([\w-]+)/m)?.[1]
  const inbox = r.inbox.nodes.filter(
    (i) => !i.labels.nodes.some((l) => l.name === `${supportLabel}:triaged`)
  ).length

  const outside = (r.everything?.nodes ?? [])
    .map((i) => ({ ...i, names: i.labels.nodes.map((l) => l.name) }))
    .filter((i) => !i.names.some((n) => n.startsWith('factory:') || n === supportLabel || n.startsWith(`${supportLabel}:`)))
    .map((i) => ({
      number: i.number,
      title: i.title,
      url: i.url,
      at: time(i.createdAt, now),
      author: i.author?.login ?? null,
      labels: i.names
    }))

  const weekAgo = now - 7 * 24 * 3600 * 1000
  const shipped = r.shipped.nodes
    .map((s) => ({
      number: s.number,
      title: s.title,
      url: s.url,
      at: time(s.closedAt, now),
      version: s.comments.nodes.map((c) => c.body.match(/\bv\d+\.\d+\.\d+\b/)?.[0]).find(Boolean) ?? null
    }))
    .filter((s) => s.at >= weekAgo)

  return { repo, fetchedAt: now, waiting, stations, shipped, inbox, outside, supportLabel, ...(botPrefix ? { botPrefix } : {}), ...(language === 'en' ? {} : { language }) }
}


// ---------- what moved: the worker keeps where each topic stood, between two reads ----------

/** Where each topic stands, by number: a station id, `you` while it waits for the owner
 *  (`you@<station>` at a station), or `off` for a waiting topic with no station. */
export type Positions = Record<string, string>
export type Moves = Record<string, { from: string; at: number }>
/** A move stays marked this long, or until the owner says they saw it. */
export const MOVE_MS = 24 * 3600 * 1000

const place = (c: Card, station: string | null) => (c.needsYou ? `you@${station ?? 'off'}` : (station ?? 'off'))
/** What the panel says it came from: the station, or `you`. */
const from = (position: string) => (position.startsWith('you@') ? 'you' : position)

/** The positions of the board now. */
export function positionsOf(board: Board): Positions {
  const out: Positions = {}
  for (const s of board.stations) for (const c of s.cards) out[c.number] = place(c, s.id)
  for (const c of board.waiting) if (c.stationOf === null) out[c.number] = place(c, null)
  return out
}

/** Marks each card that moved since `before` (null on the first read: nothing is marked), keeps
 *  the marks of earlier moves younger than MOVE_MS, and answers what to keep for the next read
 *  and the topics that newly wait for the owner. Changes the cards of `board`. */
export function trackMoves(
  board: Board,
  before: Positions | null,
  moves: Moves,
  now: number
): { positions: Positions; moves: Moves; newlyWaiting: Card[] } {
  const positions = positionsOf(board)
  const kept: Moves = {}
  const newlyWaiting: Card[] = []
  const cards = [...board.stations.flatMap((s) => s.cards), ...board.waiting.filter((c) => c.stationOf === null)]
  for (const c of cards) {
    const key = String(c.number)
    const was = before?.[key]
    if (before && was !== positions[key]) {
      // Only a change of station or of waiting counts: `you@dev` to `dev` is the answer relayed.
      // At the same station, only its waiting changed: a new question, or the answer relayed.
      const stayed = was !== undefined && was.replace(/^you@/, '') === positions[key].replace(/^you@/, '')
      kept[key] = { from: was === undefined ? 'new' : stayed && c.needsYou ? 'asked' : from(was), at: now }
      if (c.needsYou && !was?.startsWith('you@')) newlyWaiting.push(c)
    } else if (moves[key] && now - moves[key].at < MOVE_MS) {
      kept[key] = moves[key]
    }
    c.moved = kept[key] ?? null
  }
  // The waiting list holds copies of the cards at stations: give them the same mark.
  for (const w of board.waiting) w.moved = kept[String(w.number)] ?? null
  return { positions, moves: kept, newlyWaiting }
}

/** `owner/name`, as GitHub and .factory/project.yaml write it. */
export function isRepo(value: string): boolean {
  return /^[\w.-]+\/[\w.-]+$/.test(value)
}

/** The labels a squad topic carries: the query asks GitHub for issues with any of them. */
export const TOPIC_LABELS = [...STEP_LABELS, NEEDS_HUMAN]
/** The labels of a closed topic the release bot is still shipping. */
export const RELEASING_LABELS = [IN_PROGRESS, 'factory:ready-to-release']
export { RELEASED }
