import { assert, test } from 'orca/testing'
import { dependsOn, buildBoard, trackMoves } from './board'
import { answer, issue, labeled, NOW } from './fixtures'

const where = (board: ReturnType<typeof buildBoard>) =>
  Object.fromEntries(board.stations.map((s) => [s.id, s.cards.map((c) => c.number)]))

test('puts each topic at its station, the bot whose turn it is on it', () => {
  const board = buildBoard(
    'acme/shop',
    answer([
      issue(1, ['factory:intake']),
      issue(2, ['factory:spec-review', 'factory:in-progress']),
      issue(3, ['factory:ready-for-dev']),
      issue(7, ['factory:spec-changes'])
    ]),
    NOW
  )
  assert.deepEqual(where(board), {
    intake: [1],
    spec: [2, 7],
    gate: [],
    tests: [],
    dev: [3],
    review: [],
    release: []
  })
  const spec = board.stations[1].cards
  assert.equal(spec[0].bot, 'spec-review')
  assert.equal(spec[0].working, true)
  assert.equal(spec[1].bot, 'spec')
  assert.equal(board.stations[0].cards[0].bot, 'po')
  assert.deepEqual(board.waiting, [])
})

test('a waiting topic shows the bot that asked, its question and its rule', () => {
  const board = buildBoard(
    'acme/shop',
    answer([
      issue(9, ['factory:needs-human'], {
        timelineItems: {
          nodes: [
            labeled('factory:intake', '2026-12-13T09:00:00Z'),
            labeled('factory:needs-human', '2026-12-13T09:30:00Z')
          ]
        },
        comments: {
          nodes: [
            {
              body: "### 🛡️ Besoin d'un humain\n**Règle :** go-no-go-produit  ·  **Question :** est-ce qu'on corrige maintenant ?\n**Contexte :** 4 tickets.",
              createdAt: '2026-12-13T09:30:00Z'
            }
          ]
        }
      }),
      issue(10, ['factory:needs-human', 'human:go'], {
        timelineItems: {
          nodes: [
            labeled('factory:gate', '2026-12-13T08:00:00Z'),
            labeled('factory:needs-human', '2026-12-13T08:05:00Z')
          ]
        },
        comments: {
          nodes: [
            {
              body: '### 🛡️ Needs a human\n**Rule:** user-data, security  ·  **Question:** Do you approve the spec?\n**Context:** ...',
              createdAt: '2026-12-13T08:00:00Z'
            }
          ]
        }
      })
    ]),
    NOW
  )
  // #10 was answered (human:go): it no longer waits for the owner, only for the gatekeeper.
  assert.deepEqual(board.waiting.map((c) => c.number), [9])
  const answered = board.stations[2].cards[0]
  assert.equal(answered.number, 10)
  assert.equal(answered.needsYou, false)
  assert.equal(answered.bot, 'gatekeeper')
  assert.equal(answered.question, 'Do you approve the spec?')
  assert.equal(answered.rule, 'user-data, security')
  assert.equal(answered.decided, 'go')
  assert.equal(board.stations[2].waiting, 0)
  const [second] = board.waiting
  assert.equal(second.bot, 'po')
  assert.equal(second.question, "est-ce qu'on corrige maintenant ?")
  assert.equal(second.rule, 'go-no-go-produit')
  assert.equal(second.since, Date.parse('2026-12-13T09:30:00Z'))
})

test('a waiting topic stays at the station where it stopped, first there', () => {
  const board = buildBoard(
    'acme/shop',
    answer([
      issue(3, ['factory:ready-for-dev'], { updatedAt: '2026-12-13T07:00:00Z' }),
      issue(4, ['factory:needs-human'], {
        timelineItems: {
          nodes: [
            labeled('factory:ready-for-dev', '2026-12-13T09:00:00Z'),
            labeled('factory:needs-human', '2026-12-13T10:00:00Z')
          ]
        }
      }),
      issue(5, ['factory:needs-human', 'factory:gate'])
    ]),
    NOW
  )
  assert.deepEqual(where(board), {
    intake: [],
    spec: [],
    gate: [5],
    tests: [],
    dev: [4, 3],
    review: [],
    release: []
  })
  const dev = board.stations[4]
  assert.equal(dev.waiting, 1)
  assert.equal(dev.cards[0].needsYou, true)
  assert.equal(dev.cards[0].bot, 'dev')
  assert.equal(dev.cards[1].needsYou, false)
  assert.deepEqual(
    board.waiting.map((c) => [c.number, c.stationOf]),
    [[4, 'dev'], [5, 'gate']]
  )
})


