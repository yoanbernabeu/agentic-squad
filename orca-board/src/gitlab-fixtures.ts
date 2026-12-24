// A GitLab project for the tests: a canned `glab` that answers the REST API from plain records, as
// GitLab filters, sorts and pages them, and the same topics as GitHub answers them (src/fixtures.ts).
import type { GhIssue } from './board'
import { issue, labeled } from './fixtures'
import type { GlDiff, GlEvent, GlIssue, GlMergeRequest, GlNote } from './gitlab'

export const URL_ = 'https://gitlab.example.com:8443/gitlab'
export const REPO = 'acme/sub/shop'
export const FORGE = { type: 'gitlab' as const, url: URL_ }
export const API = `${URL_}/api/v4/projects/acme%2Fsub%2Fshop`
export const page = (kind: string, n: number) => `${URL_}/${REPO}/-/${kind}/${n}`

/** A minute of the fixtures' day: `at(90)` is 01:30. */
export const at = (minute: number) => new Date(Date.parse('2026-12-13T00:00:00Z') + minute * 60_000).toISOString()

export type Item = GlIssue & {
  state: 'opened' | 'closed'
  events: GlEvent[]
  notes: GlNote[]
  /** Its merge requests, as `closed_by` lists them, each with its diffs. */
  mrs: (GlMergeRequest & { diffs?: GlDiff[] })[]
}
export const item = (iid: number, labels: string[], extra: Partial<Item> = {}): Item => ({
  iid,
  title: `Topic ${iid}`,
  web_url: page('issues', iid),
  description: null,
  labels,
  created_at: at(0),
  updated_at: at(600),
  closed_at: null,
  author: { username: 'someone' },
  state: 'opened',
  events: [],
  notes: [],
  mrs: [],
  ...extra
})
export const added = (name: string, minute: number): GlEvent => ({ action: 'add', created_at: at(minute), label: { name } })
export const note = (body: string, minute: number, system = false): GlNote => ({ body, system, created_at: at(minute) })
export const mr = (iid: number, state: string, extra: Partial<Item['mrs'][number]> = {}): Item['mrs'][number] => ({
  iid,
  project_id: 7,
  web_url: page('merge_requests', iid),
  state,
  draft: false,
  head_pipeline: null,
  ...extra
})

const encode = (text: string) => btoa(String.fromCharCode(...new TextEncoder().encode(text)))

/** `glab` over these issues; `calls` keeps each argv. */
export function fakeGlab(items: Item[], profile: string | null = null, calls: string[][] = []) {
  const reply = (url: URL): unknown => {
    const q = (name: string, or: string) => url.searchParams.get(name) ?? or
    const paged = (list: unknown[]) => list.slice((+q('page', '1') - 1) * +q('per_page', '20')).slice(0, +q('per_page', '20'))
    const sorted = <T extends { created_at: string }>(list: T[], key: 'created_at') => {
      const up = [...list].sort((a, b) => Date.parse(a[key]) - Date.parse(b[key]))
      return q('sort', 'desc') === 'desc' ? up.reverse() : up
    }
    const path = url.pathname.replace(new URL(API).pathname, '')
    const [, kind, n, what] = path.split('/')
    if (path === '') return { id: 7, default_branch: 'trunk' }
    if (path === '/repository/files/.factory%2Fproject.yaml' && profile !== null && q('ref', '') === 'trunk')
      return { encoding: 'base64', content: encode(profile) }
    if (path === '/issues') {
      const wanted = url.searchParams.get('labels')?.split(',') ?? []
      const kept = items.filter((i) => i.state === q('state', i.state) && wanted.every((l) => i.labels.includes(l)))
      return paged(sorted(kept, q('order_by', 'created_at') as 'created_at'))
    }
    if (kind === 'issues') {
      const found = items.find((i) => i.iid === Number(n))
      if (found && what === 'resource_label_events') return paged(found.events)
      if (found && what === 'notes') return paged(sorted(found.notes, 'created_at'))
      if (found && what === 'closed_by') return paged(found.mrs.map(({ diffs: _d, head_pipeline: _p, ...rest }) => rest))
    }
    const found = kind === 'merge_requests' && items.flatMap((i) => i.mrs).find((m) => m.iid === Number(n))
    if (found && what === 'diffs') return paged(found.diffs ?? [])
    if (found && !what) return found
    throw new Error(kind === 'repository' ? 'glab: 404 File Not Found (HTTP 404)' : `glab: 404 Not found (HTTP 404) ${path}`)
  }
  return async (args: string[]): Promise<string> => {
    calls.push(args)
    return JSON.stringify(reply(new URL(args[3])))
  }
}

/** The same topic as GitHub answers it, its merge request given as GitHub's. */
export const onGitHub = (i: Item, pr?: NonNullable<GhIssue['closedByPullRequestsReferences']>['nodes'][number]): GhIssue =>
  issue(i.iid, i.labels, {
    title: i.title,
    url: i.web_url,
    updatedAt: i.updated_at,
    body: i.description ?? '',
    timelineItems: { nodes: i.events.map((e) => labeled(e.label?.name ?? '', e.created_at)) },
    comments: { nodes: i.notes.map((n) => ({ body: n.body, createdAt: n.created_at })) },
    closedByPullRequestsReferences: { nodes: pr ? [pr] : [] }
  })

/** A project the panel follows: `fakeGlab` with what the panel's worker also asks. */
export type World = {
  url: string
  repo: string
  items: Item[]
  profile: string | null
  /** glab's message for a call that fails; undefined lets it through. */
  fail?: (url: string) => string | undefined
  /** Each read of the board waits for the next of these, when there is one. */
  gates: Promise<void>[]
  calls: string[][]
}
export const profileOf = (url: string) => `repo: x/y\nforge:\n  type: gitlab\n  url: ${url}\n`
export const world = (extra: Partial<World> = {}): World => ({
  url: URL_,
  repo: REPO,
  items: [],
  profile: profileOf(extra.url ?? URL_),
  gates: [],
  calls: [],
  ...extra
})
/** The call that each read of a board makes once. */
export const isRead = (args: string[]) => args.at(-1)?.includes('/repository/files/') ?? false

/** `glab` over these projects: any other address is `glab: HTTP 404`, unless `fail` says more. */
export function panelGlab(...worlds: World[]) {
  return async (args: string[]): Promise<string> => {
    const asked = args.at(-1) ?? ''
    const own = (w: World) => `${w.url}/api/v4/projects/${encodeURIComponent(w.repo)}`
    // A path is found whatever its case, as GitLab does.
    const isOf = (x: World) => `${asked}/`.toLowerCase().startsWith(`${own(x)}/`.toLowerCase())
    const w = worlds.find(isOf) ?? worlds[0]
    const url = isOf(w) ? own(w) + asked.slice(own(w).length) : asked
    w.calls.push(args)
    const message = w.fail?.(url)
    if (message !== undefined) throw new Error(message)
    if (!url.startsWith(own(w))) throw new Error('glab: HTTP 404')
    if (isRead(args)) await w.gates.shift()
    if (args.includes('PUT')) {
      const found = w.items.find((i) => i.iid === Number(url.split('/').at(-1)))
      found?.labels.push(args[args.indexOf('--raw-field') + 1].replace('add_labels=', ''))
      return JSON.stringify({ labels: found?.labels })
    }
    const out = await fakeGlab(w.items, w.profile)([...args.slice(0, 3), API + url.slice(own(w).length)])
    return url === own(w) ? JSON.stringify({ ...JSON.parse(out), path_with_namespace: w.repo }) : out
  }
}
