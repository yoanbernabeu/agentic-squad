// Reads a GitLab project for the board, and answers it in the shape of GitHub's answer (`GhAnswer`),
// so src/board.ts builds the same board from both. GitLab has no single query for it: one GET per
// list and per topic, each through `run` (src/glab.ts on the squad's server). Pure: no Node module.
import { asking } from './ask'
import { buildBoard, RELEASED, RELEASING_LABELS, TOPIC_LABELS, type GhAnswer, type GhIssue } from './board'

/** Runs glab with these arguments and answers its stdout; fails with glab's message. */
export type Run = (args: string[]) => Promise<string>

/** What the reader uses of GitLab's REST answers. */
export type GlIssue = {
  iid: number
  title: string
  web_url: string
  description: string | null
  labels: string[]
  created_at: string
  updated_at: string
  closed_at: string | null
  author: { username: string } | null
}
export type GlEvent = { action: string; created_at: string; label: { name: string } | null }
export type GlNote = { id?: number; body: string; system: boolean; created_at: string; updated_at?: string; author?: { id?: number } | null }
export type GlMergeRequest = {
  iid: number
  project_id?: number
  web_url: string
  state: string
  draft: boolean
  head_pipeline?: { status: string } | null
}
export type GlDiff = { diff: string; too_large?: boolean; collapsed?: boolean }

type PullRequests = NonNullable<GhIssue['closedByPullRequestsReferences']>['nodes']

const PER_PAGE = 100
/** Pages of open issues read to find the topics, and of any other list. */
const TOPIC_PAGES = 10
const MAX_PAGES = 100
const TOPICS = 50
const SQUAD = new Set<string>(TOPIC_LABELS)
/** Any state not listed here is a pipeline that has not ended. */
const CHECKS: Record<string, string> = { success: 'SUCCESS', failed: 'FAILURE', canceled: 'FAILURE' }

const isOpen = (mr: GlMergeRequest) => mr.state === 'opened' || mr.state === 'locked'
const names = (labels: string[]) => ({ nodes: labels.map((name) => ({ name })) })
/** Compared as times: an instance may write them with its own offset. */
const newest = (issues: GlIssue[]) => issues.sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at))

/** The feedback label a profile names, by the board's own rule. */
function supportLabelOf(profile: { text: string } | null): string {
  const none = { nodes: [] }
  return buildBoard('', { data: { repository: { profile, topics: none, shipped: none, inbox: none } } }, 0).supportLabel
}

/** The reads of the project `repo` (its full path) of the instance at `url` (no trailing `/`). */
function reader(run: Run, url: string, repo: string) {
  const host = url.replace('https://', '').split('/')[0]
  const project = `${url}/api/v4/projects/${encodeURIComponent(repo)}`
  const get = async <T>(path: string): Promise<T> =>
    JSON.parse(await run(['api', '--hostname', host, project + path])) as T

  /** The pages of a list, up to the first that is not full. */
  async function* pages<T>(path: string, most = MAX_PAGES): AsyncGenerator<T[]> {
    for (let page = 1; page <= most; page++) {
      const items = await get<T[]>(`${path}${path.includes('?') ? '&' : '?'}per_page=${PER_PAGE}&page=${page}`)
      yield items
      if (items.length < PER_PAGE) return
    }
  }
  /** The last `count` comments people and bots wrote, newest first. */
  async function lastNotes(iid: number, count: number): Promise<GlNote[]> {
    const out: GlNote[] = []
    for await (const notes of pages<GlNote>(`/issues/${iid}/notes?sort=desc&order_by=created_at`)) {
      out.push(...notes.filter((n) => !n.system))
      if (out.length >= count) break
    }
    return out.slice(0, count)
  }
  return { get, pages, lastNotes }
}

const editedAt = (n: GlNote) => (n.updated_at && n.updated_at !== n.created_at ? n.updated_at : null)

/** GitLab's Developer, the least the squad takes an order from (`squad forge` does the same). */
const TRUSTED_LEVEL = 30

/** The comment a topic waits on, from a member of the project only: anyone can comment on a public
 *  one. Null when no such comment asks; a member that cannot be read fails the read. */
export async function gitlabQuestion(run: Run, url: string, repo: string, iid: number): Promise<{ url: string; body: string; edited: boolean } | null> {
  const { get, lastNotes } = reader(run, url, repo)
  const trusted = async ({ author }: GlNote): Promise<boolean> => {
    const id = author?.id
    if (!Number.isSafeInteger(id)) return false
    const members = await get<{ id: number; access_level: number }[]>(`/members/all?user_ids%5B%5D=${id}`)
    return members.some((m) => m.id === id && m.access_level >= TRUSTED_LEVEL)
  }
  const note = await asking(await lastNotes(iid, 40), trusted, iid)
  return note && { url: `#note_${note.id}`, body: note.body, edited: editedAt(note) !== null }
}