test('does not guess who asked when the history does not say', () => {
  const board = buildBoard('acme/shop', answer([issue(11, ['factory:needs-human'])]), NOW)
  assert.equal(board.waiting[0].bot, null)
  assert.equal(board.waiting[0].question, null)
  assert.equal(board.waiting[0].stationOf, null, 'off the line')
})

test('reads the PR, its checks, the rounds and the last bot step', () => {
  const board = buildBoard(
    'acme/shop',
    answer([
      issue(5, ['factory:in-review'], {
        timelineItems: {
          nodes: [
            labeled('factory:ready-for-dev', '2026-12-13T08:00:00Z'),
            labeled('factory:in-review', '2026-12-13T09:00:00Z'),
            labeled('factory:ready-for-dev', '2026-12-13T10:00:00Z'),
            labeled('factory:in-review', '2026-12-13T11:00:00Z')
          ]
        },
        comments: {
          nodes: [
            { body: '### 🛠️ dev — Fixes made\nDone.', createdAt: '2026-12-13T10:50:00Z' },
            { body: 'A comment by a person.', createdAt: '2026-12-13T10:55:00Z' }
          ]
        },
        closedByPullRequestsReferences: {
          nodes: [
            {
              number: 6,
              url: 'https://github.com/acme/shop/pull/6',
              state: 'OPEN',
              isDraft: false,
              additions: 120,
              deletions: 4,
              statusCheckRollup: { state: 'FAILURE' }
            }
          ]
        }
      })
    ]),
    NOW
  )
  const card = board.stations[5].cards[0]
  assert.equal(card.since, Date.parse('2026-12-13T11:00:00Z'))
  assert.equal(card.reviewRounds, 1)
  assert.deepEqual(card.pr, {
    number: 6,
    url: 'https://github.com/acme/shop/pull/6',
    state: 'open',
    checks: 'fail',
    additions: 120,
    deletions: 4
  })
  assert.equal(card.lastStep?.text, '🛠️ dev — Fixes made')
})

test('counts untriaged feedback with the profile label, and what shipped this week', () => {
  const board = buildBoard(
    'acme/shop',
    answer([], {
      profile: { text: 'repo: acme/shop\nsupport_label: "feedback"\n' },
      inbox: {
        nodes: [
          { labels: { nodes: [{ name: 'feedback' }] } },
          { labels: { nodes: [{ name: 'feedback' }, { name: 'feedback:triaged' }] } }
        ]
      },
      shipped: {
        nodes: [
          {
            number: 4,
            title: 'Round the cents',
            url: 'https://github.com/acme/shop/issues/4',
            closedAt: '2026-12-12T12:00:00Z',
            comments: { nodes: [{ body: '### 🚀 release — Shipped in v1.2.0\nDone.' }] }
          },
          {
            number: 2,
            title: 'Old one',
            url: 'https://github.com/acme/shop/issues/2',
            closedAt: '2026-11-01T12:00:00Z',
            comments: { nodes: [] }
          }
        ]
      }
    }),
    NOW
  )
  assert.equal(board.supportLabel, 'feedback')
  assert.equal(board.inbox, 1)
  assert.deepEqual(
    board.shipped.map((s) => [s.number, s.version]),
    [[4, 'v1.2.0']]
  )
})

test('says so when the repo cannot be seen', () => {
  assert.throws(() => buildBoard('acme/nope', { data: { repository: null } }, NOW), /Repo not found/)
})

test('flags what looks wrong, and puts it first after what waits for you', () => {
  const board = buildBoard(
    'acme/shop',
    answer([
      issue(20, ['factory:ready-for-dev'], { updatedAt: '2026-12-13T11:00:00Z' }),
      issue(21, ['factory:ready-for-dev', 'factory:in-progress'], { updatedAt: '2026-12-13T10:00:00Z' }),
      issue(22, ['factory:ready-for-dev'], { updatedAt: '2026-12-11T10:00:00Z' }),
      issue(23, ['factory:ready-for-dev'], {
        updatedAt: '2026-12-13T11:30:00Z',
        closedByPullRequestsReferences: {
          nodes: [
            {
              number: 30,
              url: 'https://github.com/acme/shop/pull/30',
              state: 'OPEN',
              isDraft: true,
              additions: 1,
              deletions: 0,
              statusCheckRollup: { state: 'FAILURE' }
            }
          ]
        }
      })
    ]),
    NOW
  )
  const dev = board.stations[4].cards
  assert.deepEqual(dev.map((c) => c.number), [22, 21, 20, 23])
  assert.deepEqual(dev[0].flags, ['stuck'])
  assert.deepEqual(dev[1].flags, [])
  assert.deepEqual(dev[3].flags, [], 'failing checks at Dev are the red phase, not a fault')
})

