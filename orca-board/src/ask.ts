// The owner's answer from the board, on GitHub: reads the question a topic waits on, in full, and
// adds `human:go` or `human:no-go`, the label the squad already takes as an answer (squad/FLOW.md).
// The label goes on only when the question is still, word for word, the one the owner has read.
import { NEEDS_HUMAN } from './board'
import { t } from './words'

export type Question = {
  number: number
  title: string
  /** The comment that asks. */
  url: string
  /** Its whole text. */
  body: string
  /** Which text this is: the comment and its last edit. */
  token: string
  /** The same question as the bot asks it in Orca, in the owner's language, when it was found. */
  orca?: string
}
export type Decision = 'go' | 'no-go'
type Gh = (args: string[]) => Promise<string>

const ASK = `
query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    issue(number: $number) {
      number title state
      labels(first: 50) { nodes { name } }
      comments(last: 40) { nodes { id url body lastEditedAt authorAssociation } }
    }
  }
}`
type AskAnswer = {
  data: {
    repository: {
      issue: {
        number: number
        title: string
        state: string
        labels: { nodes: { name: string }[] }
        comments: { nodes: { id: string; url: string; body: string; lastEditedAt: string | null; authorAssociation: string }[] }
      } | null
    } | null
  }
}

/** Anyone can comment on a public repository: only a member's comment is the squad's question. */
const TRUSTED = ['OWNER', 'MEMBER', 'COLLABORATOR']
/** The comment a topic waits on: the newest trusted one that asks, from the newest to the oldest.
 *  Null when there is none; throws when the owner's answer was already relayed. The same on both
 *  forges: each says whom it trusts. */
export async function asking<C extends { body: string }>(newestFirst: C[], trusted: (c: C) => boolean | Promise<boolean>, number: number): Promise<C | null> {
  for (const c of newestFirst) {
    const relayed = /Decision relayed/i.test(heading(c.body))
    if (!relayed && !/\*\*Question\s*:\*\*/.test(c.body)) continue
    if (!(await trusted(c))) continue
    if (relayed) throw refusal(t('#{n} was already answered in Orca: the squad is relaying it.', { n: number }))
    return c
  }
  return null
}
const heading = (body: string) => body.trimStart().split('\n', 1)[0]
export const refusal = (message: string) => Object.assign(new Error(message), { code: 'action_failed' })

export async function readQuestion(gh: Gh, repo: string, number: number): Promise<Question> {
  const [owner, name] = repo.split('/')
  const out = await gh(['api', 'graphql', '-f', `query=${ASK}`, '-f', `owner=${owner}`, '-f', `name=${name}`, '-F', `number=${number}`])
  const issue = (JSON.parse(out) as AskAnswer).data.repository?.issue
  if (!issue || issue.state !== 'OPEN') throw refusal(t('#{n} is closed: nothing to answer.', { n: number }))
  const labels = issue.labels.nodes.map((l) => l.name)
  if (!labels.includes(NEEDS_HUMAN) || labels.includes('human:go') || labels.includes('human:no-go'))
    throw refusal(t('#{n} no longer waits for you: it was answered meanwhile.', { n: number }))
  const c = await asking([...issue.comments.nodes].reverse(), (c) => TRUSTED.includes(c.authorAssociation), number)
  if (c) return { number, title: issue.title, url: c.url, body: c.body, token: `${c.id}@${c.lastEditedAt ?? ''}` }
  throw refusal(t('The question of #{n} was not found in its last comments: answer in Orca or on GitHub.', { n: number }))
}

export async function decide(gh: Gh, repo: string, number: number, token: string, decision: Decision): Promise<void> {
  const now = await readQuestion(gh, repo, number)
  if (now.token !== token) throw refusal(t('The question of #{n} changed since you opened it. Read it again before you answer.', { n: number }))
  await gh(['issue', 'edit', String(number), '--repo', repo, '--add-label', decision === 'go' ? 'human:go' : 'human:no-go'])
}
