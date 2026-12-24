// The address of a GitLab project (specs/104-orca-panel-gitlab.md, criteria 2 to 5).
import { assert, test } from 'orca/testing'
import { isAddress, notThisSquad, places, profileForge, readAddress } from './address'
import { REPO, URL_ } from './gitlab-fixtures'

test('reads the address of a project from any of its pages', () => {
  for (const [typed, kept] of [
    ['https://gitlab.com/group/project', 'https://gitlab.com/group/project'],
    ['  https://gitlab.com/group/project\n', 'https://gitlab.com/group/project'],
    [`${URL_}/acme/sub/shop.git/`, `${URL_}/acme/sub/shop`],
    ['https://gitlab.com/group/sub/project/-/issues?state=opened', 'https://gitlab.com/group/sub/project'],
    ['https://gitlab.com/group/project/-/blob/main/a b.md#L3', 'https://gitlab.com/group/project'],
    ['https://GitLab.com:443/Group/Project', 'https://gitlab.com/Group/Project'],
    ['https://gitlab.example.com:65535/a/b', 'https://gitlab.example.com:65535/a/b'],
    ['https://gitlab.example.com/~git/acme/shop', 'https://gitlab.example.com/~git/acme/shop'],
    // One `.git` goes: what is stored is still an address.
    ['https://gitlab.com/group/project.git.git', 'https://gitlab.com/group/project.git']
  ]) {
    assert.equal(readAddress(typed), kept, typed)
    assert.ok(isAddress(kept), kept)
  }
})

const REFUSED = [
  '', 'acme', 'acme/sub/shop', 'gitlab.com/group/sub/project', 'http://gitlab.com/group/project',
  'https://gitlab.com', 'https://gitlab.com/group', 'https://gitlab.com/group/', 'https://github.com/acme/shop',
  'https://GitHub.com:443/acme/shop', 'https://github.com:8443/acme/shop', 'https://me@gitlab.com/group/project',
  'https://me:pw@gitlab.com/group/project', 'https://gitlab.com:0/a/b', 'https://gitlab.com:65536/a/b',
  'https://gitlab.com:/a/b', 'https://gitlab.com:080/a/b', 'https:///a/b', 'https://gitlab.com/a/b?x=1',
  'https://gitlab.com/a/b#x', 'https://gitlab.com/a b/c', 'https://gitlab.com/a/b\nc', 'https://gitlab.com/$(id)/b',
  'https://gitlab.com/a//b', 'https://gitlab.com//a/b', 'https://gitlab.com/a/b//', 'https://gitlab.com/a/.git',
  'https://gitlab.com/./a/b', 'https://gitlab.com/a/../b', 'https://gitlab.com/a/..', 'https://gitlab.com/-a/b/c',
  'https://gitlab.com/a/-b', 'https://gitlab.com/a/b/-', 'https://-/a/b', 'https://gitlab.com\\a/b/c',
  // A Kelvin sign is not a k, whatever its lower case is.
  'https://\u212a.example.com/a/b',
  ...['acme/pro~ject', 'pro~ject/shop', 'acme/pro~ject/shop', 'acme/a%2Fb', 'acme/é', 'acme/a:b', 'acme/a@b',
    'a%2Fb/acme/shop', 'é/acme/shop', 'a:b/acme/shop', 'a@b/acme/shop'].map((p) => `https://gitlab.example.com/${p}`)
]
test('refuses what no instance and project can match', () => {
  for (const typed of REFUSED) assert.equal(readAddress(typed), null, typed)
  for (const kept of ['https://GitLab.com/a/b', 'https://gitlab.com:443/a/b', 'https://gitlab.com/a/b/'])
    assert.equal(isAddress(kept), false, kept)
})

test('tries each instance an address may name, the shortest first', () => {
  assert.deepEqual(places('https://h.example:8443/a/b/c/d'), [
    { url: 'https://h.example:8443', project: 'a/b/c/d' },
    { url: 'https://h.example:8443/a', project: 'b/c/d' },
    { url: 'https://h.example:8443/a/b', project: 'c/d' }
  ])
  assert.deepEqual(places('https://h.example/~git/acme/shop'), [{ url: 'https://h.example/~git', project: 'acme/shop' }])
})

test('reads the forge key of a profile, as a block or on one line', () => {
  const gitlab = { type: 'gitlab', url: URL_ }
  for (const text of [
    `repo: a/b\nforge:\n  type: gitlab\n  url: ${URL_}\nlanguage: English\n`,
    `forge:   # the forge\r\n\r\n  # type: github\r\n    url: "${URL_}"  # mine\r\n    type: 'gitlab'\r\n`,
    `forge: {type: gitlab, url: ${URL_}}\n`,
    `forge: { "url": "${URL_}", 'type': 'gitlab' } # type: github\n`,
    `forge: {"type":"gitlab","url":"${URL_}"}`,
    `# forge: {type: github}\nx:\n  forge:\n    type: github\n"forge":\n  type: gitlab\n  url: ${URL_}\n`
  ])
    assert.deepEqual(profileForge(text), gitlab, text)
  assert.deepEqual(profileForge('forge:\n  type: gitlab\n  more:\n    url: https://x.example\ntype: github\n'), { type: 'gitlab' })
  for (const text of ['', 'repo: a/b\n', '#forge: {type: gitlab}\n', ' forge:\n   type: gitlab\n', 'forge:\ntype: gitlab\n', 'forges: {type: gitlab}\n'])
    assert.deepEqual(profileForge(text), {}, text)
})

test('says why a project is not the one the squad works on', () => {
  const why = (profile: string | null) => notThisSquad(profile, { url: URL_, project: REPO })
  const github = `The squad of ${REPO} is set up for GitHub (.factory/project.yaml): follow it as owner/name.`
  const other = (url: string) => `The squad of ${REPO} is set up for ${url}, not ${URL_} (.factory/project.yaml).`
  assert.equal(why(null), `No .factory/project.yaml on the default branch of ${REPO}: the board shows a squad's project only.`)
  for (const text of ['', 'repo: a/b\n', `forge: {url: ${URL_}}\n`, 'forge:\n  type: github\n']) assert.equal(why(text), github, text)
  assert.equal(why('forge: {type: gitlab}\n'), other('no url'))
  for (const url of ['https://gitlab.com', 'https://gitlab.example.com:8443', `${URL_}2`, 'https://gitlab.example.com/gitlab'])
    assert.equal(why(`forge: {type: gitlab, url: ${url}}\n`), other(url))
  assert.equal(why('forge: {type: gitlab, url: https://GitLab.Example.com:8443/gitlab}\n'), null)
  assert.equal(notThisSquad('forge: {type: gitlab, url: https://GitLab.com:443}\n', { url: 'https://gitlab.com', project: 'a/b' }), null)
})
