// The plugin's worker: it reads the squad's issues with the GitHub CLI (`gh`) already signed in
// on this computer, in one GraphQL query, and answers the panel with the board. It only reads: no
// comment or issue is changed from here, only a label, on a click: the one that brings an issue
// outside the squad in (`issues.bringIn`), or the owner's answer (`topic.decide`). Between two reads it keeps where each topic
// stood, to mark what moved; it says in Orca's status bar how many topics wait for the owner, and
// shows a notification when one starts waiting.
// A squad on GitLab is followed by its project's address, read with the GitLab CLI (`glab`) signed
// in here, through src/gitlab.ts: many calls, so one read at a time, which the requests share.
// For the building, it also reads what the bots do on the squad's Orca server (src/live.ts), shows a
// bot in Orca, and on GitHub adds the label of the owner's answer, on their press (src/ask.ts).
import { execFile } from 'node:child_process'
import { existsSync } from 'node:fs'
import type { OrcaWorkerApi } from 'orca/worker'
import { decide, readQuestion, refusal } from './ask'
import { hostOf, isAddress, notThisSquad, places, readAddress, type Place } from './address'
import {
  buildBoard,
  isRepo,
  RELEASED,
  RELEASING_LABELS,
  TOPIC_LABELS,
  trackMoves,
  type Board,
  type Card,
  type GhAnswer,
  type Moves,
  type Positions
} from './board'
import { readGitLab, type Run } from './gitlab'
import { glab } from './glab'
import { askedInOrca, CREW, followLink, questionLine, orcaCommand, readLive, showBot, type LiveAnswer, type LiveJob, type RunOrca, type Shown } from './live'
import type { BoardAnswer, Forge } from './protocol'
import { speak, t } from './words'

/** `owner/name` on GitHub, or the address of a GitLab project (src/address.ts). */
const REPO = 'repo'
/** Where each topic stood at the last read, and its recent moves: `{ repo, positions, moves }`. */
const TRACK = 'track'
/** The status bar item of orca-plugin.json. */
const STATUS_ITEM = 'squad-board-status'
/** A second panel or a quick reopen reuses the last answer. */
const CACHE_MS = 30_000
/** The bots move cards every few minutes: look again every minute, tell the panels on a change. */
const POLL_MS = 60_000
/** Orca refuses a longer status bar tooltip, and the whole update with it. */
const TOOLTIP_MAX = 256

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
  comments(last: 4) { nodes { body createdAt url lastEditedAt } }
  closedByPullRequestsReferences(first: 2, includeClosedPrs: true) {
    nodes { number url state isDraft additions deletions statusCheckRollup { state } }
  }
}`

/** Runs `gh`, or `glab`, and answers its stdout. Swapped out by the tests. */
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
  glab: glab as Run,
  orca: orcaCommand as RunOrca,
  follow: followLink,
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
async function track(built: Board, now: number, repo = built.repo): Promise<void> {
  speak(built.language)
  const orca = host
  if (!orca) return
  const stored = (await orca.storage.get(TRACK)) as Track | null
  const same = stored?.repo === repo
  const { positions, moves, newlyWaiting } = trackMoves(
    built,
    same ? stored.positions : null,
    same ? stored.moves : {},
    now
  )
  await orca.storage.set(TRACK, { repo, positions, moves })
  for (const c of newlyWaiting) {
    const title = c.bot ? t('{bot} asks you, on #{n}', { bot: c.bot, n: c.number }) : t('The squad asks you, on #{n}', { n: c.number })
    const asked = await inOrca(c, built.botPrefix)
    await notify(orca, title, (asked && questionLine(asked)) ?? c.question ?? c.title)
  }
}

/** The question of a waiting topic as its bot asks it in Orca (src/live.ts), or null. */
const inOrca = async (c: Card, prefix?: string): Promise<string | null> => {
  const bot = c.bot ?? 'gatekeeper'
  return c.askedAt ? askedInOrca(deps.orca, prefix ? `${prefix}-${bot}` : bot, c.askedAt) : null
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
            text: waiting === 1 ? t('1 waiting for you') : t('{n} waiting for you', { n: waiting }),
            tone: 'warning',
            tooltip: t('{repo}: {topics} wait for you. Open Squad board in the right sidebar. Click to refresh.', {
              repo: answer.repo,
              topics: answer.waiting.map((c) => `#${c.number}`).join(', ')
            })
          }
        : {
            text: t('{n} on the line', { n: onLine }),
            tone: 'neutral',
            tooltip: t('{repo}: nothing waits for you. Click to refresh.', { repo: answer.repo })
          }
  } else if (answer.state === 'error') {
    item = { text: t('Squad board: cannot read'), tone: 'danger', tooltip: answer.message }
  } else {
    await orca.host.call('statusBar.update', { id: STATUS_ITEM, visible: false }).catch(() => undefined)
    return
  }
  await orca.host.call('statusBar.update', {
    id: STATUS_ITEM,
    ...item,
    tooltip: item.tooltip.slice(0, TOOLTIP_MAX),
    visible: true
  }).catch((e) => orca.log(String(e)))
}

