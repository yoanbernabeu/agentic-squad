// What the bots do right now, read from the Orca server the squad runs on with Orca's own command,
// `orca worktree ps --environment <server>`: which bot works, on which topic, since when. The forge
// only says where a topic stands; this says who is at it. Read-only, and free: no agent runs.
// It never fails the board: with no server found, the panel shows what the forge says alone.
import { execFile } from 'node:child_process'
import { existsSync } from 'node:fs'
import { homedir } from 'node:os'
import type { Role } from './board'

/** Every bot of a squad: those of the flow, the one that sorts feedback, the one that runs the squad. */
export type Crew = Role | 'discovery' | 'foreman'
export const CREW: Crew[] = ['po', 'spec', 'spec-review', 'gatekeeper', 'tests', 'dev', 'review', 'release', 'discovery', 'foreman']

export type LiveJob = { bot: Crew; topic: number | null; since: number; tool: string | null; at: Place }
/** Where an agent works: its workspace, and its chat when that workspace is the bot's home. */
export type Place = { path: string; chat: string | null }
export type LiveAnswer =
  | { state: 'ok'; server: string; jobs: LiveJob[]; last: Partial<Record<Crew, { text: string; at: number }>> }
  | { state: 'none'; reason: string }

export type RunOrca = (args: string[]) => Promise<string>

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

export const orcaCommand: RunOrca = (args) => {
  const bin = commands().find((p) => existsSync(p)) ?? 'orca'
  return new Promise((resolve, reject) => {
    execFile(bin, args, { timeout: 15_000, maxBuffer: 16 * 1024 * 1024 }, (error: Error | null, stdout: string, stderr: string) => {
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
export function readRows(rows: PsRow[], known: Set<number>, prefix = ''): Omit<Extract<LiveAnswer, { state: 'ok' }>, 'state' | 'server'> {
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

const result = async (run: RunOrca, args: string[]) => (JSON.parse(await run([...args, '--json'])) as { result: any }).result

async function rowsOf(run: RunOrca, server: Server): Promise<PsRow[]> {
  const answer = await result(run, ['worktree', 'ps', '--environment', server.id, '--since', '7d', '--limit', '200'])
  return Array.isArray(answer?.worktrees) ? answer.worktrees : []
}

type Item = { title?: string; doneMeans?: string | null; chat?: { id?: string } | null; question?: { text?: string } | null; links?: { ref?: string; title?: string | null }[] }

/** The chat where a bot asks the owner about a topic: the one of its item under Needs you. Null when
 *  no server is known, or no item names the topic. */
export async function askingChat(run: RunOrca, bot: string, numbers: number[]): Promise<string | null> {
  if (!found) return null
  const answer = await result(run, ['bot', 'item', 'list', '--bot', bot, '--status', 'needs_you', '--environment', found.server.id])
  const items: Item[] = Array.isArray(answer?.items) ? answer.items : []
  const known = new Set(numbers)
  const names = (i: Item) => topicIn([i.title, i.question?.text, ...(i.links ?? []).flatMap((l) => [l.title, l.ref]), i.doneMeans], known) !== null
  return items.find((i) => i.question && names(i))?.chat?.id ?? null
}

/** Puts a chat of a bot in front, in its home. */
export async function showChat(run: RunOrca, bot: string, chat: string): Promise<void> {
  if (found) await result(run, ['bot', 'chats', 'open', chat, '--bot', bot, '--focus', '--environment', found.server.id])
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
