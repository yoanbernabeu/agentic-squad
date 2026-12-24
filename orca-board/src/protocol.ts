// The panel <-> worker contract, declared once: src/panel.ts and src/worker.ts both read it.
import type { Board } from './board'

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
  }
  interface PluginPanelEvents {
    /** Posted to every open panel when a refresh finds the board changed. */
    'board.changed': BoardAnswer
  }
}
