import { assert, test } from 'orca/testing'
import { buildBoard } from './board'
import { answer, issue, labeled, NOW } from './fixtures'
import { DEFAULT_UI, duration, render } from './view'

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

test('lights a waiting topic where it stopped, and says where to answer', () => {
  const html = render(
    ok([
      issue(1, ['factory:needs-human'], {
        timelineItems: { nodes: [labeled('factory:ready-for-dev', '2026-12-13T09:00:00Z')] }
      })
    ]),
    NOW
  )
  assert.ok(html.includes('One topic waits for you'))
  assert.ok(html.includes('data-jump="1"'), 'named on top, as a jump')
  assert.ok(html.includes('at Dev, '))
  const dev = html.slice(html.indexOf('<h3>Dev</h3>'), html.indexOf('<h3>Review</h3>'))
  assert.ok(dev.includes('id="topic-1"'), 'the sheet stands at its station')
  assert.ok(dev.includes('waits for you'))
  assert.ok(dev.includes('<strong>dev</strong> asks'))
  assert.ok(dev.includes('Answer <strong>dev</strong> in Orca, under Needs you'))
  assert.ok(dev.includes('assets/bots/dev.png'))
  assert.ok(!html.includes('Off the line'))
})

test('keeps a topic it cannot place off the line', () => {
  const html = render(ok([issue(2, ['factory:needs-human'])]), NOW)
  assert.ok(html.includes('Off the line'))
  assert.ok(html.includes('id="topic-2"'))
})

test('lights the robot that works on a topic', () => {
  const html = render(ok([issue(3, ['factory:ready-for-dev', 'factory:in-progress'])]), NOW)
  assert.ok(html.includes('avatar sm lit'))
  assert.ok(html.includes('<strong>dev</strong> is working on it, for 2 h'))
  assert.ok(html.includes('Nothing waits for you'))
})

test('asks for the repo first, and explains a GitHub problem', () => {
  assert.ok(render({ state: 'no-repo' }, NOW).includes('The GitHub repo your squad works on'))
  const html = render({ state: 'error', repo: 'acme/shop', message: 'Run `gh auth login`.' }, NOW)
  assert.ok(html.includes('GitHub cannot be read'))
  assert.ok(html.includes('Run `gh auth login`.'))
})

test('says durations the way people do', () => {
  assert.equal(duration(20_000), 'less than a minute')
  assert.equal(duration(12 * 60_000), '12 min')
  assert.equal(duration(3 * 3600_000), '3 h')
  assert.equal(duration(26 * 3600_000), '1 day')
  assert.equal(duration(-5000), 'less than a minute')
})

const many = (n: number, label = 'factory:ready-for-dev') =>
  Array.from({ length: n }, (_, i) => issue(100 + i, [label]))

test('draws a busy station one line per topic, and a topic opened whole', () => {
  const board = ok(many(5))
  const html = render(board, NOW)
  assert.equal(html.split('<li class="row').length - 1, 5)
  const opened = render(board, NOW, '', { ...DEFAULT_UI, open: [102] })
  assert.equal(opened.split('<li class="row').length - 1, 4)
  assert.ok(opened.includes('data-toggle="102" aria-expanded="true"'))
  const calm = render(ok(many(3)), NOW)
  assert.ok(!calm.includes('<li class="row'), 'three topics stay whole')
})

test('filters and finds topics, and says how many it hides', () => {
  const board = ok([
    issue(1, ['factory:ready-for-dev', 'factory:in-progress'], { title: 'Round the cents' }),
    issue(2, ['factory:ready-for-dev'], { title: 'Export CSV' })
  ])
  const working = render(board, NOW, '', { ...DEFAULT_UI, filter: 'working' })
  assert.ok(working.includes('Round the cents') && !working.includes('Export CSV'))
  assert.ok(working.includes('1 hidden by the filter'))
  const found = render(board, NOW, '', { ...DEFAULT_UI, query: 'csv' })
  assert.ok(found.includes('Export CSV') && !found.includes('Round the cents'))
  const byNumber = render(board, NOW, '', { ...DEFAULT_UI, query: '#1' })
  assert.ok(byNumber.includes('Round the cents') && !byNumber.includes('Export CSV'))
})

