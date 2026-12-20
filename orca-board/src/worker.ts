// The plugin's worker: it reads the squad's issues with the GitHub CLI (`gh`) already signed in
// on this computer, in one GraphQL query, and answers the panel with the board. It only reads: no
// label, comment or issue is changed from here, but one: on a click, it adds the label that brings
// an issue outside the squad in (`issues.bringIn`). Between two reads it keeps where each topic
// stood, to mark what moved; it says in Orca's status bar how many topics wait for the owner, and
// shows a notification when one starts waiting.
import { execFile } from 'node:child_process'
import { existsSync } from 'node:fs'
import type { OrcaWorkerApi } from 'orca/worker'
import {
  buildBoard,
  isRepo,
  RELEASED,
  RELEASING_LABELS,
  TOPIC_LABELS,
  trackMoves,
  type Board,
  type GhAnswer,
  type Moves,
  type Positions
} from './board'
import type { BoardAnswer } from './protocol'

const REPO = 'repo'
/** Where each topic stood at the last read, and its recent moves: `{ repo, positions, moves }`. */
const TRACK = 'track'
/** The status bar item of orca-plugin.json. */
const STATUS_ITEM = 'squad-board-status'
/** A second panel or a quick reopen reuses the last answer. */
const CACHE_MS = 30_000
/** The bots move cards every few minutes: look again every minute, tell the panels on a change. */
const POLL_MS = 60_000

/** Small on purpose: a few points of GitHub's 5,000 an hour, so a refresh a minute is cheap. */
export const QUERY = `
query($owner: String!, $name: String!, $support: String!) {
  repository(owner: $owner, name: $name) {
    profile: object(expression: "HEAD:.factory/project.yaml") { ... on Blob { text } }
    topics: issues(states: OPEN, first: 50, labels: ${JSON.stringify(TOPIC_LABELS)},
                   orderBy: { field: UPDATED_AT, direction: DESC }) {
      nodes { ...Topic }
    }
    # Merging the PR closes the issue while the release bot still tags and writes the notes.
    releasing: issues(states: CLOSED, first: 10, labels: ${JSON.stringify(RELEASING_LABELS)},
                      orderBy: { field: UPDATED_AT, direction: DESC }) {
      nodes { ...Topic }
    }
    shipped: issues(states: CLOSED, first: 5, labels: ["${RELEASED}"],
                    orderBy: { field: UPDATED_AT, direction: DESC }) {
      nodes { number title url closedAt comments(last: 2) { nodes { body } } }
    }
    inbox: issues(states: OPEN, first: 50, labels: [$support]) {
      nodes { labels(first: 20) { nodes { name } } }
    }
    # Every open issue, newest first: those with no squad label are outside the squad.
    everything: issues(states: OPEN, first: 50, orderBy: { field: CREATED_AT, direction: DESC }) {
      nodes { number title url createdAt author { login } labels(first: 20) { nodes { name } } }
    }
  }
}
fragment Topic on Issue {
  number title url updatedAt body
  labels(first: 20) { nodes { name } }
  timelineItems(last: 20, itemTypes: [LABELED_EVENT]) {
    nodes { ... on LabeledEvent { createdAt label { name } } }
  }
  comments(last: 4) { nodes { body createdAt } }
  closedByPullRequestsReferences(first: 2, includeClosedPrs: true) {
    nodes { number url state isDraft additions deletions statusCheckRollup { state } }
  }
}`

/** Runs `gh` and answers its stdout. Swapped out by the tests. */
export const deps = {
  gh(args: string[]): Promise<string> {
    // Apps started from the Dock do not get the shell's PATH: try the usual install places too.
    const bin =
      ['/opt/homebrew/bin/gh', '/usr/local/bin/gh', '/usr/bin/gh'].find((p) => existsSync(p)) ?? 'gh'
    return new Promise((resolve, reject) => {
      execFile(
        bin,
        args,
        { timeout: 20_000, maxBuffer: 8 * 1024 * 1024 },
        (error: Error | null, stdout: string, stderr: string) => {
          if (error) reject(new Error((stderr || error.message).trim()))
          else resolve(stdout)
        }
      )
    })
  },
  now: () => Date.now()
}