/** One refresh of the stored repo; posts the board to open panels when it changed. */
export async function poll(): Promise<void> {
  const orca = host
  if (!orca) return
  const value = await storedRepo()
  if (!value) return
  if (!isRepo(value)) {
    if (!reading.has(value)) await start(value).answer
    return
  }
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

/** What the owner chose to follow. */
async function storedRepo(): Promise<string | null> {
  const value = await host?.storage.get(REPO)
  return typeof value === 'string' && (isRepo(value) || isAddress(value)) ? value : null
}

const refused = (message: string, code: string) => Object.assign(new Error(message), { code })

// ---------- a GitLab project ----------

/** A read of a GitLab project that runs. Its answer is null when the owner followed another
 *  repository meanwhile. */
type Read = {
  answer: Promise<BoardAnswer | null>
  settle: (answer: BoardAnswer | null | Promise<BoardAnswer | null>) => void
}

/** The reads that run, by address: one each. */
const reading = new Map<string, Read>()
/** The answer of the last read that ended, for the stored address, and the project it found. */
let last: { address: string; answer: BoardAnswer; place: Place | null } | null = null
/** The end of a read and a change of the stored address wait for each other. */
let turn: Promise<unknown> = Promise.resolve()
function inTurn<T>(job: () => Promise<T>): Promise<T> {
  const mine = turn.then(job)
  turn = mine.catch(() => undefined)
  return mine
}

const messageOf = (error: unknown) => (error instanceof Error ? error.message : String(error))
const login = (at: string) => `\`glab auth login --hostname ${at}\``
const notSignedIn = (at: string) =>
  `The GitLab CLI (glab) is not signed in to ${at} on this computer, or its token has expired. Run ${login(at)}.`

/** glab's failure on `at` (`<host>[:<port>]`), for the owner. */
function explainGitLab(error: unknown, at: string): string {
  const message = messageOf(error)
  if (/\bspawn .*ENOENT\b/.test(message))
    return `The GitLab CLI (glab) is not installed on this computer. Install it, then run ${login(at)}.`
  if (/\bHTTP 401\b/.test(message)) return notSignedIn(at)
  return message.split('\n')[0].slice(0, 200)
}

/** One call to the API of an instance: the JSON object it answers, or null for anything else. */
async function ask(url: string, args: string[]): Promise<Record<string, unknown> | null> {
  const out = await deps.glab(['api', '--hostname', hostOf(url), ...args])
  try {
    const value: unknown = JSON.parse(out)
    return typeof value === 'object' ? (value as Record<string, unknown> | null) : null
  } catch {
    return null
  }
}

/** The instance and the project an address names, or why none is found. */
async function find(address: string): Promise<Place | string> {
  const tries = places(address)
  for (const { url, project } of tries) {
    try {
      const path = (await ask(url, [`${url}/api/v4/projects/${encodeURIComponent(project)}`]))?.path_with_namespace
      if (typeof path === 'string' && path.toLowerCase() === project.toLowerCase()) return { url, project: path }
    } catch (error) {
      if (!/\bHTTP 40[134]\b/.test(messageOf(error))) throw error
    }
  }
  // Signed out, GitLab answers for a private project as for one that does not exist.
  let signedOut = false
  for (const { url } of tries) {
    try {
      if (typeof (await ask(url, [`${url}/api/v4/user`]))?.username !== 'string') continue
      signedOut = false
      break
    } catch (error) {
      signedOut ||= /\bHTTP 401\b/.test(messageOf(error))
    }
  }
  const at = hostOf(address)
  return signedOut
    ? notSignedIn(at)
    : `GitLab project not found at ${address}, or the account glab is signed in with cannot see it. Check the address, or run ${login(at)} with another account.`
}

/** Reads the project at an address; `place` is null when it must be searched again next time. */
async function readProject(
  address: string,
  known: Place | null,
  now: number
): Promise<{ answer: BoardAnswer; place: Place | null }> {
  let place = known
  const failure = (message: string): BoardAnswer => {
    const forge: Forge = { type: 'gitlab', url: place?.url ?? `https://${hostOf(address)}` }
    return { state: 'error', repo: place?.project ?? address, message, forge }
  }
  try {
    const found = place ?? (await find(address))
    if (typeof found === 'string') return { answer: failure(found), place: null }
    place = found
    const read = await readGitLab(deps.glab, place.url, place.project)
    const why = notThisSquad(read.data.repository?.profile?.text ?? null, place)
    if (why) return { answer: failure(why), place }
    const forge: Forge = { type: 'gitlab', url: place.url }
    return { answer: { state: 'ok', ...buildBoard(place.project, read, now), forge }, place }
  } catch (error) {
    return { answer: failure(explainGitLab(error, hostOf(address))), place: null }
  }
}

/** Starts a read of a GitLab project; the one that runs for the same address, if any, is dropped,
 *  and who waits for it gets the answer of this one. `post`: also when nothing changed. */
function start(address: string, post = false): Read {
  let settle!: Read['settle']
  const answer = new Promise<BoardAnswer | null>((resolve) => (settle = resolve))
  const read: Read = { answer, settle }
  reading.get(address)?.settle(read.answer)
  reading.set(address, read)
  const now = deps.now()
  void readProject(address, last?.address === address ? last.place : null, now)
    .then((done) => inTurn(() => end(address, read, done, now, post)))
    .catch((error) => {
      host?.log(String(error))
      if (reading.get(address) === read) reading.delete(address)
      return null
    })
    .then(settle)
  return read
}

/** A read ended: keeps its answer and shows it, unless it was dropped. */
async function end(
  address: string,
  read: Read,
  { answer, place }: { answer: BoardAnswer; place: Place | null },
  now: number,
  post: boolean
): Promise<BoardAnswer | null> {
  const stored = await storedRepo()
  if (reading.get(address) !== read) return null
  if (stored !== address) {
    reading.delete(address)
    return null
  }
  if (answer.state === 'ok') await track(answer, now, address).catch((error) => host?.log(String(error)))
  if (!host) return null
  const before = last ? shown(last.answer) : ''
  last = { address, answer, place }
  if (reading.get(address) === read) reading.delete(address)
  await showStatus(answer)
  if (post || shown(answer) !== before) host.panels.post('board.changed', answer)
  return answer
}

/** The board of the repository stored now. On GitLab, `force` waits for a read, the one that runs
 *  or a new one; without it, the last answer does. */
async function follow(force: boolean): Promise<BoardAnswer> {
  const repo = await storedRepo()
  if (!repo) return { state: 'no-repo' }
  if (isRepo(repo)) return board(repo, force)
  if (!force && last?.address === repo) return last.answer
  return waitFor(reading.get(repo) ?? start(repo))
}

/** Never the answer of a dropped read: the one for the repository stored since. */
const waitFor = async (read: Read) => (await read.answer) ?? follow(false)

/** Adds a label to an issue of the board, and checks that GitLab did. */
async function addLabel({ url, project }: Place, issue: number, label: string): Promise<void> {
  const done = await ask(url, [
    '--method', 'PUT',
    '--raw-field', `add_labels=${label}`,
    `${url}/api/v4/projects/${encodeURIComponent(project)}/issues/${issue}`
  ])
  if (!Array.isArray(done?.labels) || !done.labels.includes(label))
    throw new Error('GitLab did not add it: this account may not set labels on the project.')
}

export default function activate(orca: OrcaWorkerApi): void {
  host = orca

  orca.panels.handle('board.get', ({ force }) => follow(Boolean(force)))

  orca.panels.handle('repo.set', async ({ repo }) => {
    const typed = repo.trim()
    const value = isRepo(typed) ? typed : readAddress(typed)
    if (!value) {
      throw refused(
        'Write the repo as owner/name, like acme/shop, or paste the address of your GitLab project, like https://gitlab.com/group/project.',
        'invalid_params'
      )
    }
    await inTurn(async () => {
      await orca.storage.set(REPO, value)
      if (last?.address !== value) last = null
    })
    supportLabel = 'support'
    return isRepo(value) ? board(value, true) : follow(true)
  })

  orca.panels.handle('issues.bringIn', async ({ numbers, to }) => {
    const repo = await storedRepo()
    const kept = last && last.address === repo ? last.answer : cache?.answer
    const shown = kept?.state === 'ok' && (kept.forge || kept.repo === repo) ? kept : null
    // Only issues the board shows outside the squad: never a label on an issue chosen elsewhere.
    const allowed = new Set(shown?.outside.map((i) => i.number) ?? [])
    const chosen = Array.isArray(numbers) ? numbers.filter((n) => allowed.has(n)) : []
    if (!repo || !shown || chosen.length === 0 || (to !== 'discovery' && to !== 'po')) {
      throw refused('These issues are no longer outside the squad: read the board again.', 'invalid_params')
    }
    const label = to === 'po' ? 'factory:intake' : shown.supportLabel
    const failed: string[] = []
    for (const n of chosen) {
      try {
        if (shown.forge) await addLabel({ url: shown.forge.url, project: shown.repo }, n, label)
        else await deps.gh(['issue', 'edit', String(n), '--repo', repo, '--add-label', label])
      } catch (error) {
        failed.push(`#${n}: ${shown.forge ? explainGitLab(error, hostOf(shown.forge.url)) : explain(error)}`)
      }
    }
    // On GitLab, a read that started before the label may lack it: a new one takes its place.
    const answer = shown.forge ? await waitFor(start(repo, true)) : await board(repo, true)
    if (!shown.forge) orca.panels.post('board.changed', answer)
    if (failed.length > 0) throw refused(`Could not add ${label} to ${failed.join('; ')}`, 'action_failed')
    return answer
  })

  /** The board shown now, whichever forge it was read from. */
  const current = async () => {
    const repo = await storedRepo()
    const kept = last && last.address === repo ? last.answer : cache?.answer
    return kept?.state === 'ok' && (kept.forge || kept.repo === repo) ? kept : null
  }

  // One read at a time, shared: two panels, or a slow server, never pile calls up.
  let live: Promise<LiveAnswer> | null = null
  /** What the bots did at the last read, to go where one works. */
  let seen: LiveJob[] = []
  orca.panels.handle('live.get', async (): Promise<LiveAnswer> => {
    const shown = await current()
    if (!shown) return { state: 'none', reason: 'no board yet' }
    const known = new Set(shown.stations.flatMap((s) => s.cards.map((c) => c.number)))
    live ??= readLive(deps.orca, shown.repo, known, shown.botPrefix)
      .then(async (read) => {
        if (read.state !== 'ok' || !shown.waiting.length) return read
        const asks: Record<number, string> = {}
        for (const c of shown.waiting) {
          const text = await inOrca(c, shown.botPrefix)
          const line = text && questionLine(text)
          if (line) asks[c.number] = line
        }
        return { ...read, asks }
      })
      .finally(() => (live = null))
    const answer = await live
    seen = answer.state === 'ok' ? answer.jobs : []
    return answer
  })

  /** A topic the board shows waiting for the owner, on GitHub: nothing else can be answered here. */
  const waitingOnGitHub = async (number: number) => {
    const shown = await current()
    if (!shown || shown.forge || !shown.waiting.some((c) => c.number === number))
      throw refused(t('This topic no longer waits for you on this board: read it again.'), 'invalid_params')
    return shown
  }
  const plainly = (error: unknown) => ((error as { code?: string }).code === 'action_failed' ? error : refusal(explain(error)))
  orca.panels.handle('topic.question', async ({ number }) => {
    const shown = await waitingOnGitHub(number)
    try {
      const question = await readQuestion(deps.gh, shown.repo, number)
      // The comment read just now, not the one of the last read of the board; an edited one may say more.
      const card = shown.waiting.find((c) => c.number === number)
      const orca = card && question.token.endsWith('@') ? await inOrca({ ...card, askedAt: question.url }, shown.botPrefix) : null
      return orca ? { ...question, orca } : question
    } catch (error) {
      throw plainly(error)
    }
  })
  orca.panels.handle('topic.decide', async ({ number, token, decision }) => {
    if (decision !== 'go' && decision !== 'no-go') throw refused('Answer go or no-go.', 'invalid_params')
    const { repo } = await waitingOnGitHub(number)
    try {
      await decide(deps.gh, repo, number, String(token), decision)
    } catch (error) {
      throw plainly(error)
    }
    const answer = await board(repo, true)
    orca.panels.post('board.changed', answer)
    return answer
  })

  orca.panels.handle('bot.open', async ({ bot, topic, decision }): Promise<Shown> => {
    if (!CREW.includes(bot)) throw refused('No such bot.', 'invalid_params')
    const shown = await current()
    const name = shown?.botPrefix ? `${shown.botPrefix}-${bot}` : bot
    // An item names its topic, or the PR of its topic.
    const cards = [...(shown?.waiting ?? []), ...(shown?.stations ?? []).flatMap((s) => s.cards)]
    const pr = cards.find((c) => c.number === topic)?.pr?.number
    const job = decision ? undefined : seen.find((j) => j.bot === bot && j.topic === (topic ?? null))
    try {
      return await showBot(deps.orca, deps.follow, name, topic ? [topic, ...(pr ? [pr] : [])] : [], decision === true, job?.at.chat ?? null)
    } catch (error) {
      const why = error instanceof Error ? error.message.split('\n')[0] : String(error)
      orca.log(`bot.open ${name}: ${why}`)
      throw refusal(t('Orca did not open {bot}: {why}', { bot: name, why }))
    }
  })

  // Pressing the status bar item reads the repo again at once.
  orca.commands.register('squad-board.refresh', async () => {
    const repo = await storedRepo()
    if (!repo) return 'Choose the repo to follow in the Squad board panel first.'
    const before = cache?.repo === repo ? shown(cache.answer) : ''
    const answer = await follow(true)
    // A read of a GitLab project posts by itself.
    if (isRepo(repo) && shown(answer) !== before) orca.panels.post('board.changed', answer)
    return answer.state === 'ok' ? `Squad board read ${answer.repo} again.` : `Squad board: ${answer.state === 'error' ? answer.message : 'no repo'}`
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
  last = null
  reading.clear()
  turn = Promise.resolve()
  host = null
  supportLabel = 'support'
}
