// The squad board on the web: the plugin's board, served read-only over HTTP to the tailnet only,
// pushed live with server-sent events. Runs on the squad's server (squad/board-web.sh installs
// it) and reads GitHub with the `gh` signed in there, like the plugin's worker on a computer, or a
// GitLab project with its `glab` (web/gitlab.ts). While a page is open, it also reads what the bots do
// and ask, from the Orca of this server (web/live.ts).
import { createServer } from 'node:http'
import { execFile } from 'node:child_process'
import { readFileSync, existsSync } from 'node:fs'
import { join, normalize } from 'node:path'
import { buildBoard, trackMoves, type Board, type GhAnswer, type Moves, type Positions } from '../src/board'
import { QUERY } from '../src/worker'
import { glab } from '../src/glab'
import { orcaCommand } from '../src/live'
import type { BoardAnswer } from '../src/protocol'
import { answerOf, failure, gitlabBoard, oneAtATime, settings } from './gitlab'
import { hold, rounds, withoutQuestions, type Clock } from './live'
import { fromTailnet } from './tailnet'

const source = settings(process.env)
if ('exit' in source) { console.error(source.message); process.exit(source.exit) }
const { repo, forge } = source
const host = process.env.BOARD_HOST ?? '127.0.0.1'
const port = Number(process.env.BOARD_PORT ?? 8787)
const pollMs = Number(process.env.BOARD_POLL_MS ?? 30_000)
const root = process.env.BOARD_ROOT ?? process.cwd()

let answer: BoardAnswer = failure(source, 'Reading the line…')
let shownKey = ''
let positions: Positions | null = null
let moves: Moves = {}
let supportLabel = 'support'
const clients = new Set<import('node:http').ServerResponse>()

function gh(args: string[]): Promise<string> {
  const bin = ['/opt/homebrew/bin/gh', '/usr/local/bin/gh', '/usr/bin/gh'].find((p) => existsSync(p)) ?? 'gh'
  return new Promise((ok, ko) => execFile(bin, args, { timeout: 20_000, maxBuffer: 8 << 20 },
    (e, out, err) => (e ? ko(new Error(String(err || e.message).trim())) : ok(out))))
}

const clock: Clock = {
  now: () => Date.now(),
  later: (job, ms) => {
    const timer = setTimeout(job, ms)
    return () => clearTimeout(timer)
  }
}
const live = rounds({ source, prefix: process.env.BOARD_BOT_PREFIX ?? '', board: () => answer, orca: orcaCommand, forge: forge ? glab : gh, clock, log: (line) => console.error(line) })

async function readGitHub(now: number): Promise<Board> {
  const [owner, name] = repo.split('/')
  const out = await gh(['api', 'graphql', '-f', `query=${QUERY}`, '-f', `owner=${owner}`, '-f', `name=${name}`, '-f', `support=${supportLabel}`])
  const built = buildBoard(repo, JSON.parse(out) as GhAnswer, now)
  supportLabel = built.supportLabel
  return built
}

async function read(): Promise<void> {
  const now = Date.now()
  answer = withoutQuestions(await answerOf(source, async () => {
    const built = await (forge ? gitlabBoard(repo, forge, now) : readGitHub(now))
    const t = trackMoves(built, positions, moves, now)
    positions = t.positions; moves = t.moves
    return built
  }))
  const { fetchedAt: _f, ...rest } = answer as BoardAnswer & { fetchedAt?: number }
  const key = JSON.stringify(rest)
  if (key !== shownKey) {
    shownKey = key
    for (const c of clients) c.write(`event: board\ndata: ${JSON.stringify(answer)}\n\n`)
    live.boardRead()
  }
}

const TYPES: Record<string, string> = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.png': 'image/png', '.webmanifest': 'application/manifest+json' }

createServer((req, res) => {
  if (!fromTailnet(req.socket.remoteAddress)) { res.writeHead(403).end('Tailnet only'); req.socket.destroy(); return }
  const url = new URL(req.url ?? '/', 'http://x')
  res.setHeader('X-Content-Type-Options', 'nosniff')
  if (req.method !== 'GET') { res.writeHead(405).end(); return }
  if (url.pathname === '/') { res.writeHead(302, { Location: '/board/' }).end(); return }
  if (url.pathname === '/board.json') { res.writeHead(200, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' }).end(JSON.stringify(answer)); return }
  if (url.pathname === '/events') {
    res.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-store', Connection: 'keep-alive' })
    res.write(`event: board\ndata: ${JSON.stringify(answer)}\n\n`)
    clients.add(res)
    hold(res, live.join, clock, () => clients.delete(res))
    return
  }
  const path = url.pathname === '/board/' ? '/board/index.html' : url.pathname
  const file = normalize(join(root, path))
  if (!file.startsWith(normalize(root + '/')) || !existsSync(file)) { res.writeHead(404).end('Not found'); return }
  const ext = file.slice(file.lastIndexOf('.'))
  res.writeHead(200, { 'Content-Type': TYPES[ext] ?? 'application/octet-stream', 'Cache-Control': 'no-cache' }).end(readFileSync(file))
}).listen(port, host, () => console.log(`Squad board for ${repo} on http://${host}:${port}/`))

const tick = forge ? oneAtATime(read) : read
void tick()
setInterval(() => void tick(), pollMs)
