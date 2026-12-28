import { assert, test } from 'orca/testing'
import { buildBoard } from './board'
import { answer, issue, labeled, NOW } from './fixtures'
import { DEFAULT_UI, duration, floorPanel, render } from './view'
import { buildScene } from './scene'

const ok = (topics: Parameters<typeof answer>[0]) => ({
  state: 'ok' as const,
  ...buildBoard('acme/shop', answer(topics), NOW)
})

test('escapes what comes from GitHub', () => {
  const html = render(
    ok([
      issue(1, ['factory:needs-human'], {
        title: '<img src=x onerror=alert(1)>',
        comments: {
          nodes: [
            {
              body: '### 🛡️ Needs a human\n**Rule:** <b>x</b>  ·  **Question:** <script>alert(1)</script>',
              createdAt: '2026-12-13T09:00:00Z'
            }
          ]
        }
      })
    ]),
    NOW
  )
  assert.ok(!html.includes('<img src=x'), 'title escaped')
  assert.ok(!html.includes('<script>'), 'question escaped')
  assert.ok(!html.includes('<b>x</b>'), 'rule escaped')
  assert.ok(html.includes('&lt;script&gt;'))
})

test('only links to GitHub', () => {
  const html = render(ok([issue(1, ['factory:intake'], { url: 'javascript:alert(1)' })]), NOW)
  assert.ok(!html.includes('javascript:'))
})

const asking = () =>
  ok([
    issue(1, ['factory:needs-human'], {
      timelineItems: { nodes: [labeled('factory:ready-for-dev', '2026-12-13T09:00:00Z')] },
      comments: { nodes: [{ body: '### 🛡️ Needs a human\n**Rule:** deps  ·  **Question:** May I add it?', createdAt: '2026-12-13T09:00:00Z' }] }
    }),
    issue(2, ['factory:in-review', 'factory:in-progress'], { title: 'Coupons' }),
    issue(3, ['factory:intake'], { title: 'Queued one' })
  ])

test('shows by default only what waits for you, and why, and what is in progress', () => {
  const html = render(asking(), NOW)
  const needs = html.slice(html.indexOf('Waiting for you'), html.indexOf('In progress'))
  assert.ok(needs.includes('<span class="step-name" title="Step 5 of 7: Dev">Dev</span>') && needs.includes('dev asks you, rule deps'))
  assert.ok(needs.includes('title="Step 5 of 7: Dev"'))
  assert.ok(needs.includes('<p class="question">May I add it?</p>'))
  const work = html.slice(html.indexOf('In progress'))
  assert.ok(work.includes('<span class="step-name" title="Step 6 of 7: Review">Review</span>') && work.includes('<span class="doing">review is working on it</span>'))
  assert.ok(work.includes('Queued one') && work.includes('next: po'), 'a topic between two bots is in progress too')
  assert.ok(work.indexOf('Coupons') < work.indexOf('Queued one'), 'at work first')
  assert.ok(work.includes('In progress<span class="count">2, 1 at work</span>'))
  assert.ok(html.includes('<p class="status">Updated just now.</p>'), 'no counts twice')
  assert.ok(!html.includes('Show everything') && !html.includes('id="station-'), 'nothing else')
  assert.ok(html.includes('class="topic working" id="topic-2"'))
})

test('draws where a topic stands as a small track: steps done, this one, those to come', () => {
  const html = render(ok([issue(2, ['factory:ready-for-dev'])]), NOW)
  const pips = html.slice(html.indexOf('<span class="pips"'), html.indexOf('<span class="step-name"'))
  assert.equal((pips.match(/class="done"/g) ?? []).length, 4)
  assert.equal((pips.match(/class="here"/g) ?? []).length, 1)
  assert.equal((pips.match(/<i class="">/g) ?? []).length, 2)
  assert.ok(html.includes('<span class="tip-step">Spec</span><span class="tip-bot"><img class="avatar" src="../assets/bots/spec.png"'), 'a step shows its bots')
  assert.ok(html.includes('alt="" width="20" height="20">spec-review</span>'))
})

