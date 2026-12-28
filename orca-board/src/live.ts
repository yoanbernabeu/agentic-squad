// What the bots do right now, read from the Orca server the squad runs on with Orca's own command,
// `orca worktree ps --environment <server>`: which bot works, on which topic, since when. The forge
// only says where a topic stands; this says who is at it. Read-only, and free: no agent runs.
// It never fails the board: with no server found, the panel shows what the forge says alone.
import { execFile } from 'node:child_process'
import { existsSync } from 'node:fs'
import { homedir } from 'node:os'
import type { Role } from './board'
import { t } from './words'

/** Every bot of a squad: those of the flow, the one that sorts feedback, the one that runs the squad. */
export type Crew = Role | 'discovery' | 'foreman'
export const CREW: Crew[] = ['po', 'spec', 'spec-review', 'gatekeeper', 'tests', 'dev', 'review', 'release', 'discovery', 'foreman']

export type LiveJob = { bot: Crew; topic: number | null; since: number; tool: string | null; at: Place }
/** Where an agent works: its workspace, and its chat when that workspace is the bot's home. */
export type Place = { path: string; chat: string | null }
export type LiveAnswer =
  | { state: 'ok'; server: string; jobs: LiveJob[]; last: Partial<Record<Crew, { text: string; at: number }>>; /** What the bots ask in Orca, by topic: the question line. */ asks?: Record<number, string> }
  | { state: 'none'; reason: string }

/** What a page draws of it: the web board gets no place and no name of the server, and its own
 *  sentence when there is nothing live. */
export type LiveView =
  | (Omit<Extract<LiveAnswer, { state: 'ok' }>, 'server' | 'jobs'> & { server?: string; jobs: Omit<LiveJob, 'at'>[] })
  | { state: 'none'; reason?: string }

/** Runs Orca's command, stopped after `timeout` ms (15 s when it is not given). */
export type RunOrca = (args: string[], timeout?: number) => Promise<string>

type Agent = {
  orcaSessionId?: string | null
  state?: string
  stateStartedAt?: number
  updatedAt?: number
  taskTitle?: string | null
  conversationName?: string | null
  displayName?: string | null
  lastAssistantMessage?: string | null
  toolName?: string | null
}
export type PsRow = { bot?: string | null; repo?: string; path?: string; workspaceKind?: string; displayName?: string; branch?: string; agents?: Agent[] }

/** Where Orca's command is: apps started from the Dock do not get the shell's PATH. */
function commands(): string[] {
  const inApp = (process as unknown as { resourcesPath?: string }).resourcesPath
  return [
    process.env.ORCA_CLI_COMMAND,
    inApp && `${inApp}/bin/orca`,
    '/Applications/Orca.app/Contents/Resources/bin/orca',
    `${homedir()}/Applications/Orca.app/Contents/Resources/bin/orca`,
    '/usr/local/bin/orca',
    '/opt/homebrew/bin/orca',
    `${homedir()}/.local/bin/orca-ide`,
    '/usr/local/bin/orca-ide',
    '/usr/bin/orca-ide',
    '/opt/Orca/orca-ide'
  ].filter((p): p is string => Boolean(p))
}

export const orcaCommand: RunOrca = (args, timeout = 15_000) => {
  const bin = commands().find((p) => existsSync(p)) ?? 'orca'
  return new Promise((resolve, reject) => {
    execFile(bin, args, { timeout, maxBuffer: 16 * 1024 * 1024 }, (error: Error | null, stdout: string, stderr: string) => {
      if (error) reject(new Error((stderr || error.message).trim()))
      else resolve(stdout)
    })
  })
}

/** The role behind a bot's name, `<prefix>-spec` in a squad with a `bot_prefix`. */
export function crewOf(name: string, prefix = ''): Crew | null {
  const bare = prefix ? (name.startsWith(`${prefix}-`) ? name.slice(prefix.length + 1) : '') : name
  return CREW.find((c) => c === bare) ?? null
}

