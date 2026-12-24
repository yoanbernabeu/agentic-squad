// What the web board's server needs for a squad on GitLab: its settings at start-up, the read and
// the answers. Kept apart from server.ts, which listens as soon as it is imported, so the tests
// can import it.
import { buildBoard, isRepo, type Board } from '../src/board'
import { readGitLab, type Run } from '../src/gitlab'
import { glab } from '../src/glab'
import type { BoardAnswer, Forge } from '../src/protocol'

/** The project the board follows; `forge` is absent on GitHub. */
export type Source = { repo: string; forge?: Forge }

/** `group/project`, subgroups allowed. */
function isProject(path: string): boolean {
  const parts = path.split('/')
  return parts.length > 1 && parts.every((p) => /^[\w.-]+$/.test(p) && !p.startsWith('-') && p !== '.' && p !== '..')
}

/** The rule of GitLabURLOK (internal/forge/env.go): `https://<host>[:<port>][/<path>]`. */
function isInstance(url: string): boolean {
  const m = /^https:\/\/[A-Za-z0-9.-]+(?::([1-9]\d{0,4}))?(?:\/[A-Za-z0-9._~-]+)*$/.exec(url)
  return m !== null && Number(m[1] ?? 443) <= 65535
}

/** What the unit `squad board-web` wrote asks for, or why the server cannot start. */
export function settings(env: Record<string, string | undefined>): Source | { exit: 2; message: string } {
  const repo = env.BOARD_REPO ?? ''
  if (!env.BOARD_FORGE) return isRepo(repo) ? { repo } : { exit: 2, message: 'Set BOARD_REPO=owner/name' }
  const url = env.BOARD_FORGE_URL ?? ''
  if (env.BOARD_FORGE === 'gitlab' && isProject(repo) && isInstance(url)) return { repo, forge: { type: 'gitlab', url } }
  return { exit: 2, message: 'Set BOARD_REPO=group/project and BOARD_FORGE_URL=https://<host>[:<port>][/<path>]' }
}

export async function gitlabBoard(repo: string, forge: Forge, now: number, run: Run = glab): Promise<Board> {
  return buildBoard(repo, await readGitLab(run, forge.url, repo), now)
}

/** Why there is no board, on either forge. */
export const failure = ({ repo, forge }: Source, message: string): BoardAnswer => ({
  state: 'error',
  repo,
  message: message.split('\n')[0].slice(0, 200),
  ...(forge && { forge })
})

/** What the server serves for one read, on either forge. */
export async function answerOf(source: Source, read: () => Promise<Board>): Promise<BoardAnswer> {
  try {
    return { state: 'ok', ...(await read()), ...(source.forge && { forge: source.forge }) }
  } catch (error) {
    return failure(source, (error as Error).message)
  }
}

/** Skips a call made while the last one still runs: a GitLab read can outlast the time between two. */
export function oneAtATime(read: () => Promise<void>): () => Promise<void> {
  let running = false
  return async () => {
    if (running) return
    running = true
    try {
      await read()
    } finally {
      running = false
    }
  }
}