const item = (number: number) => ({ number, title: 'X', url: `https://github.com/acme/shop/issues/${number}`, at: NOW - 3600_000, author: 'vv7r', labels: ['idea'] })

test('puts the issues no bot picks up among what waits for you', () => {
  const html = render({ ...ok([]), outside: [item(9), item(10)] }, NOW)
  const needs = html.slice(html.indexOf('Waiting for you'), html.indexOf('In progress'))
  assert.ok(needs.includes('Waiting for you<span class="count">1</span>'))
  assert.ok(needs.includes('2 issues no bot picks up'))
  assert.ok(needs.includes('data-bring="9,10" data-to="discovery">Send all 2 to discovery'))
  assert.ok(needs.includes('data-outside aria-expanded="false"'))
  assert.ok(!needs.includes('data-to="po"'), 'one by one only once unfolded')
  assert.ok(!html.includes('Nothing waits for you.'))
})

test('says so when nothing waits and nothing is in the flow', () => {
  const html = render(ok([]), NOW)
  assert.ok(html.includes('Nothing waits for you.'))
  assert.ok(html.includes('Nothing in the flow.'))
})

test('says where to answer in the details of a waiting topic', () => {
  const board = ok([issue(1, ['factory:needs-human', 'factory:gate'])])
  assert.ok(!render(board, NOW).includes('Needs you, or add'))
  const open = render(board, NOW, '', { ...DEFAULT_UI, open: [1] })
  assert.ok(open.includes('Answer gatekeeper in Orca, under Needs you, or add <code>human:go</code>'))
  assert.ok(open.includes('data-toggle="1" aria-expanded="true"'))
})

test('says when a waiting topic has no step', () => {
  const html = render(ok([issue(2, ['factory:needs-human'])]), NOW)
  assert.ok(html.includes('<span class="step-name" title="Without a step">Without a step</span>') && html.includes('The squad asks you'))
})

test('says what a bot does in plain words', () => {
  const html = render(ok([issue(3, ['factory:ready-for-dev', 'factory:in-progress']), issue(4, ['factory:ready-for-dev'])]), NOW)
  assert.ok(html.includes('class="topic working" id="topic-3"'))
  assert.ok(html.includes('<span class="doing">dev is working on it</span>'))
  assert.ok(html.includes('In progress<span class="count">2, 1 at work</span>'))
  assert.ok(html.includes('next: dev'))
  assert.ok(html.includes('Nothing waits for you.'))
})

test('asks for the repo first, and explains a GitHub problem', () => {
  assert.ok(render({ state: 'no-repo' }, NOW).includes('GitHub repository'))
  const html = render({ state: 'error', repo: 'acme/shop', message: 'Run `gh auth login`.' }, NOW)
  assert.ok(html.includes('Cannot read GitHub.'))
  assert.ok(html.includes('Run `gh auth login`.'))
})

test('says durations the way people do', () => {
  assert.equal(duration(20_000), 'less than a minute')
  assert.equal(duration(12 * 60_000), '12 min')
  assert.equal(duration(3 * 3600_000), '3 h')
  assert.equal(duration(26 * 3600_000), '1 day')
  assert.equal(duration(-5000), 'less than a minute')
})

test('says what looks wrong in the line of a topic', () => {
  const html = render(ok([issue(3, ['factory:in-review'], { updatedAt: '2026-12-10T10:00:00Z' })]), NOW)
  assert.ok(html.includes('class="topic wrong"'))
  assert.ok(html.includes('<span class="bad">here for 3 days</span>'))
})

const red = {
  closedByPullRequestsReferences: {
    nodes: [
      {
        number: 9,
        url: 'https://github.com/acme/shop/pull/9',
        state: 'OPEN' as const,
        isDraft: true,
        additions: 1,
        deletions: 0,
        statusCheckRollup: { state: 'FAILURE' }
      }
    ]
  }
}

test('says failing tests at Tests are the plan, and in red only past Dev', () => {
  const tests = render(ok([issue(24, ['factory:ready-for-tests'], red)]), NOW)
  assert.ok(tests.includes('tests fail, as planned'))
  assert.ok(!tests.includes('class="bad"') && !tests.includes('class="topic wrong"'))
  const review = render(ok([issue(26, ['factory:in-review'], red)]), NOW)
  assert.ok(review.includes('<span class="bad">checks fail</span>') && review.includes('class="topic wrong"'))
})

