// The words of the panel, in the owner's language. English is written in the code and is the key here;
// French is the one translation so far. The panel and the worker speak the language the squad's profile
// gives for the owner (`owner_language`, else `language`), and so does the web page.
// What the forge says (titles, labels, comments) is shown as it is written there.

const FR = {
  // time
  'less than a minute': "moins d'une minute",
  '1 day': '1 jour',
  '{n} days': '{n} jours',
  '{n} min': '{n} min',
  '{n} h': '{n} h',
  now: '0 min',
  '{n}m': '{n} min',
  '{n}h': '{n} h',
  '{n}d': '{n} j',
  // the floors
  Intake: 'Accueil',
  Spec: 'Spec',
  Gate: 'Contrôle',
  Tests: 'Tests',
  Dev: 'Dev',
  Review: 'Revue',
  Release: 'Livraison',
  'Machine room': 'Salle des machines',
  Feedback: 'Retours',
  'The PO writes the brief': 'Le PO écrit le brief',
  'Written, then reviewed': 'Écrite, puis relue',
  'Your policy, applied': 'Ta politique, appliquée',
  'Failing tests, first': "D'abord des tests qui échouent",
  'The code that passes them': 'Le code qui les fait passer',
  'One review, fresh eyes': 'Une relecture, un œil neuf',
  'Merge, tag, notes': 'Fusion, tag, notes',
  '{floor}: quiet': '{floor} : calme',
  '{floor}: {say}': '{floor} : {say}',
  // the signs of the floors
  '#{n} needs you': "#{n} t'attend",
  '{n} need you': "{n} t'attendent",
  '#{n} looks stuck': '#{n} semble bloqué',
  '{n} look stuck': '{n} semblent bloqués',
  'at work': 'au travail',
  '{n} at work': '{n} en cours',
  '{n} queued': '{n} en attente',
  '#{n} is next': '#{n} est le prochain',
  '{n} on hold': '{n} en pause',
  '{n} to sort': '{n} à trier',
  // what the bots do
  'writes the brief': 'écrit le brief',
  'writes the spec': 'écrit la spec',
  'reads the spec': 'relit la spec',
  'applies your policy': 'applique ta politique',
  'writes the tests': 'écrit les tests',
  'writes the code': 'écrit le code',
  'reviews the code': 'relit le code',
  'ships it': 'livre',
  'sorts the feedback': 'trie les retours',
  'looks after the squad': 'veille sur la squad',
  '{does} of #{n}': '{does} (#{n})',
  '{what}, for {time}': '{what}, depuis {time}',
  'reading files': 'lit des fichiers',
  searching: 'cherche',
  'editing a file': 'modifie un fichier',
  'writing a file': 'écrit un fichier',
  'running a command': 'lance une commande',
  'searching the web': 'cherche sur le web',
  'reading a page': 'lit une page',
  'with a helper': 'avec un assistant',
  'waits for your answer': 'attend ta réponse',
  '1 message to sort': '1 message à trier',
  '{n} messages to sort': '{n} messages à trier',
  'on another floor': 'à un autre étage',
  resting: 'au repos',
  'What it last wrote in Orca': "Son dernier message dans Orca",
  // a topic
  new: 'nouveau',
  'new question': 'nouvelle question',
  'you answered': 'tu as répondu',
  'back on the line': 'de retour dans le flux',
  'from {step}': 'vient de {step}',
  'You said {answer}, the gatekeeper relays it': 'Tu as dit {answer}, le gatekeeper transmet',
  '{bot} asks you': '{bot} te demande',
  'The squad asks you': 'La squad te demande',
  '{asks}, rule {rule}': '{asks}, règle {rule}',
  '{bot} is working on it': '{bot} y travaille',
  'next: {bot}': 'ensuite : {bot}',
  'waiting for the next step': "attend l'étape suivante",
  'release check': 'contrôle avant livraison',
  'here for {time}': 'ici depuis {time}',
  'tests fail, as planned': 'les tests échouent, comme prévu',
  'checks fail': 'des contrôles échouent',
  'review round {n}': 'revue, tour {n}',
  'spec round {n}': 'spec, tour {n}',
  'Answer in Orca, under Needs you, or add {go} or {nogo} on the issue.': "Réponds dans Orca, sous « Needs you », ou ajoute {go} ou {nogo} sur l'issue.",
  'Answer {bot} in Orca, under Needs you, or add {go} or {nogo} on the issue.':
    "Réponds à {bot} dans Orca, sous « Needs you », ou ajoute {go} ou {nogo} sur l'issue.",
  'Last step: {step}': 'Dernière étape : {step}',
  'In progress': 'En cours',
  'Needs you': "T'attend",
  'Stuck or failing': 'Bloqué ou en échec',
  Queued: 'En attente',
  'Waits for another topic': 'Attend un autre sujet',
  Shipped: 'Livré',
  'Not in the flow': 'Hors du flux',
  'Without a step': 'Sans étape',
  'Step {i} of {n}: {name}': 'Étape {i} sur {n} : {name}',
  'Waiting for {time}': 'Attend depuis {time}',
  'At this step for {time}': 'À cette étape depuis {time}',
  'needs you': "t'attend",
  'waiting too': 'en attente aussi',
  '{step}, at work': '{step}, en cours',
  'shipped in {version}': 'livré en {version}',
  shipped: 'livré',
  'not on the line': 'hors du flux',
  'another topic': 'un autre sujet',
  after: 'après',
  Now: 'Maintenant',
  'waits for {topics}': 'attend {topics}',
  'At this step': 'À cette étape',
  Changes: 'Changements',
  'Last step': 'Dernière étape',
  '{step}, {time} ago': '{step}, il y a {time}',
  'No topic here now.': 'Aucun sujet ici pour le moment.',
  'A decision is needed on this topic.': 'Une décision est attendue sur ce sujet.',
  // the answer
  'Decide in Orca': 'Décider dans Orca',
  'See on {forge}': 'Voir sur {forge}',
  Answer: 'Répondre',
  Close: 'Fermer',
  'Close {floor}': 'Fermer {floor}',
  'Reading the question…': 'Lecture de la question…',
  'Read it again': 'Relire',
  'The text on GitHub, the one you answer': 'Le texte sur GitHub, celui auquel tu réponds',
  'The text on {forge}': 'Le texte sur {forge}',
  'The question could not be read here. Read it on {forge}.': "La question n'a pas pu être lue ici. Lis-la sur {forge}.",
  'A No-go usually closes the topic and its pull request. The question above says what it does.':
    'Un No-go ferme en général le sujet et sa pull request. La question ci-dessus dit ce que ça fait.',
  'Confirm No-go': 'Confirmer le No-go',
  Back: 'Retour',
  'Sending…': 'Envoi…',
  Go: 'Go',
  'No-go…': 'No-go…',
  'Sent with your GitHub account. To add a condition or ask something, answer the bot in Orca. The question may stay a while under Needs you there: it is answered all the same.':
    'Envoyé avec ton compte GitHub. Pour ajouter une condition ou poser une question, réponds au bot dans Orca. La question peut y rester un moment sous « Needs you » : ta réponse compte quand même.',
  // the buttons to Orca
  'See the question': 'Voir la question',
  '#{n} waits for you': "#{n} t'attend",
  'Go to the agent': "Aller à l'agent",
  'Open in Orca': 'Ouvrir dans Orca',
  'Opening in Orca…': 'Ouverture dans Orca…',
  ' Its chat is the tab "{chat}".': " Sa conversation est l'onglet « {chat} ».",
  'The question of {bot} is open in Orca.': 'La question de {bot} est ouverte dans Orca.',
  'The work of {bot} is open in Orca.': 'Le travail de {bot} est ouvert dans Orca.',
  'This is the page of {bot}: no question there names #{n}.': 'Voici la page de {bot} : aucune question ne parle du #{n}.',
  'This is the page of {bot}: no item there names #{n}.': 'Voici la page de {bot} : aucune fiche ne parle du #{n}.',
  'The page of {bot} is open in Orca.': 'La page de {bot} est ouverte dans Orca.',
  // the issues outside the squad
  'by {author}': 'par {author}',
  opened: 'ouverte',
  '{who}, labelled {labels}': '{who}, avec {labels}',
  'Send to discovery': 'Envoyer à discovery',
  'Send to the PO': 'Envoyer au PO',
  '1 issue no bot picks up': "1 issue qu'aucun bot ne prend",
  '{n} issues no bot picks up': "{n} issues qu'aucun bot ne prend",
  'Discovery triages them (label {support}); the PO takes them as topics ({intake}).':
    'Discovery les trie (label {support}) ; le PO en fait des sujets ({intake}).',
  '{list}, and {n} more': '{list}, et {n} de plus',
  'Send all {n} to discovery': 'Tout envoyer à discovery ({n})',
  'Look at it': 'La voir',
  'Look at them': 'Les voir',
  'Adding the label…': 'Ajout du label…',
  // the page
  'Waiting for you': 'En attente de toi',
  'Nothing waits for you.': "Rien ne t'attend.",
  '{n}, {m} at work': '{n}, dont {m} au travail',
  'Nothing in the flow.': 'Rien dans le flux.',
  'Waiting for another topic': 'En attente d’un autre sujet',
  'Shipped this week': 'Livré cette semaine',
  'Refresh now': 'Actualiser',
  '{updated} Refresh now': '{updated} Actualiser',
  'Follow another repository': 'Suivre un autre repo',
  'GitHub repository or GitLab project address': "Repo GitHub ou adresse d'un projet GitLab",
  Follow: 'Suivre',
  'Like acme/shop, or https://gitlab.com/group/project.': 'Par exemple acme/shop, ou https://gitlab.com/group/project.',
  'Loading…': 'Chargement…',
  'Where each topic of your squad stands, step by step, and what needs your decision. Experimental: it may break with any release.':
    "Où en est chaque sujet de ta squad, étape par étape, et ce qui attend ta décision. Expérimental : ça peut casser à chaque version.",
  'Cannot read GitLab.': 'Impossible de lire GitLab.',
  'Cannot read GitHub.': 'Impossible de lire GitHub.',
  'Updated just now.': "À jour à l'instant.",
  'Updated {time} ago.': 'À jour il y a {time}.',
  '1 new': '1 nouveau',
  '{n} new': '{n} nouveaux',
  '{n} changed since your last look. Press to mark as seen.': 'Sujets qui ont bougé depuis ta dernière visite : {n}. Clique pour les marquer comme vus.',
  '{n} changed since your last look, mark as seen': 'Sujets qui ont bougé depuis ta dernière visite : {n}, marquer comme vus',
  Building: 'Immeuble',
  List: 'Liste',
  Experimental: 'Expérimental',
  "Looking for the squad's server…": 'Recherche du serveur de la squad…',
  'Live from {server}. Press a floor to look inside.': "En direct de {server}. Clique sur un étage pour voir l'intérieur.",
  "Live from the squad's server. Press a floor to look inside.": "En direct du serveur de la squad. Touche un étage pour voir l'intérieur.",
  "the squad's server did not answer": "le serveur de la squad n'a pas répondu",
  'No live activity: {reason}. Showing what {forge} says.': "Pas d'activité en direct : {reason}. Voici ce que dit {forge}.",
  // the worker: status bar, notifications, refusals
  '{bot} asks you, on #{n}': '{bot} te demande, sur #{n}',
  'The squad asks you, on #{n}': 'La squad te demande, sur #{n}',
  '1 waiting for you': "1 sujet t'attend",
  '{n} waiting for you': "{n} sujets t'attendent",
  '{n} on the line': '{n} dans le flux',
  '{repo}: {topics} wait for you. Open Squad board in the right sidebar. Click to refresh.':
    "{repo} : ta réponse est attendue sur {topics}. Ouvre Squad board dans la barre de droite. Clique pour actualiser.",
  '{repo}: nothing waits for you. Click to refresh.': "{repo} : rien ne t'attend. Clique pour actualiser.",
  'Squad board: cannot read': 'Squad board : lecture impossible',
  '#{n} is closed: nothing to answer.': '#{n} est fermé : plus rien à répondre.',
  '#{n} no longer waits for you: it was answered meanwhile.': "#{n} ne t'attend plus : une réponse a été donnée entre-temps.",
  '#{n} was already answered in Orca: the squad is relaying it.': 'Tu as déjà répondu au #{n} dans Orca : la squad transmet.',
  'The question of #{n} was not found in its last comments: answer in Orca or on GitHub.':
    "La question du #{n} n'est pas dans ses derniers commentaires : réponds dans Orca ou sur GitHub.",
  'The question of #{n} changed since you opened it. Read it again before you answer.':
    'La question du #{n} a changé depuis que tu l’as ouverte. Relis-la avant de répondre.',
  'This topic no longer waits for you on this board: read it again.': "Ce sujet ne t'attend plus ici : actualise le board.",
  'Orca did not open {bot}: {why}': "Orca n'a pas ouvert {bot} : {why}"
} as const