const failing = (n: number) => ({
  closedByPullRequestsReferences: {
    nodes: [
      {
        number: n + 100,
        url: `https://github.com/acme/shop/pull/${n + 100}`,
        state: 'OPEN' as const,
        isDraft: false,
        additions: 1,
        deletions: 0,
        statusCheckRollup: { state: 'FAILURE' }
      }
    ]
  }
})

test('flags failing checks only past the red phase: not at Tests or Dev, at Review yes', () => {
  const board = buildBoard(
    'acme/shop',
    answer([
      issue(24, ['factory:ready-for-tests'], failing(24)),
      issue(25, ['factory:ready-for-dev'], failing(25)),
      issue(26, ['factory:in-review'], failing(26))
    ]),
    NOW
  )
  const at = (id: string) => board.stations.find((s) => s.id === id)!.cards[0]
  assert.deepEqual(at('tests').flags, [])
  assert.deepEqual(at('dev').flags, [])
  assert.deepEqual(at('review').flags, ['checks'])
})

test('marks what moved since the last read, and what newly waits for the owner', () => {
  const first = buildBoard('acme/shop', answer([issue(1, ['factory:intake']), issue(2, ['factory:ready-for-dev'])]), NOW)
  const one = trackMoves(first, null, {}, NOW)
  assert.equal(first.stations[0].cards[0].moved, null, 'the first read marks nothing')
  assert.deepEqual(one.newlyWaiting, [])

  const later = NOW + 60_000
  const second = buildBoard(
    'acme/shop',
    answer([
      issue(1, ['factory:ready-for-spec']),
      issue(2, ['factory:needs-human', 'factory:ready-for-dev']),
      issue(3, ['factory:intake'])
    ]),
    later
  )
  const two = trackMoves(second, one.positions, one.moves, later)
  const card = (n: number) => second.stations.flatMap((s) => s.cards).find((c) => c.number === n)
  assert.deepEqual(card(1)?.moved, { from: 'intake', at: later })
  assert.deepEqual(card(3)?.moved, { from: 'new', at: later })
  assert.deepEqual(card(2)?.moved, { from: 'asked', at: later }, 'it stayed at dev: a new question')
  assert.deepEqual(two.newlyWaiting.map((c) => c.number), [2])
  assert.deepEqual(second.waiting[0].moved, { from: 'asked', at: later })

  // The answer relayed: back to dev, from you. The mark of #1 stays.
  const third = buildBoard(
    'acme/shop',
    answer([issue(1, ['factory:ready-for-spec']), issue(2, ['factory:ready-for-dev']), issue(3, ['factory:intake'])]),
    later + 60_000
  )
  const three = trackMoves(third, two.positions, two.moves, later + 60_000)
  const c3 = (n: number) => third.stations.flatMap((s) => s.cards).find((c) => c.number === n)
  assert.equal(c3(2)?.moved?.from, 'you')
  assert.equal(c3(1)?.moved?.at, later)
  assert.deepEqual(three.newlyWaiting, [])

  // A day later, the marks are gone.
  const old = trackMoves(third, three.positions, three.moves, later + 25 * 3600_000)
  assert.deepEqual(old.moves, {})
})