test('marks a move younger than the last look only', () => {
  const board = ok([issue(1, ['factory:ready-for-dev'])])
  board.stations[4].cards[0].moved = { from: 'review', at: NOW - 1000 }
  const fresh = render(board, NOW, '', { ...DEFAULT_UI, seenAt: NOW - 5000 })
  assert.ok(fresh.includes('<span class="new">from Review</span>'))
  assert.ok(fresh.includes('1 changed since your last look'))
  const seen = render(board, NOW, '', { ...DEFAULT_UI, seenAt: NOW })
  assert.ok(!seen.includes('from Review'))
})

test('an answered topic no longer waits for you: it waits for the gatekeeper', () => {
  const html = render(ok([issue(4, ['factory:needs-human', 'factory:gate', 'human:go'])]), NOW)
  assert.ok(html.includes('You said Go, the gatekeeper relays it'))
  assert.ok(html.includes('Nothing waits for you.'))
  assert.ok(!html.includes('class="topic needs"'))
})

test('keeps what shipped this week at the end, folded until it is opened', () => {
  const board = {
    ...ok([]),
    shipped: [{ number: 15, title: 'Pin yq', url: 'https://github.com/acme/shop/issues/15', at: NOW - 600_000, version: 'v0.1.0' }]
  }
  const html = render(board, NOW, '', { ...DEFAULT_UI, seenAt: NOW })
  assert.ok(html.includes('Shipped this week<span class="count">1</span>'))
  assert.ok(html.includes('shipped in v0.1.0'))
  assert.ok(!html.includes('data-shipped open'))
  assert.ok(!render(board, NOW, '', { ...DEFAULT_UI, seenAt: NOW - 3600_000 }).includes('data-shipped open'), 'folded even on news')
  assert.ok(render(board, NOW, '', { ...DEFAULT_UI, shippedOpen: true }).includes('data-shipped open'))
})

test("keeps one line above the building in Orca's panel, and what shipped folded", () => {
  const shipped = [{ number: 15, title: 'Pin yq', url: 'https://github.com/acme/shop/issues/15', at: NOW - 600_000, version: 'v0.1.0' }]
  const ui = { ...DEFAULT_UI, seenAt: NOW - 3600_000 }
  const html = render({ ...ok([]), shipped }, NOW, '', { ...ui, view: 'building' })
  const sky = html.slice(0, html.indexOf('data-stage'))
  assert.ok(!sky.includes('class="status"') && !sky.includes('Nothing waits for you.'))
  assert.ok(sky.includes('title="acme/shop">shop</h1>') && sky.includes('title="Updated just now. Refresh now"'))
  assert.ok(html.slice(html.indexOf('data-stage')).includes('Updated just now.'), 'said under the building')
  assert.ok(html.includes('data-shipped>'), 'folded even on news')
  const list = render({ ...ok([]), shipped }, NOW, '', { ...ui, view: 'list' })
  assert.ok(list.includes('data-shipped>') && list.includes('Nothing waits for you.'))
  assert.ok(render({ ...ok([]), shipped }, NOW, '', { ...ui, view: 'building', shippedOpen: true }).includes('data-shipped open'), 'opens on a press')
})

test('unfolds the issues no bot picks up, each with its buttons', () => {
  const html = render({ ...ok([]), outside: [item(9), item(10)] }, NOW, '', { ...DEFAULT_UI, outsideOpen: true })
  assert.ok(html.includes('data-outside aria-expanded="true"'))
  assert.ok(html.includes('by vv7r, labelled idea'))
  assert.ok(html.includes('label <code>support</code>'))
  assert.ok(html.includes('data-bring="9" data-to="discovery"'))
  assert.ok(html.includes('data-bring="10" data-to="po"'))
  assert.ok(html.includes('data-bring="9,10" data-to="discovery">Send all 2 to discovery'))
})