/** The topic a text names ("Spec #133: …", "tests for issue 135"), when it is on the board. */
export function topicIn(texts: (string | null | undefined)[], known: Set<number>): number | null {
  for (const text of texts)
    for (const m of (text ?? '').matchAll(/(?:#|\b(?:issue|topic)[ -]?|[-_/])(\d{1,7})\b/gi))
      if (known.has(Number(m[1]))) return Number(m[1])
  return null
}

const oneLine = (text: string) => text.replace(/\[([^\]]+)\]\([^)\s]*\)/g, '$1').replace(/[*_`#>]+/g, '').replace(/\s+/g, ' ').trim()

/** Cut between two words. Orca itself gives the start of a message only. */
const brief = (text: string) => (text.length < 160 ? text : `${text.slice(0, 180).replace(/\s+\S*$/, '')}…`)

/** The jobs and the last words of each bot, from the rows of `worktree ps`. A bot's run hands its
 *  topic to a worker it starts: both are "working", so a topic counts once, and a run without a
 *  topic counts only when its bot has no other job. */
export function readRows(rows: PsRow[], known: Set<number>, prefix = ''): Pick<Extract<LiveAnswer, { state: 'ok' }>, 'jobs' | 'last'> {
  const jobs: LiveJob[] = []
  const last: Partial<Record<Crew, { text: string; at: number }>> = {}
  for (const row of rows) {
    const bot = row.bot ? crewOf(row.bot, prefix) : null
    if (!bot) continue
    for (const a of row.agents ?? []) {
      const at = a.updatedAt ?? 0
      if (a.lastAssistantMessage && at > (last[bot]?.at ?? 0)) last[bot] = { text: brief(oneLine(a.lastAssistantMessage)), at }
      if (a.state !== 'working') continue
      const topic = topicIn([a.taskTitle, a.displayName, a.conversationName, row.displayName, row.branch], known)
      const since = a.stateStartedAt ?? at
      const home = row.workspaceKind === 'folder-workspace'
      const place = { path: row.path ?? '', chat: home ? (a.orcaSessionId ?? null) : null }
      const same = jobs.find((j) => j.bot === bot && j.topic === topic)
      if (same) {
        same.since = Math.min(same.since, since)
        same.tool ??= a.toolName ?? null
        // The worker that has the topic, rather than the run that started it.
        if (!home) same.at = place
      } else jobs.push({ bot, topic, since, tool: a.toolName ?? null, at: place })
    }
  }
  return { jobs: jobs.filter((j) => j.topic !== null || !jobs.some((o) => o !== j && o.bot === j.bot)), last }
}

type Server = { id: string; name: string }
let found: { repo: string; server: Server } | null = null
export const forgetServer = () => (found = null)

const result = async (run: RunOrca, args: string[], timeout?: number) => (JSON.parse(await run([...args, '--json'], timeout)) as { result: any }).result
const ps = (server: string) => ['worktree', 'ps', '--environment', server, '--since', '7d', '--limit', '200']

async function rowsOf(run: RunOrca, server: Server): Promise<PsRow[]> {
  const answer = await result(run, ps(server.id))
  return Array.isArray(answer?.worktrees) ? answer.worktrees : []
}

/** The rows of the Orca this runs beside, for the web board: it is on the squad's server. */
export async function localRows(run: RunOrca): Promise<PsRow[]> {
  const rows = (await result(run, ps('local'), 10_000))?.worktrees
  if (!Array.isArray(rows)) throw new Error('worktree ps gave no list of worktrees')
  return rows
}

type Item = { number?: number; status?: string; title?: string; doneMeans?: string | null; chat?: { id?: string } | null; question?: { text?: string } | null; links?: { ref?: string; title?: string | null }[] }

/** The item where a bot follows a topic: the one that asks the owner about it (`asks`), or the one
 *  of the work under way. Null when no item names the topic. */
async function itemOf(run: RunOrca, server: Server, bot: string, numbers: number[], asks: boolean): Promise<number | null> {
  const answer = await result(run, ['bot', 'item', 'list', '--bot', bot, '--status', asks ? 'needs_you' : 'in_progress', '--environment', server.id])
  const items: Item[] = Array.isArray(answer?.items) ? answer.items : []
  const known = new Set(numbers)
  const names = (i: Item) => topicIn([i.title, i.question?.text, ...(i.links ?? []).flatMap((l) => [l.title, l.ref]), i.doneMeans], known) !== null
  return items.find((i) => (i.question || !asks) && Number.isSafeInteger(i.number) && names(i))?.number ?? null
}

/** The text of the item of `bot`, on one server, that links the comment `#issuecomment-<id>` or
 *  `#note_<id>`. Null when there is none, or when the command fails. */
export async function askedOn(run: RunOrca, server: string, bot: string, comment: string, timeout?: number): Promise<string | null> {
  try {
    const answer = await result(run, ['bot', 'item', 'list', '--bot', bot, '--status', 'needs_you', '--environment', server], timeout)
    const items: Item[] = Array.isArray(answer?.items) ? answer.items : []
    const link = new RegExp(`${comment}(?!\\d)`)
    return items.map((i) => i.question?.text ?? '').find((text) => link.test(text)) ?? null
  } catch {
    return null
  }
}

/** The question a bot asks in Orca, in the owner's language, as the comment `askedAt` asks it on the
 *  forge: the squad's bots link that comment in it. Only that link counts, never a likeness: the owner
 *  must not read one question and answer another. Null when there is none, or no answer in time. */
export async function askedInOrca(run: RunOrca, bot: string, askedAt: string): Promise<string | null> {
  const comment = commentOf(askedAt)
  if (!found || !comment) return null
  const read = askedOn(run, found.server.id, bot, comment)
  let late: ReturnType<typeof setTimeout> | undefined
  const answer = await Promise.race([read, new Promise<null>((resolve) => (late = setTimeout(() => resolve(null), ASK_MS)))])
  clearTimeout(late)
  return answer
}
/** What names the comment in its address. */
export const commentOf = (url: string): string | null => /#(?:issuecomment-|note_)\d+$/.exec(url)?.[0] ?? null
/** The question on the forge is enough to answer: never wait long for the one in Orca. */
const ASK_MS = 6_000

/** The question line of an item: the last line before the choices. */
export function questionLine(text: string): string | null {
  const lines = text.trimEnd().split('\n')
  while (lines.length && /^\s+- /.test(lines[lines.length - 1])) lines.pop()
  const line = lines.pop()?.trim()
  return line ? line.replace(/ (?=[?!]$)/, '\u00a0') : null
}

export type Shown = { at: 'agent' | 'decision' | 'home'; chat: string | null }

/** Shows a bot in the Orca of this computer, wherever the bot lives, with Orca's own link:
 *  `orca://bot/<id>`, and `?botItem=<n>` for one of its items. A plugin's `workspace.open` reaches
 *  the workspaces of this computer only, never those of a paired server. No link names a chat: its
 *  tab is opened in the bot's page first, and its title is answered. */
export async function showBot(run: RunOrca, follow: (url: string) => Promise<void>, bot: string, numbers: number[], asks: boolean, chat: string | null): Promise<Shown> {
  if (!found) throw new Error("The squad's Orca server was not found from this computer.")
  const { server } = found
  const bots = (await result(run, ['bot', 'list', '--environment', server.id]))?.bots as { id?: string; name?: string }[] | undefined
  const id = bots?.find((b) => b.name === bot)?.id
  if (!id || !/^[\w-]{1,128}$/.test(id)) throw new Error(`${server.name} has no bot named ${bot}.`)
  const item = numbers.length ? await itemOf(run, server, bot, numbers, asks).catch(() => null) : null
  const opened = chat && (await result(run, ['bot', 'chats', 'open', chat, '--bot', bot, '--focus', '--environment', server.id]).catch(() => null))
  await follow(`orca://bot/${id}${item ? `?botItem=${item}` : ''}`)
  return { at: item ? (asks ? 'decision' : 'agent') : 'home', chat: opened?.title ?? null }
}

/** Follows an `orca://` link in the Orca this plugin runs in. */
export function followLink(url: string): Promise<void> {
  const { resourcesPath = '', platform } = process as unknown as { resourcesPath?: string; platform: string }
  const app = /^(.+\.app)\/Contents\//.exec(resourcesPath)?.[1]
  const [bin, args] =
    platform === 'darwin' ? ['/usr/bin/open', app ? ['-a', app, url] : [url]] : platform === 'win32' ? ['rundll32.exe', ['url.dll,FileProtocolHandler', url]] : ['xdg-open', [url]]
  return new Promise((resolve, reject) => {
    execFile(bin as string, args as string[], { timeout: 10_000 }, (error: Error | null, _: string, stderr: string) => (error ? reject(new Error((stderr || error.message).trim())) : resolve()))
  })
}

/** Reads the squad's server: the one that answered last time, else the paired server, or this
 *  computer, whose bots carry the squad's names and work on this repository. */
export async function readLive(run: RunOrca, repo: string, known: Set<number>, prefix = ''): Promise<LiveAnswer> {
  const name = repo.split('/').pop() ?? repo
  const crewIn = (rows: PsRow[]) => new Set(rows.map((r) => (r.bot ? crewOf(r.bot, prefix) : null)).filter(Boolean)).size
  try {
    if (found?.repo === repo) {
      try {
        const rows = await rowsOf(run, found.server)
        return { state: 'ok', server: found.server.name, ...readRows(rows, known, prefix) }
      } catch {
        found = null
      }
    }
    const saved = ((await result(run, ['environment', 'list']))?.environments ?? []) as Partial<Server>[]
    const servers: Server[] = [
      ...saved.filter((s): s is Partial<Server> & { id: string } => typeof s.id === 'string').map((s) => ({ id: s.id, name: s.name ?? s.id })),
      { id: 'local', name: 'this computer' }
    ]
    const failed: string[] = []
    const read = await Promise.all(
      servers.map(async (server) => {
        try {
          return { server, rows: await rowsOf(run, server) }
        } catch (error) {
          failed.push(`${server.name}: ${error instanceof Error ? error.message.split('\n')[0] : String(error)}`)
          return { server, rows: [] as PsRow[] }
        }
      })
    )
    const best = read
      .map((r) => ({ ...r, crew: crewIn(r.rows), here: r.rows.some((x) => x.bot && x.repo === name) ? 1 : 0 }))
      .filter((r) => r.crew >= 2)
      .sort((a, b) => b.here - a.here || b.crew - a.crew)[0]
    if (!best) return { state: 'none', reason: (failed[0] ?? `no paired Orca server has the bots of ${repo}`).slice(0, 200) }
    found = { repo, server: best.server }
    return { state: 'ok', server: best.server.name, ...readRows(best.rows, known, prefix) }
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error)
    return {
      state: 'none',
      reason: /ENOENT/.test(message) ? "Orca's command line was not found on this computer" : message.split('\n')[0].slice(0, 200)
    }
  }
}
