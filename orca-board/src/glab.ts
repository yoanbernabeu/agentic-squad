// Runs GitLab's CLI, `glab`, signed in on this machine: the twin of `deps.gh` in src/worker.ts.
import { execFile } from 'node:child_process'
import { existsSync } from 'node:fs'

const PLACES = ['/opt/homebrew/bin/glab', '/usr/local/bin/glab', '/usr/bin/glab']

/** glab's message on one line, without the `ERROR` title it puts above some. */
const oneLine = (text: string) =>
  text
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l && l !== 'ERROR')
    .join(' ')

/** Runs `glab` and answers its stdout; `sys` is swapped out by the tests. */
export function glab(args: string[], sys = { existsSync, execFile }): Promise<string> {
  const bin = PLACES.find((p) => sys.existsSync(p)) ?? 'glab'
  return new Promise((resolve, reject) => {
    sys.execFile(
      bin,
      args,
      { timeout: 20_000, maxBuffer: 8 * 1024 * 1024 },
      (error: Error | null, stdout: string, stderr: string) => {
        if (error) reject(new Error(oneLine(stderr) || oneLine(error.message)))
        else resolve(stdout)
      }
    )
  })
}