test('the check before release stays past review: the line never goes back', () => {
  const board = buildBoard(
    'acme/shop',
    answer([
      // First gate, after the spec review: at Gate.
      issue(1, ['factory:gate'], {
        timelineItems: { nodes: [labeled('factory:spec-review', '2026-12-13T08:00:00Z'), labeled('factory:gate', '2026-12-13T09:00:00Z')] }
      }),
      // Second gate, after the review: it stays at Review.
      issue(2, ['factory:gate'], {
        timelineItems: {
          nodes: [
            labeled('factory:gate', '2026-12-13T06:00:00Z'),
            labeled('factory:ready-for-dev', '2026-12-13T07:00:00Z'),
            labeled('factory:in-review', '2026-12-13T08:00:00Z'),
            labeled('factory:gate', '2026-12-13T10:00:00Z')
          ]
        }
      }),
      // Stopped for the owner at that second gate: at Review too, asked by the gatekeeper.
      issue(3, ['factory:needs-human'], {
        timelineItems: {
          nodes: [
            labeled('factory:in-review', '2026-12-13T08:00:00Z'),
            labeled('factory:gate', '2026-12-13T10:00:00Z'),
            labeled('factory:needs-human', '2026-12-13T10:05:00Z')
          ]
        }
      })
    ]),
    NOW
  )
  assert.deepEqual(where(board), { intake: [], spec: [], gate: [1], tests: [], dev: [], review: [3, 2], release: [] })
  const [three, two] = board.stations[5].cards
  assert.equal(two.bot, 'gatekeeper')
  assert.equal(two.gateCheck, true)
  assert.equal(two.since, Date.parse('2026-12-13T10:00:00Z'))
  assert.equal(three.bot, 'gatekeeper')
  assert.equal(three.gateCheck, true)
  assert.deepEqual(board.waiting.map((c) => [c.number, c.stationOf]), [[3, 'review']])
  assert.equal(board.stations[2].cards[0].gateCheck, false)
})

test('a topic closed by its merge stays at Release until the release bot is done', () => {
  const board = buildBoard(
    'acme/shop',
    answer([], {
      releasing: {
        nodes: [
          issue(15, ['factory:in-progress', 'human:go'], { updatedAt: '2026-12-13T11:50:00Z' }),
          issue(16, ['factory:in-progress', 'factory:released'], { updatedAt: '2026-12-13T11:50:00Z' }),
          issue(17, ['factory:in-progress'], { updatedAt: '2026-12-10T11:50:00Z' })
        ]
      }
    }),
    NOW
  )
  assert.deepEqual(where(board).release, [15], 'released or forgotten ones are left out')
  const c = board.stations[6].cards[0]
  assert.equal(c.bot, 'release')
  assert.equal(c.working, true)
})

test('lists the open issues no bot will pick up', () => {
  const open = (number: number, labels: string[]) => ({
    number,
    title: `Issue ${number}`,
    url: `https://github.com/acme/shop/issues/${number}`,
    createdAt: '2026-12-12T10:00:00Z',
    author: { login: 'someone' },
    labels: { nodes: labels.map((name) => ({ name })) }
  })
  const board = buildBoard(
    'acme/shop',
    answer([], {
      everything: {
        nodes: [open(1, ['bug']), open(2, ['factory:intake']), open(3, ['support']), open(4, ['support:triaged']), open(5, [])]
      }
    }),
    NOW
  )
  assert.deepEqual(board.outside.map((i) => [i.number, i.author, i.labels]), [
    [1, 'someone', ['bug']],
    [5, 'someone', []]
  ])
})

test('reads the topics a blocked topic waits for from its Depends on lines', () => {
  assert.deepEqual(dependsOn(['Some text\n\nDepends on #33']), [33])
  assert.deepEqual(dependsOn(['- depends on: #12, #14 and #15.']), [12, 14, 15])
  assert.deepEqual(dependsOn(['Depends on #33 (the helper) and #34']), [33])
  assert.deepEqual(dependsOn(['This depends on #33', '    Depends on #9', '> Depends on #8', 'Depends on #0']), [])
  assert.deepEqual(dependsOn(['Depends on #45', 'Depends on #45 and #46']), [45, 46])
})

test('a blocked topic waits for its dependencies at its station, last, never stuck', () => {
  const board = buildBoard(
    'acme/shop',
    answer([
      issue(46, ['factory:intake', 'factory:blocked'], {
        body: 'The problem\n\nDepends on #45',
        timelineItems: { nodes: [labeled('factory:intake', '2026-12-01T09:00:00Z')] }
      }),
      issue(48, ['factory:intake'], { updatedAt: '2026-12-13T11:00:00Z' })
    ]),
    NOW
  )
  const intake = board.stations.find((s) => s.id === 'intake')!
  assert.deepEqual(intake.cards.map((c) => c.number), [48, 46])
  const blocked = intake.cards[1]
  assert.deepEqual(blocked.waitsFor, [45])
  assert.deepEqual(blocked.flags, [], 'weeks of waiting for another topic is not stuck')
  assert.equal(intake.cards[0].waitsFor, null)
})