test('shows the topics that wait for another one apart, with what they wait for', () => {
  const html = render(
    ok([
      issue(46, ['factory:intake', 'factory:blocked'], { body: 'Depends on #45' }),
      issue(47, ['factory:intake', 'factory:blocked'], { body: 'Depends on #45 and #46' }),
      issue(48, ['factory:intake'], { title: 'Free one' })
    ]),
    NOW
  )
  const work = html.slice(html.indexOf('id="work-title"'), html.indexOf('id="blocked-title"'))
  assert.ok(work.includes('Free one') && !work.includes('topic-46'), 'not in progress')
  assert.ok(work.includes('In progress<span class="count">1</span>'))
  const blocked = html.slice(html.indexOf('id="blocked-title"'))
  assert.ok(blocked.includes('Waiting for another topic<span class="count">2</span>'))
  assert.ok(blocked.includes('<li class="topic blocked" id="topic-46">'))
  assert.ok(blocked.includes('<a class="dep off" href="https://github.com/acme/shop/issues/45" data-external><span class="dep-num">#45</span><span class="dep-state">not on the line</span></a>'))
  assert.ok(blocked.includes('<a class="dep wait" href="https://github.com/acme/shop/issues/46" data-external><span class="dep-num">#46</span><span class="dep-state">waiting too</span></a>'), 'a dependency that waits too says so')
  assert.ok(!blocked.includes('next: po') && !blocked.includes('class="pips"'), 'no bot takes it meanwhile, no track of steps')
})

test('says nothing of a section for blocked topics when there is none', () => {
  const html = render(ok([issue(48, ['factory:intake'])]), NOW)
  assert.ok(!html.includes('Waiting for another topic'))
})

test('says where each topic a blocked one waits for stands now', () => {
  const html = render(
    ok([
      issue(45, ['factory:ready-for-spec', 'factory:in-progress']),
      issue(41, ['factory:needs-human'], { timelineItems: { nodes: [labeled('factory:spec-review', '2026-12-13T09:00:00Z')] } }),
      issue(46, ['factory:intake', 'factory:blocked'], { body: 'Depends on #45 and #41' })
    ]),
    NOW
  )
  assert.ok(html.includes('<span class="dep-num">#45</span><span class="dep-state">Spec, at work</span>'))
  assert.ok(html.includes('<a class="dep needs" href="https://github.com/acme/shop/issues/41" data-external><span class="dep-num">#41</span><span class="dep-state">needs you</span></a>'))
})

// The board of a GitLab project (specs/47-board-gitlab.md, criteria 13 and 14).
import { openableUrl } from './view'

const GITLAB = 'https://gitlab.example.com:8443/gitlab'
const gitlab = (url = GITLAB) => ({ type: 'gitlab' as const, url })

test('opens the pages of the forge the board was read from, and no other', () => {
  const allowed = `${GITLAB}/acme/sub/shop/-/issues/3`
  for (const forge of [gitlab(), gitlab(`${GITLAB}/`)]) {
    assert.equal(openableUrl(allowed, forge), true)
    for (const url of [
      GITLAB,
      `${GITLAB}x/acme/sub/shop`,
      'https://gitlab.example.com:8443.evil/gitlab/x',
      'https://gitlab.example.com:8443@evil.example/gitlab/x',
      'http://gitlab.example.com:8443/gitlab/x',
      'https://GitLab.example.com:8443/gitlab/x',
      'https://gitlab.com/acme/shop',
      'https://github.com/acme/shop/issues/3',
      'javascript:alert(1)'
    ])
      assert.equal(openableUrl(url, forge), false, url)
  }
  assert.equal(openableUrl('https://gitlab.example.com.evil/x', gitlab('https://gitlab.example.com')), false)
  assert.equal(openableUrl('https://github.com/acme/shop/issues/3'), true)
  assert.equal(openableUrl('https://github.com.evil/x'), false)
  assert.equal(openableUrl(`${GITLAB}/x`), false)
})

