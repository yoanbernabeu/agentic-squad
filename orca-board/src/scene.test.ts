import { assert, test } from 'orca/testing'
import { buildBoard } from './board'
import { answer, issue, NOW } from './fixtures'
import type { LiveAnswer, LiveJob } from './live'
import { buildScene, GATE_FLOOR, HOME } from './scene'

const MIN = 60_000
const board = (...topics: ReturnType<typeof issue>[]) => buildBoard('acme/shop', answer(topics), NOW)
const live = (...jobs: LiveJob[]): LiveAnswer => ({ state: 'ok', server: 'box', jobs, last: {} })
const job = (bot: LiveJob['bot'], topic: number | null): LiveJob => ({ bot, topic, since: NOW - 6 * MIN, tool: null, at: { path: '', chat: null } })
const says = (s: ReturnType<typeof buildScene>, id: string) => [...s.floors, s.roof].find((f) => f.id === id)?.say

test('shows what the forge says alone', () => {
  const s = buildScene(board(issue(1, ['factory:intake', 'factory:in-progress']), issue(2, ['factory:intake'])), null, NOW)
  assert.equal(says(s, 'intake'), '#1, 1 queued')
  assert.equal(says(s, 'machines'), '')
  assert.deepEqual(s.place, { 1: 0, 2: 0 })
})

test('gives the real number of topics at work, and of those queued', () => {
  const lock = ['factory:ready-for-dev', 'factory:in-progress']
  const s = buildScene(board(issue(1, lock), issue(2, lock), issue(3, ['factory:ready-for-dev'])), live(job('dev', 1), job('dev', 2)), NOW)
  assert.equal(says(s, 'dev'), '2 at work, 1 queued')
})

test('dates a job from the server, and sees one the forge does not show yet', () => {
  const b = board(issue(1, ['factory:ready-for-dev']))
  assert.equal(says(buildScene(b, live(job('dev', 1)), NOW), 'dev'), '#1, 6m')
  assert.equal(says(buildScene(b, live(job('discovery', null)), NOW), 'roof'), 'at work, 6m')
})

test('a run that ends does not hold a topic that moved on', () => {
  const s = buildScene(board(issue(1, ['factory:in-review'])), live(job('dev', 1)), NOW)
  assert.equal(says(s, 'dev'), '')
  assert.equal(says(s, 'review'), '#1 is next')
})

test('puts what waits for the owner first, and the gatekeeper there', () => {
  const b = board(issue(1, ['factory:needs-human', 'factory:gate']))
  const s = buildScene(b, live(job('gatekeeper', 1)), NOW)
  const f = s.floors[s.gatekeeper]
  assert.deepEqual([f.say, f.tone, f.jobs.length], ['#1 needs you', 'ask', 0])
  assert.equal(HOME.gatekeeper, GATE_FLOOR)
})
