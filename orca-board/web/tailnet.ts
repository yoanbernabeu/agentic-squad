// Who may read the web board: Tailscale addresses only. Kept apart so the tests can import it.

/** 100.64.0.0/10 (IPv4) and fd7a:115c:a1e0::/48 (IPv6). Anything else is refused, whatever
 *  interface it came in on. Tailscale itself drops 100.64.0.0/10 sources that do not come from
 *  tailscale0. */
export function fromTailnet(address: string | undefined): boolean {
  const a = (address ?? '').replace(/^::ffff:/, '')
  const m = /^100\.(\d+)\.\d+\.\d+$/.exec(a)
  if (m) return Number(m[1]) >= 64 && Number(m[1]) <= 127
  return a.toLowerCase().startsWith('fd7a:115c:a1e0:')
}