/** A board with every kind of link: card, PR, dependency, shipped and outside issue. */
const linked = (page: (kind: string, n: number) => string) => {
  const pr = { ...red.closedByPullRequestsReferences.nodes[0], url: page('merge_requests', 9) }
  return {
    ...ok([
      issue(1, ['factory:in-review'], { url: page('issues', 1), closedByPullRequestsReferences: { nodes: [pr] } }),
      issue(2, ['factory:intake', 'factory:blocked'], { url: page('issues', 2), body: 'Depends on #1' })
    ]),
    shipped: [{ number: 4, title: 'Done', url: page('issues', 4), at: NOW, version: null }],
    outside: [{ ...item(5), url: page('issues', 5) }]
  }
}
const all = { ...DEFAULT_UI, open: [1], outsideOpen: true }
const links = (html: string) => [...html.matchAll(/<a [^>]*href="([^"]*)"( data-external)?/g)].map((m) => [m[1], Boolean(m[2])])

test('on GitLab, draws the links of the instance and none of GitHub', () => {
  const page = (kind: string, n: number) => `${GITLAB}/acme/sub/shop/-/${kind}/${n}`
  const mine = links(render({ ...linked(page), forge: gitlab() }, NOW, '', all))
  const urls = [page('issues', 5), page('issues', 1), page('merge_requests', 9), page('issues', 2), page('issues', 1), page('issues', 4)]
  assert.deepEqual(mine, urls.map((url) => [url, true]))
  const github = linked((kind, n) => `https://github.com/acme/shop/${kind}/${n}`)
  assert.deepEqual(links(render({ ...github, forge: gitlab() }, NOW, '', all)), urls.map(() => ['#', true]))
  assert.deepEqual(links(render(linked(page), NOW, '', all)), urls.map(() => ['#', true]), 'nor GitLab links on GitHub')
})

test('the rest of the page is the same on both forges', () => {
  const plain = (html: string) => html.replace(/href="[^"]*"/g, '')
  const board = linked((kind, n) => `${GITLAB}/acme/sub/shop/-/${kind}/${n}`)
  assert.equal(plain(render({ ...board, forge: gitlab() }, NOW, '', all)), plain(render(board, NOW, '', all)))
})

test('says GitLab cannot be read, with no repo form', () => {
  const error = { state: 'error' as const, repo: 'acme/sub/shop', message: 'glab: 401 <Unauthorized>' }
  const html = render({ ...error, forge: gitlab() }, NOW)
  assert.ok(html.includes('Cannot read GitLab.') && html.includes('glab: 401 &lt;Unauthorized&gt;'))
  assert.ok(!html.includes('GitHub') && !html.includes('data-repo-form'))
  const github = render(error, NOW)
  assert.ok(github.includes('Cannot read GitHub.') && github.includes('data-repo-form') && github.includes('GitHub repository'))
})

// The Orca panel on GitLab (specs/104-orca-panel-gitlab.md, criteria 8, 12 and 13).
test('a GitLab error offers another repository, without a form', () => {
  const html = render({ state: 'error', repo: 'acme/sub/shop', message: 'glab: HTTP 500', forge: gitlab() }, NOW)
  assert.match(html, /<button [^>]*data-change-repo>Follow another repository<\/button>/)
  assert.ok(html.includes('Cannot read GitLab.') && html.includes('glab: HTTP 500') && !html.includes('data-repo-form'))
})

test('the form asks for a GitHub repository or a GitLab address', () => {
  const html = render({ state: 'no-repo' }, NOW, 'No <b>such</b> repo')
  for (const text of [
    '>GitHub repository or GitLab project address</label>',
    'placeholder="owner/name"',
    '>Like acme/shop, or https://gitlab.com/group/project.<',
    'No &lt;b&gt;such&lt;/b&gt; repo'
  ])
    assert.ok(html.includes(text), text)
})