export type Word = keyof typeof FR
export type Language = 'en' | 'fr'
let language: Language = 'en'
/** Sets the language of everything drawn or said from here on. */
export const speak = (to: Language | undefined) => void (language = to ?? 'en')

/** French puts a space before these marks: never a line break there. */
export const unbroken = (text: string) => text.replace(/ (?=[:;?!»])|(?<=«) /g, '\u00a0')

/** A text in the owner's language, its `{names}` filled in. Nothing is escaped here: the caller does. */
export function t(text: Word, values: Record<string, string | number> = {}): string {
  const said: string = language === 'fr' ? unbroken(FR[text] ?? text) : text
  return said.replace(/\{(\w+)\}/g, (all, name: string) => (name in values ? String(values[name]) : all))
}

/** The owner's language, from the squad's profile: `owner_language`, or `language` when it is empty. */
export function languageOf(profile: string): Language {
  const read = (key: string) => profile.match(new RegExp(`^${key}:[ \\t]*["']?([^"'#\\n]*)`, 'm'))?.[1].trim()
  return /^(fr$|fr[-_]|fran[cç]ais|french)/i.test(read('owner_language') || read('language') || '') ? 'fr' : 'en'
}

/** For the tests: each text and its translation. */
export const PAIRS = Object.entries(FR)