let cache: { repo: string; at: number; answer: BoardAnswer } | null = null
/** The feedback label of the repo's profile, learnt from the previous answer. */
let supportLabel = 'support'
let timer: ReturnType<typeof setInterval> | null = null
let host: OrcaWorkerApi | null = null

/** What a panel shows, without the time it was read: equal means nothing moved. */
function shown(answer: BoardAnswer | undefined): string {
  if (!answer) return ''
  const { fetchedAt: _ignored, ...rest } = answer as BoardAnswer & { fetchedAt?: number }
  return JSON.stringify(rest)
}

async function board(repo: string, force: boolean): Promise<BoardAnswer> {
  const now = deps.now()
  if (!force && cache && cache.repo === repo && now - cache.at < CACHE_MS) return cache.answer
  const [owner, name] = repo.split('/')
  let answer: BoardAnswer
  try {
    const out = await deps.gh([
      'api', 'graphql',
      '-f', `query=${QUERY}`,
      '-f', `owner=${owner}`,
      '-f', `name=${name}`,
      '-f', `support=${supportLabel}`
    ])
    const built = buildBoard(repo, JSON.parse(out) as GhAnswer, now)
    supportLabel = built.supportLabel
    await track(built, now)
    answer = { state: 'ok', ...built }
  } catch (error) {
    answer = { state: 'error', repo, message: explain(error) }
  }
  cache = { repo, at: now, answer }
  await showStatus(answer)
  return answer
}

type Track = { repo: string; positions: Positions; moves: Moves }

/** Marks what moved since the last read, and tells the owner about each topic newly waiting. */
async function track(built: Board, now: number): Promise<void> {
  const orca = host
  if (!orca) return
  const stored = (await orca.storage.get(TRACK)) as Track | null
  const same = stored?.repo === built.repo
  const { positions, moves, newlyWaiting } = trackMoves(
    built,
    same ? stored.positions : null,
    same ? stored.moves : {},
    now
  )
  await orca.storage.set(TRACK, { repo: built.repo, positions, moves })
  for (const c of newlyWaiting) await notify(orca, `${c.bot ?? 'The squad'} asks you, on #${c.number}`, c.question ?? c.title)
}

/** A desktop notification, when the person allowed them; never fails the read. */
async function notify(orca: OrcaWorkerApi, title: string, body: string): Promise<void> {
  if (!orca.grantedCapabilities.includes('notifications:show')) return
  try {
    await orca.host.call('notifications.show', { title, body: body.slice(0, 200) })
  } catch (error) {
    orca.log(`notification: ${String(error)}`)
  }
}

/** The status bar item: how many topics wait for the owner, or how many are on the line. */
async function showStatus(answer: BoardAnswer): Promise<void> {
  const orca = host
  if (!orca || !orca.host.has('statusBar.update')) return
  let item: { text: string; tone: 'neutral' | 'warning' | 'danger'; tooltip: string }
  if (answer.state === 'ok') {
    const waiting = answer.waiting.length
    const onLine = answer.stations.reduce((n, s) => n + s.cards.length, 0)
    item =
      waiting > 0
        ? {
            text: `${waiting} waiting for you`,
            tone: 'warning',
            tooltip: `${answer.repo}: ${answer.waiting.map((c) => `#${c.number}`).join(', ')} wait for you. Open Squad board in the right sidebar. Click to refresh.`
          }
        : {
            text: `${onLine} on the line`,
            tone: 'neutral',
            tooltip: `${answer.repo}: nothing waits for you. Click to refresh.`
          }
  } else if (answer.state === 'error') {
    item = { text: 'Squad board: cannot read', tone: 'danger', tooltip: answer.message }
  } else {
    await orca.host.call('statusBar.update', { id: STATUS_ITEM, visible: false }).catch(() => undefined)
    return
  }
  await orca.host.call('statusBar.update', { id: STATUS_ITEM, ...item, visible: true }).catch((e) => orca.log(String(e)))
}