test('escapes what comes from GitLab, wherever it is shown', () => {
  const bad = '<img src=x onerror=alert(1)>'
  const base = ok([
    issue(1, ['factory:needs-human', 'factory:in-review'], {
      title: bad,
      comments: { nodes: [{ body: `### 🛡️ Needs a human\n**Rule:** x  ·  **Question:** ${bad}`, createdAt: '2026-12-13T09:00:00Z' }] }
    })
  ])
  const outside = [{ number: 5, title: bad, url: `${GITLAB}/a/b/-/issues/5`, author: bad, labels: [bad], at: NOW }]
  const ui = { ...DEFAULT_UI, open: [1], outsideOpen: true, bringError: `Could not add ${bad} to #5: ${bad}` }
  const board = render({ ...base, outside, forge: gitlab() }, NOW, '', ui)
  const error = render({ state: 'error', repo: 'a/b', message: `set up for ${bad}, not ${GITLAB}`, forge: gitlab() }, NOW)
  for (const html of [board, error]) assert.ok(!html.includes('<img src=x') && html.includes('&lt;img src=x'))
  // Title, question, and of the outside issue its title, author and label, and twice in the failure.
  assert.equal(board.split('&lt;img src=x').length - 1, 7)
})

// ---------- Orca's panel: the building, and the owner's answer ----------
const twoTopics = () => ({ state: 'ok' as const, ...buildBoard('acme/shop', answer([issue(9, ['factory:needs-human', 'factory:gate']), issue(3, ['factory:ready-for-dev', 'factory:in-progress'])]), NOW) })

test('the plain list has neither the building nor the answers', () => {
  const html = render(twoTopics(), NOW)
  for (const only of ['data-view', 'data-answer', 'data-open-bot', 'data-stage']) assert.ok(!html.includes(only), only)
})

test('the building keeps what waits for the owner on top, once', () => {
  const board = twoTopics()
  const ui = { ...DEFAULT_UI, view: 'building' as const, floor: null }
  const html = render(board, NOW, '', ui, { state: 'none', reason: '<timed out>' })
  assert.ok(html.indexOf('data-answer="9"') > 0 && html.indexOf('data-answer="9"') < html.indexOf('data-stage'))
  assert.equal(html.split('data-answer="9"').length, 2)
  assert.ok(html.includes('No live activity: &lt;timed out&gt;'))
})

test('on GitLab, the panel links to the question and sends no answer', () => {
  const board = { ...twoTopics(), forge: { type: 'gitlab' as const, url: 'https://gitlab.com' } }
  const html = render(board, NOW, '', { ...DEFAULT_UI, view: 'list' })
  assert.ok(!html.includes('data-answer') && html.includes('See on GitLab'))
})

test('shows the question as text, and a No-go only after a second press', () => {
  const question = { number: 9, title: 'T', url: '', token: 'a@', body: '**Runs** `rm x`\n<img src=x onerror=y> [a](javascript:z) [b](https://evil.example/)<!-- m -->' }
  const at = (step: 'ask' | 'no-go') => render(twoTopics(), NOW, '', { ...DEFAULT_UI, view: 'list', answering: { number: 9, step, question } })
  const html = at('ask')
  assert.ok(html.includes('<b>Runs</b> <code>rm x</code><br>&lt;img src=x'))
  assert.ok(!html.includes('<img src=x') && !html.includes('href="javascript') && !html.includes('href="https://evil') && !html.includes('&lt;!--'))
  assert.ok(html.includes('data-decide="go"') && !html.includes('data-decide="no-go"'))
  assert.ok(at('no-go').includes('data-decide="no-go"') && !at('no-go').includes('data-decide="go"'))
})

test('an open floor shows its bots, then its topics; a closed one shows nothing', () => {
  const board = twoTopics()
  const scene = buildScene(board, null, NOW)
  const live = { state: 'ok' as const, server: 's', jobs: [], last: { dev: { text: '<b>done</b>', at: NOW } } }
  const open = (floor: string | null) => floorPanel(board, scene, live, NOW, { ...DEFAULT_UI, view: 'building', floor })
  assert.equal(open(null), '')
  const dev = open('dev')
  assert.ok(dev.includes('data-face="dev"') && dev.includes('writes the code of #3') && dev.includes('&lt;b&gt;done') && dev.includes('>Issue #3<'))
  const gate = open('gate')
  assert.ok(gate.includes('data-goto="9"') && !gate.includes('Issue #9'))
})
