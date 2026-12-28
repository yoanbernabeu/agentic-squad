import { assert, test } from 'orca/testing'
import { buildBoard } from './board'
import { answer, issue, NOW } from './fixtures'
import { buildScene } from './scene'
import { DEFAULT_UI, floorPanel, prose, render } from './view'
import { languageOf, PAIRS, speak, t } from './words'

const profile = (text: string) => ({ profile: { text } })

test("takes the owner's language from the profile", () => {
  assert.equal(languageOf('language: English\nowner_language: French\n'), 'fr')
  assert.equal(languageOf('language: Français # ours\nowner_language: ""   # optional\n'), 'fr')
  assert.equal(languageOf('language: French\nowner_language: English\n'), 'en')
  assert.equal(languageOf('language: German\n'), 'en')
  assert.equal(languageOf(''), 'en')
  assert.equal(buildBoard('acme/shop', answer([], profile('owner_language: French\n')), NOW).language, 'fr')
  assert.ok(!('language' in buildBoard('acme/shop', answer([]), NOW)))
})

test('each translation keeps the names to fill in', () => {
  const names = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort().join()
  for (const [en, fr] of PAIRS) assert.equal(names(fr), names(en), en)
})

test("draws the panel in French, with the bot's own question", () => {
  const board = {
    state: 'ok' as const,
    ...buildBoard('acme/shop', answer([
      issue(9, ['factory:needs-human', 'factory:gate'], { comments: { nodes: [{ body: '**Question:** Ship it?', createdAt: '2026-12-13T10:00:00Z' }] } }),
      issue(10, ['factory:ready-for-dev', 'factory:in-progress'])
    ]), NOW)
  }
  const live = { state: 'ok' as const, server: 'far', jobs: [], last: {}, asks: { 9: 'On livre ?' } }
  const question = { number: 9, title: 'T', url: '', body: '**Question:** Ship it?', token: 'a@', orca: '**Risque :** aucun.' }
  const ui = { ...DEFAULT_UI, view: 'building' as const, floor: 'dev' }
  speak('fr')
  try {
    const html = render(board, NOW, '', ui, live)
    for (const text of ['On livre ?', 'Répondre', 'Décider dans Orca', 'Immeuble', 'En attente de toi', 'En direct de far']) assert.ok(html.includes(text), text)
    assert.ok(!html.includes('Ship it?'))
    const room = floorPanel(board, buildScene(board, live, NOW), live, NOW, ui)
    assert.ok(room.includes('écrit le code (#10)') && room.includes('Ouvrir dans Orca') && room.includes('Le code qui les fait passer'))
    const sheet = render(board, NOW, '', { ...ui, answering: { number: 9, step: 'ask', question } }, live)
    assert.ok(sheet.indexOf('<b>Risque :</b>') < sheet.indexOf('<details class="on-forge">') && sheet.includes('Ship it?'))
  } finally {
    speak('en')
  }
  assert.equal(t('Answer'), 'Answer')
})

test('shows blocks of commands as they are', () => {
  assert.equal(prose('Run:\n\n```sh\ngit push **x** <b>\n```\n\nThen `go`.'), 'Run:<pre>git push **x** &lt;b&gt;</pre>Then <code>go</code>.')
  assert.equal(prose('```\nnever closed'), '```<br>never closed')
})