test('sums the line up on top, station by station', () => {
  const html = render(
    ok([issue(1, ['factory:needs-human', 'factory:gate']), issue(2, ['factory:ready-for-dev'])]),
    NOW
  )
  assert.ok(html.includes('class="stop calls" data-jump-station="gate"'))
  assert.ok(html.includes('class="stop busy" data-jump-station="dev"'))
  assert.ok(html.includes('class="stop empty" data-jump-station="review"'))
  assert.ok(html.includes('Nothing at Intake, Spec, Tests, Review, Release.'))
})

test('marks a move younger than the last look only', () => {
  const board = ok([issue(1, ['factory:ready-for-dev'])])
  const card = board.stations[4].cards[0]
  card.moved = { from: 'review', at: NOW - 1000 }
  const fresh = render(board, NOW, '', { ...DEFAULT_UI, seenAt: NOW - 5000 })
  assert.ok(fresh.includes('from Review'))
  assert.ok(fresh.includes('1 moved since your last look'))
  const seen = render(board, NOW, '', { ...DEFAULT_UI, seenAt: NOW })
  assert.ok(!seen.includes('from Review'))
})

test('shows the bots with the topics they carry', () => {
  const html = render(
    ok([issue(1, ['factory:ready-for-dev', 'factory:in-progress']), issue(2, ['factory:ready-for-dev'])]),
    NOW,
    '',
    { ...DEFAULT_UI, view: 'bots' }
  )
  assert.ok(html.includes('The bots'))
  assert.ok(html.includes('<strong>dev</strong><span>2 topics · working on #1</span>'))
  assert.ok(html.includes('<strong>release</strong><span>nothing to do</span>'))
  assert.ok(!html.includes('id="line-title"'))
})

test('an answered topic no longer waits for you: it waits for the gatekeeper', () => {
  const html = render(ok([issue(4, ['factory:needs-human', 'factory:gate', 'human:go'])]), NOW)
  assert.ok(html.includes('You said <strong>Go</strong>: the gatekeeper relays it'))
  assert.ok(html.includes('Nothing waits for you'))
  assert.ok(!html.includes('class="sheet"'))
})

test('a topic shipped lately stays at the end of the line', () => {
  const board = {
    ...ok([]),
    shipped: [
      { number: 15, title: 'Pin yq', url: 'https://github.com/acme/shop/issues/15', at: NOW - 600_000, version: 'v0.1.0' },
      { number: 9, title: 'Old', url: 'https://github.com/acme/shop/issues/9', at: NOW - 3 * 24 * 3600_000, version: 'v0.0.9' }
    ]
  }
  const html = render(board, NOW, '', { ...DEFAULT_UI, seenAt: NOW })
  const release = html.slice(html.indexOf('id="station-release"'))
  const out = release.slice(release.indexOf('class="out"'), release.indexOf('</ul>'))
  assert.ok(out.includes('v0.1.0'))
  assert.ok(!out.includes('v0.0.9'), 'older ones only in Shipped')
  assert.ok(!html.includes('Nothing at Intake, Spec, Gate, Tests, Dev, Review, Release'))
  assert.ok(render(board, NOW, '', { ...DEFAULT_UI, seenAt: NOW - 3600_000 }).includes('data-shipped open'), 'opens on news')
})

test('says which issues are outside the squad, and how to bring them in', () => {
  const board = {
    ...ok([]),
    outside: [{ number: 9, title: 'Support Forgejo', url: 'https://github.com/acme/shop/issues/9', at: NOW - 3600_000, author: 'vv7r', labels: ['idea'] }]
  }
  const html = render(board, NOW)
  assert.ok(html.includes('Outside the squad'))
  assert.ok(html.includes('1 issue outside the squad'))
  assert.ok(html.includes('by vv7r, 1 h ago'))
  assert.ok(html.includes('adds <code>support</code>: discovery groups'))
})

test('offers to bring the issues outside the squad in', () => {
  const item = (number: number) => ({ number, title: 'X', url: `https://github.com/acme/shop/issues/${number}`, at: NOW, author: null, labels: [] })
  const html = render({ ...ok([]), outside: [item(9), item(10)] }, NOW)
  assert.ok(html.includes('data-bring="9" data-to="discovery"'))
  assert.ok(html.includes('data-bring="10" data-to="po"'))
  assert.ok(html.includes('data-bring="9,10" data-to="discovery">Send all 2 to discovery'))
})