/** One refresh of the stored repo; posts the board to open panels when it changed. */
export async function poll(): Promise<void> {
  const orca = host
  if (!orca) return
  const value = await orca.storage.get(REPO)
  if (typeof value !== 'string' || !isRepo(value)) return
  const before = cache?.repo === value ? shown(cache.answer) : ''
  const answer = await board(value, true)
  if (shown(answer) !== before) orca.panels.post('board.changed', answer)
}

/** A short, actionable message for the panel. */
function explain(error: unknown): string {
  const message = error instanceof Error ? error.message : String(error)
  if (/ENOENT|command not found/i.test(message))
    return 'The GitHub CLI (gh) is not installed on this computer. Install it, then run `gh auth login`.'
  if (/auth login|not logged|authentication/i.test(message))
    return 'The GitHub CLI is not signed in on this computer. Run `gh auth login`.'
  if (/Could not resolve to a Repository|Repo not found|404/i.test(message))
    return 'Repo not found, or the GitHub account signed in here cannot see it.'
  return message.split('\n')[0].slice(0, 200)
}

export default function activate(orca: OrcaWorkerApi): void {
  host = orca
  const storedRepo = async () => {
    const value = await orca.storage.get(REPO)
    return typeof value === 'string' && isRepo(value) ? value : null
  }

  orca.panels.handle('board.get', async ({ force }) => {
    const repo = await storedRepo()
    return repo ? board(repo, Boolean(force)) : { state: 'no-repo' as const }
  })

  orca.panels.handle('repo.set', async ({ repo }) => {
    const value = repo.trim()
    if (!isRepo(value)) {
      throw Object.assign(new Error('Write the repo as owner/name, like acme/shop.'), {
        code: 'invalid_params'
      })
    }
    await orca.storage.set(REPO, value)
    supportLabel = 'support'
    return board(value, true)
  })

  orca.panels.handle('issues.bringIn', async ({ numbers, to }) => {
    const repo = await storedRepo()
    const shown = cache?.answer.state === 'ok' && cache.answer.repo === repo ? cache.answer : null
    // Only issues the board shows outside the squad: never a label on an issue chosen elsewhere.
    const allowed = new Set(shown?.outside.map((i) => i.number) ?? [])
    const chosen = Array.isArray(numbers) ? numbers.filter((n) => allowed.has(n)) : []
    if (!repo || !shown || chosen.length === 0 || (to !== 'discovery' && to !== 'po')) {
      throw Object.assign(new Error('These issues are no longer outside the squad: read the board again.'), {
        code: 'invalid_params'
      })
    }
    const label = to === 'po' ? 'factory:intake' : shown.supportLabel
    const failed: string[] = []
    for (const n of chosen) {
      try {
        await deps.gh(['issue', 'edit', String(n), '--repo', repo, '--add-label', label])
      } catch (error) {
        failed.push(`#${n}: ${explain(error)}`)
      }
    }
    const answer = await board(repo, true)
    orca.panels.post('board.changed', answer)
    if (failed.length > 0) {
      throw Object.assign(new Error(`Could not add ${label} to ${failed.join('; ')}`), { code: 'action_failed' })
    }
    return answer
  })

  // Pressing the status bar item reads the repo again at once.
  orca.commands.register('squad-board.refresh', async () => {
    const repo = await storedRepo()
    if (!repo) return 'Choose the repo to follow in the Squad board panel first.'
    const before = cache?.repo === repo ? shown(cache.answer) : ''
    const answer = await board(repo, true)
    if (shown(answer) !== before) orca.panels.post('board.changed', answer)
    return answer.state === 'ok' ? `Squad board read ${repo} again.` : `Squad board: ${answer.state === 'error' ? answer.message : 'no repo'}`
  })

  // Shows the item at once, and starts following the repo even before the panel opens.
  void poll().catch((e) => orca.log(String(e)))
  timer = setInterval(() => void poll().catch((e) => orca.log(String(e))), POLL_MS)
  // Never keeps Node alive on its own (tests, shutdown).
  ;(timer as { unref?: () => void }).unref?.()
}

export function deactivate(): void {
  if (timer) clearInterval(timer)
  timer = null
  cache = null
  host = null
  supportLabel = 'support'
}
