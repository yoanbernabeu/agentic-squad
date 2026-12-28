// What the bots do and what they ask, read by the web board's server while a page is open, one
// command at a time, and sent to every open page: nothing is read when nobody looks. Only what the
// page draws leaves the server. Kept apart from server.ts, which listens as soon as it is imported.
import { ruleOf, type Board } from '../src/board'
import { readQuestion } from '../src/ask'
import { gitlabQuestion, type Run } from '../src/gitlab'
import { askedOn, commentOf, localRows, readRows, type PsRow, type RunOrca } from '../src/live'
import type { BoardAnswer } from '../src/protocol'
import type { FullQuestion } from '../src/view'
import type { Source } from './gitlab'

/** From the end of a round to the next one. */
export const ROUND_MS = 12_000
/** A question is read again after this time. */
export const QUESTION_MS = 60_000
const ITEMS_MS = 5_000
/** A response ends after this time, and its page connects again: a phone that vanished is not read for longer. */
export const OPEN_MS = 300_000
const PING_MS = 25_000

export type Clock = { now: () => number; later: (job: () => void, ms: number) => () => void }
export type Deps = {
  source: Source
  /** The bots' names start with it: BOARD_BOT_PREFIX, never what the repo says. */
  prefix: string
  board: () => BoardAnswer
  orca: RunOrca
  /** `gh` or `glab`, whichever reads the source. */
  forge: Run
  clock: Clock
  log: (line: string) => void
}

/** The board without its one-line questions: nobody checked who wrote them. */
export function withoutQuestions(answer: BoardAnswer): BoardAnswer {
  if (answer.state !== 'ok') return answer
  const bare = <C extends Board['waiting'][number] | Board['stations'][number]['cards'][number]>({ question: _q, rule: _r, askedAt: _a, ...card }: C) =>
    card as unknown as C
  return { ...answer, waiting: answer.waiting.map(bare), stations: answer.stations.map((s) => ({ ...s, cards: s.cards.map(bare) })) }
}

const why = (error: unknown) => (error instanceof Error ? error.message : String(error)).split('\n')[0].slice(0, 300)

export function rounds({ source, prefix, board, orca, forge, clock, log }: Deps) {
  const pages = new Set<(data: string) => void>()
  /** Another one each time the last page closes: what was started for the one before stops. */
  let visit = 0
  let running = false
  let cancel: (() => void) | null = null

  // The result: the last read of the bots (null: it failed), the questions, and what was sent of them.
  let rows: PsRow[] | null | undefined
  const questions = new Map<number, { at: number; read: FullQuestion }>()
  let sent = ''
  /** The last failure of each kind of read, said once in the log. */
  const said = new Map<string, string>()
  const note = (what: string, message: string) => {
    if (said.get(what) !== message && message) log(`${what}: ${message}`)
    said.set(what, message)
  }

  /** Sends the result when it changed. */
  function publish(): void {
    const answer = board()
    if (rows === undefined || !pages.size) return
    if (answer.state === 'ok') for (const n of questions.keys()) if (!answer.waiting.some((c) => c.number === n)) questions.delete(n)
    let live: object = { state: 'none' }
    if (rows) {
      const known = new Set(answer.state === 'ok' ? answer.stations.flatMap((s) => s.cards.map((c) => c.number)) : [])
      const { jobs, last } = readRows(rows, known, prefix)
      live = {
        state: 'ok',
        jobs: jobs.map(({ bot, topic, since, tool }) => ({ bot, topic, since, tool })),
        last: Object.fromEntries(Object.entries(last).map(([bot, { text, at }]) => [bot, { text, at }]))
      }
    }
    const data = JSON.stringify({ live, questions: Object.fromEntries([...questions].map(([n, { read }]) => [n, read])) })
    if (data === sent) return
    sent = data
    for (const send of pages) send(data)
  }

  /** The question a topic waits on, as Orca asks it when that is the same one. */
  async function question(number: number, bot: string, orca: RunOrca, forge: Run): Promise<FullQuestion> {
    let asked: { url: string; body: string; edited: boolean } | null
    if (source.forge) asked = await gitlabQuestion(forge, source.forge.url, source.repo, number)
    else {
      const { url, body, token } = await readQuestion(forge, source.repo, number)
      asked = { url, body, edited: !token.endsWith('@') }
    }
    if (!asked) throw new Error('no question from a member in its last comments')
    const rule = ruleOf(asked.body)
    const comment = asked.edited ? null : commentOf(asked.url)
    const text = comment && (await askedOn(orca, 'local', prefix ? `${prefix}-${bot}` : bot, comment, ITEMS_MS))
    return text ? { text, comment: asked.body, rule } : { text: asked.body, rule }
  }

  async function round(): Promise<void> {
    const mine = visit
    const left = () => mine !== visit
    /** No command starts once the last page closed, not even the next one of a read. */
    const whileOpen = <A extends unknown[]>(run: (...args: A) => Promise<string>) => async (...args: A) => {
      if (left()) throw new Error('no page is open')
      return run(...args)
    }
    const [askOrca, askForge] = [whileOpen(orca), whileOpen(forge)]

    let got: PsRow[] | null = null
    let failure = ''
    try {
      got = await localRows(askOrca)
      readRows(got, new Set(), prefix) // rows of another shape are no answer either
    } catch (error) {
      got = null
      failure = why(error)
    }
    if (left()) return
    note('activity', failure)
    rows = got
    publish()

    const answer = board()
    for (const c of answer.state === 'ok' ? answer.waiting : []) {
      const last = questions.get(c.number)
      if (last && clock.now() - last.at < QUESTION_MS) continue
      let read: FullQuestion = null
      let failure = ''
      try {
        read = await question(c.number, c.bot ?? 'gatekeeper', askOrca, askForge)
      } catch (error) {
        failure = why(error)
      }
      if (left()) return
      note(`question of #${c.number}`, failure)
      questions.set(c.number, { at: clock.now(), read })
      publish()
    }
  }

  async function start(): Promise<void> {
    cancel = null
    if (running || !pages.size) return
    running = true
    const mine = visit
    try {
      await round()
    } catch (error) {
      log(why(error))
    }
    running = false
    if (!pages.size) return
    // Opened again while the last command of the visit before was still running.
    if (mine !== visit) void start()
    else cancel = clock.later(() => void start(), ROUND_MS)
  }

  /** A page opens; answers what to call when it closes. */
  function join(send: (data: string) => void): () => void {
    pages.add(send)
    if (sent) send(sent)
    if (pages.size === 1) void start()
    return () => {
      if (!pages.delete(send) || pages.size) return
      visit++
      cancel?.()
      cancel = null
      rows = undefined
      questions.clear()
      sent = ''
    }
  }

  return { join, /** The board was read again: other topics may be on it. */ boardRead: publish }
}

/** The part of a response that a page stays on. */
type Response = { write: (text: string) => unknown; end: () => unknown; on: (event: 'close', job: () => void) => unknown }

/** Keeps a page connected to the result, until it goes or for OPEN_MS. */
export function hold(res: Response, join: ReturnType<typeof rounds>['join'], clock: Clock, gone: () => void): void {
  const leave = join((data) => res.write(`event: live\ndata: ${data}\n\n`))
  let ping: () => void
  const beat = () => { ping = clock.later(() => { res.write(': ping\n\n'); beat() }, PING_MS) }
  beat()
  const close = () => {
    ping()
    end()
    leave()
    gone()
  }
  const end = clock.later(() => { close(); res.end() }, OPEN_MS)
  res.on('close', close)
}
