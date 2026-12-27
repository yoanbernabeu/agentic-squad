// The panel <-> worker contract, declared once: src/panel.ts and src/worker.ts both read it.
import type { Decision, Question } from './ask'
import type { Board } from './board'
import type { Crew, LiveAnswer } from './live'

/** The GitLab instance the board was read from; absent on GitHub. */
export type Forge = { type: 'gitlab'; url: string }

/** The board, or why there is none: no repo chosen yet, or the forge could not be read. */
export type BoardAnswer =
  | ({ state: 'ok'; forge?: Forge } & Board)
  | { state: 'no-repo' }
  | { state: 'error'; repo: string; message: string; forge?: Forge }

declare module 'orca' {
  interface PluginRequests {
    /** The board of the chosen repo; `force` skips the worker's short cache on GitHub, its last
     *  answer on GitLab. */
    'board.get': { input: { force?: boolean }; output: BoardAnswer }
    /** Chooses the repo to follow (`owner/name`, or the address of a GitLab project) and answers
     *  its board. */
    'repo.set': { input: { repo: string }; output: BoardAnswer }
    /** Brings open issues outside the squad in, with a label: the feedback label for discovery,
     *  or `factory:intake` for the PO. Answers the board read again. */
    'issues.bringIn': { input: { numbers: number[]; to: 'discovery' | 'po' }; output: BoardAnswer }
    /** What the bots do right now, from the squad's Orca server. */
    'live.get': { input: Record<string, never>; output: LiveAnswer }
    /** The question a topic waits on, in full. GitHub only. */
    'topic.question': { input: { number: number }; output: Question }
    /** The owner's answer to the question they read (`token`); answers the board read again. */
    'topic.decide': { input: { number: number; token: string; decision: Decision }; output: BoardAnswer }
    /** Shows a bot of the squad in Orca: the agent at work on `topic`, the chat where it asks the
     *  owner about it (`decision`), or its home. `at` is what was found. */
    'bot.open': { input: { bot: Crew; topic?: number; decision?: boolean }; output: { at: 'agent' | 'decision' | 'home' } }
  }
  interface PluginPanelEvents {
    /** Posted to every open panel when a refresh finds the board changed. */
    'board.changed': BoardAnswer
  }
}