/** Reads the whole project for the board. */
export async function readGitLab(run: Run, url: string, repo: string): Promise<GhAnswer> {
  const { get, pages, lastNotes } = reader(run, url, repo)
  async function all<T>(path: string): Promise<T[]> {
    const out: T[] = []
    for await (const items of pages<T>(path)) out.push(...items)
    return out
  }

  const issues = (state: 'opened' | 'closed', order: 'updated_at' | 'created_at', first: number, label?: string) =>
    get<GlIssue[]>(
      `/issues?state=${state}${label ? `&labels=${encodeURIComponent(label)}` : ''}&order_by=${order}&sort=desc&per_page=${first}&page=1`
    )

  /** The last `count` comments people and bots wrote, oldest first. */
  async function comments(iid: number, count: number) {
    return { nodes: (await lastNotes(iid, count)).reverse().map((n) => ({
        body: n.body,
        createdAt: n.created_at,
        ...(n.id ? { url: `#note_${n.id}`, lastEditedAt: editedAt(n) } : {})
      })) }
  }

  /** The one merge request the board shows, chosen as `buildBoard` does, with its details. */
  async function mergeRequest(found: GlMergeRequest[], projectId: number): Promise<PullRequests> {
    // One of another project has a number of that project: read here, it would be another one.
    const own = found.filter((m) => (m.project_id ?? projectId) === projectId)
    const chosen = own.find(isOpen) ?? own.find((m) => m.state === 'merged') ?? own[0]
    if (!chosen) return []
    const mr = await get<GlMergeRequest>(`/merge_requests/${chosen.iid}`)
    const lines = (await all<GlDiff>(`/merge_requests/${chosen.iid}/diffs`)).flatMap((d) => (d.diff ?? '').split('\n'))
    return [
      {
        number: mr.iid,
        url: mr.web_url,
        state: isOpen(mr) ? 'OPEN' : mr.state === 'merged' ? 'MERGED' : 'CLOSED',
        isDraft: mr.draft,
        additions: lines.filter((l) => l.startsWith('+')).length,
        deletions: lines.filter((l) => l.startsWith('-')).length,
        statusCheckRollup: mr.head_pipeline ? { state: CHECKS[mr.head_pipeline.status] ?? 'PENDING' } : null
      }
    ]
  }

  async function topic(i: GlIssue, projectId: number): Promise<GhIssue> {
    const [events, notes, closedBy] = await Promise.all([
      all<GlEvent>(`/issues/${i.iid}/resource_label_events`),
      comments(i.iid, 4),
      all<GlMergeRequest>(`/issues/${i.iid}/closed_by`)
    ])
    const added = events
      .filter((e) => e.action === 'add')
      .sort((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at))
      .slice(-20)
    return {
      number: i.iid,
      title: i.title,
      url: i.web_url,
      updatedAt: i.updated_at,
      body: i.description ?? '',
      labels: names(i.labels),
      timelineItems: {
        nodes: added.map((e) => ({ createdAt: e.created_at, ...(e.label ? { label: { name: e.label.name } } : {}) }))
      },
      comments: notes,
      closedByPullRequestsReferences: { nodes: await mergeRequest(closedBy, projectId) }
    }
  }
  /** One after the other: a squad's server is small, and each read is a glab process. */
  async function topics(list: GlIssue[], projectId: number): Promise<{ nodes: GhIssue[] }> {
    const nodes: GhIssue[] = []
    for (const i of list) nodes.push(await topic(i, projectId))
    return { nodes }
  }

  const { id, default_branch: branch } = await get<{ id: number; default_branch: string | null }>('')
  let profile: { text: string } | null = null
  // A project with no commit yet has no default branch, so no profile.
  if (branch) {
    try {
      const file = await get<{ content: string }>(
        `/repository/files/.factory%2Fproject.yaml?ref=${encodeURIComponent(branch)}`
      )
      profile = { text: new TextDecoder().decode(Uint8Array.from(atob(file.content), (c) => c.charCodeAt(0))) }
    } catch (error) {
      if (!String(error).includes('(HTTP 404)')) throw error
    }
  }

  // By number: an issue that moves while the pages are read may come twice.
  const open = new Map<number, GlIssue>()
  for await (const items of pages<GlIssue>('/issues?state=opened&order_by=updated_at&sort=desc', TOPIC_PAGES)) {
    for (const i of items) if (i.labels.some((l) => SQUAD.has(l))) open.set(i.iid, i)
    if (open.size >= TOPICS) break
  }
  // GitLab reads a list of labels as "all of them": one call for each.
  const [releasing, shipped, inbox, everything] = await Promise.all([
    Promise.all(RELEASING_LABELS.map((label) => issues('closed', 'updated_at', 10, label))),
    issues('closed', 'updated_at', 5, RELEASED),
    issues('opened', 'created_at', 50, supportLabelOf(profile)),
    issues('opened', 'created_at', 50)
  ])
  const closing = [...new Map(releasing.flat().map((i) => [i.iid, i])).values()]

  return {
    data: {
      repository: {
        profile,
        topics: await topics([...open.values()].slice(0, TOPICS), id),
        releasing: await topics(newest(closing).slice(0, 10), id),
        shipped: {
          nodes: await Promise.all(
            shipped.map(async (i) => ({
              number: i.iid,
              title: i.title,
              url: i.web_url,
              closedAt: i.closed_at ?? '',
              comments: await comments(i.iid, 2)
            }))
          )
        },
        inbox: { nodes: inbox.map((i) => ({ labels: names(i.labels) })) },
        everything: {
          nodes: everything.map((i) => ({
            number: i.iid,
            title: i.title,
            url: i.web_url,
            createdAt: i.created_at,
            author: i.author ? { login: i.author.username } : null,
            labels: names(i.labels)
          }))
        }
      }
    }
  }
}
