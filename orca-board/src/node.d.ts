// The few Node.js APIs the worker uses, typed here so `tsc` needs no @types/node install.
declare module 'node:child_process' {
  export function execFile(
    file: string,
    args: readonly string[],
    options: { timeout?: number; maxBuffer?: number },
    callback: (error: Error | null, stdout: string, stderr: string) => void
  ): unknown
}
declare module 'node:fs' {
  export function existsSync(path: string): boolean
}
declare module 'node:os' {
  export function homedir(): string
}
declare const process: { env: Record<string, string | undefined> }
