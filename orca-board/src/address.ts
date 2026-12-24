// The address of a GitLab project: what the panel's field takes, which instance and project it may
// name, and the forge a squad's profile names. Pure: no Node module, no call.

/** `group/project`, subgroups allowed. */
export function isProject(path: string): boolean {
  const parts = path.split('/')
  return parts.length > 1 && parts.every((p) => /^[\w.-]+$/.test(p) && !p.startsWith('-') && p !== '.' && p !== '..')
}

/** The rule of GitLabURLOK (internal/forge/env.go): `https://<host>[:<port>][/<path>]`. */
export function isInstance(url: string): boolean {
  const m = /^https:\/\/[A-Za-z0-9.-]+(?::([1-9]\d{0,4}))?(?:\/[A-Za-z0-9._~-]+)*$/.exec(url)
  return m !== null && Number(m[1] ?? 443) <= 65535
}

/** An instance (no trailing `/`) and the full path of a project on it. */
export type Place = { url: string; project: string }

/** `<host>[:<port>]` of an address or of an instance. */
export const hostOf = (url: string) => url.replace('https://', '').split('/')[0]

/** The same url, its host in lower case and without the port https has anyway. */
const sameHost = (url: string) =>
  url.replace(/^https:\/\/[^/]*/, (h) => h.replace(/[A-Z]/g, (c) => c.toLowerCase()).replace(/:443$/, ''))

/** Each instance and project an address may name, the shortest instance first: an instance may be
 *  under a path, and nothing in an address says where the project starts. */
export function places(address: string): Place[] {
  const [host, ...parts] = address.replace('https://', '').split('/')
  return parts
    .map((_, i) => ({ url: ['https:/', host, ...parts.slice(0, i)].join('/'), project: parts.slice(i).join('/') }))
    .filter((p) => isInstance(p.url) && isProject(p.project))
}

/** Whether the storage may hold it: an address as `readAddress` answers it. */
export function isAddress(value: string): boolean {
  const m = /^https:\/\/([^/]+)\/(.+)$/.exec(value)
  if (!m || sameHost(value) !== value || m[1].split(':')[0] === 'github.com') return false
  return !m[2].split('/').some((p) => p === '' || p === '.' || p === '..' || p.startsWith('-')) && places(value).length > 0
}

/** The address of the project a person pasted, from any of its pages; null when it is not one. */
export function readAddress(typed: string): string | null {
  const address = sameHost(typed.trim().split('/-/')[0].replace(/\/$/, '').replace(/\.git$/, ''))
  return isAddress(address) ? address : null
}

/** A quoted or plain YAML value; a plain one ends at a space. */
const VALUE = `"[^"]*"|'[^']*'|[^\\s,{}"'#][^\\s,{}]*`
const FLOW = new RegExp(`("[^"]*"|'[^']*'|[^\\s,{}:"']+)\\s*:(?:\\s+|(?=["']))(${VALUE})`, 'g')
const LINE = new RegExp(`^(\\s+)("[^"]*"|'[^']*'|[^\\s:"'#]+)\\s*:\\s+(${VALUE})\\s*(?:\\s#.*)?$`)
const bare = (text: string) => text.replace(/^(["'])(.*)\1$/, '$2')

/** The `forge` key of a .factory/project.yaml, as a block or on one line; {} when it has none. */
export function profileForge(profile: string): { type?: string; url?: string } {
  const lines = profile.split(/\r?\n/)
  const at = lines.findIndex((l) => /^(["']?)forge\1\s*:(?:\s|$)/.test(l))
  if (at < 0) return {}
  const flow = /^[^{]*:\s+\{([^}]*)\}/.exec(lines[at])
  if (flow) return Object.fromEntries([...flow[1].matchAll(FLOW)].map((m) => [bare(m[1]), bare(m[2])]))
  const found: Record<string, string> = {}
  let indent = ''
  for (const line of lines.slice(at + 1)) {
    if (/^\s*(?:#.*)?$/.test(line)) continue
    if (!/^\s/.test(line)) break
    const m = LINE.exec(line)
    indent ||= /^\s+/.exec(line)?.[0] ?? ''
    // Deeper lines are the value of another key.
    if (m && m[1] === indent) found[bare(m[2])] = bare(m[3])
  }
  return found
}

/** Why the squad of `project` is not the one its profile sets up on `url`; null when it is. */
export function notThisSquad(profile: string | null, { url, project }: Place): string | null {
  if (profile === null)
    return `No .factory/project.yaml on the default branch of ${project}: the board shows a squad's project only.`
  const forge = profileForge(profile)
  if (forge.type !== 'gitlab')
    return `The squad of ${project} is set up for GitHub (.factory/project.yaml): follow it as owner/name.`
  if (forge.url !== undefined && sameHost(forge.url) === sameHost(url)) return null
  return `The squad of ${project} is set up for ${forge.url || 'no url'}, not ${url} (.factory/project.yaml).`
}
