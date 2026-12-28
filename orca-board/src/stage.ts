// Draws the building in pixels, on a canvas: a robot per bot at its desk, a folder per topic, and
// what moves between two answers (a folder in the lift, the truck when a version ships). It only
// shows a Scene (src/scene.ts) and says which floor was pressed; every text is in real buttons over
// the drawing. An open floor splits the building in two: its details (`drawer`) stand in the gap. It draws from
// `requestAnimationFrame` only, so it stops with the page: Orca closes a hidden panel, a browser stops
// the frames of a hidden page, and nothing is drawn off screen.
import type { Crew } from './live'
import { t } from './words'
import { GATE_FLOOR, HOME, MACHINES, type Floor, type Scene } from './scene'

/** The building, the truck beside it: the least the drawing needs. A wider panel shows more city. */
const MIN_W = 190
/** The middle of the building, in its own pixels. */
const MID = 82
const H = 318
const TOP = 46
const FH = 34
const SHAFT = 16
const FLOORS = 8
const DESK = 80
const FRAME_MS = 80
const feet = (f: number) => (f < 0 ? TOP - 5 : TOP + FH * f + FH - 3)

/** Colours and hats follow the portraits of the bots (assets/bots). */
const LOOK: Record<Crew, { x: number; c: string; d: string }> = {
  discovery: { x: 104, c: '#7f8f6a', d: '#55624a' },
  po: { x: 74, c: '#a5672f', d: '#6b3f1c' },
  spec: { x: 62, c: '#a9a596', d: '#6f6c62' },
  'spec-review': { x: 126, c: '#6e3f2c', d: '#45251a' },
  gatekeeper: { x: 74, c: '#55576a', d: '#33354a' },
  tests: { x: 74, c: '#cf8b38', d: '#8a5720' },
  dev: { x: 74, c: '#c79255', d: '#875c30' },
  review: { x: 74, c: '#b9793a', d: '#77736a' },
  release: { x: 74, c: '#77706a', d: '#4a4542' },
  foreman: { x: 74, c: '#6d86a3', d: '#435870' }
}

type Mode = 'sleep' | 'idle' | 'work' | 'ask' | 'bad' | 'joy' | 'walk'
type Actor = { k: Crew; x: number; y: number; floor: number; mode: Mode; ph: number }
type Folder = { topic: number; x: number; y: number; red: boolean }
type Trip = { topic: number; from: number; to: number }
type Speck = { x: number; y: number; vx: number; vy: number; c: string }

const modeIn = (f: Floor, k: Crew): Mode => {
  if (f.asks.some((a) => a.bot === k)) return 'ask'
  if (f.jobs.some((j) => j.bot === k)) return 'work'
  return 'sleep'
}

export class Stage {
  readonly root: HTMLElement
  /** Where the details of the open floor go: src/view.ts writes them. */
  readonly drawer: HTMLElement
  private g: CanvasRenderingContext2D
  /** The whole drawing, off screen; `parts` show it above and below the open floor. */
  private world: HTMLCanvasElement
  private parts: { box: HTMLElement; view: HTMLCanvasElement }[] = []
  /** One row of the drawing, stretched behind the details. */
  private gap: HTMLCanvasElement
  private W = MIN_W
  private scale = 2
  /** Where the building starts. */
  private ox = 0
  private opened: string | null = null
  private buttons: HTMLButtonElement[] = []
  private scene: Scene | null = null
  private actors: Record<Crew, Actor>
  private trips: Trip[] = []
  private moving: Folder | null = null
  private script: Iterator<void> | null = null
  private cab = feet(0)
  private truck = 163
  private specks: Speck[] = []
  private party = 0
  private t = 0
  private at = 0
  /** The canvases must take their new size, and be drawn again, at the next frame. */
  private resized = false
  private still: boolean

  constructor(private doc: Document, onFloor: (id: string) => void) {
    const win = doc.defaultView as Window
    this.still = win.matchMedia('(prefers-reduced-motion: reduce)').matches
    this.root = doc.createElement('div')
    this.root.className = 'stage'
    const canvas = () => {
      const c = doc.createElement('canvas')
      c.setAttribute('aria-hidden', 'true')
      return c
    }
    this.world = canvas()
    this.g = this.world.getContext('2d') as CanvasRenderingContext2D
    for (let i = 0; i < 2; i++) {
      const box = doc.createElement('div')
      box.className = 'part'
      const view = canvas()
      box.append(view)
      this.parts.push({ box, view })
    }
    const split = doc.createElement('div')
    split.className = 'split'
    this.gap = canvas()
    this.gap.className = 'gap'
    this.drawer = doc.createElement('div')
    this.drawer.className = 'drawer'
    split.append(this.gap, this.drawer)
    this.root.append(this.parts[0].box, split, this.parts[1].box)
    new ResizeObserver(() => this.layout()).observe(this.root)
    for (let f = -1; f < FLOORS; f++) {
      const b = doc.createElement('button')
      b.type = 'button'
      b.className = 'floor'
      for (const c of ['floor-name', 'floor-say']) {
        const s = doc.createElement('span')
        s.className = c
        b.append(s)
      }
      b.addEventListener('click', () => onFloor(this.floorAt(f)?.id ?? ''))
      this.buttons.push(b)
      this.parts[0].box.append(b)
    }
    this.actors = Object.fromEntries(
      (Object.keys(LOOK) as Crew[]).map((k, i) => [k, { k, x: LOOK[k].x, y: feet(HOME[k]), floor: HOME[k], mode: 'sleep', ph: i * 13 }])
    ) as Record<Crew, Actor>
    const loop = (now: number) => {
      const due = now - this.at >= FRAME_MS
      if (due) {
        this.at = now
        this.tick()
      }
      if ((due || this.resized) && this.root.isConnected) this.draw()
      if (due) this.faces()
      win.requestAnimationFrame(loop)
    }
    win.requestAnimationFrame(loop)
  }

  private floorAt(f: number): Floor | undefined {
    return f < 0 ? this.scene?.roof : this.scene?.floors[f]
  }

  /** Where the drawing is cut: under the open floor, or nowhere. */
  private cut(): number {
    if (!this.scene || this.opened === null) return H
    if (this.opened === this.scene.roof.id) return TOP - 5
    const f = this.scene.floors.findIndex((x) => x.id === this.opened)
    return f < 0 || f === FLOORS - 1 ? H : TOP + FH * (f + 1)
  }

  /** Sizes the parts to the page, and puts each floor's button in its place. Setting the size of a
   *  canvas wipes it: `resize` does it just before the next drawing. */
  private layout(): void {
    const width = this.root.clientWidth
    if (!width) return
    this.scale = width >= 475 ? 2.5 : width >= 380 ? 2 : width / MIN_W
    this.W = Math.ceil(width / this.scale)
    this.ox = Math.max(0, Math.min(Math.round(this.W / 2) - MID, this.W - MIN_W))
    const cut = this.cut()
    this.parts.forEach(({ box, view }, i) => {
      const h = i === 0 ? cut : H - cut
      box.hidden = h === 0
      view.style.width = `${this.W * this.scale}px`
      view.style.height = `${h * this.scale}px`
    })
    const active = this.buttons.find((b) => b === b.ownerDocument.activeElement)
    this.buttons.forEach((b, i) => {
      const f = i - 1
      const y = f < 0 ? 3 : TOP + FH * f
      const low = y >= cut
      const box = this.parts[low ? 1 : 0].box
      if (b.parentElement !== box) box.append(b)
      b.style.top = `${(low ? y - cut : y) * this.scale}px`
      b.style.height = `${(f < 0 ? TOP - 8 : FH - 3) * this.scale}px`
      b.style.left = `${(this.ox + 26) * this.scale}px`
      b.style.width = `${130 * this.scale}px`
    })
    // Tab goes through the floors from the top, in whichever part they are.
    active?.focus({ preventScroll: true })
    this.resized = true
  }

  private resize(): void {
    this.resized = false
    this.world.width = this.gap.width = this.W
    this.world.height = H
    this.gap.height = 1
    const cut = this.cut()
    this.parts.forEach(({ view }, i) => {
      view.width = this.W
      view.height = Math.max(1, i === 0 ? cut : H - cut)
    })
  }

  /** Shows a scene; what changed place since the last one travels there. `selected`: the open floor. */
  show(scene: Scene, selected: string | null): void {
    const before = this.scene
    this.scene = scene
    this.buttons.forEach((b, i) => {
      const f = this.floorAt(i - 1) as Floor
      b.children[0].textContent = f.title
      b.children[1].textContent = f.say
      b.children[1].className = `floor-say ${f.tone}`
      b.setAttribute('aria-expanded', String(f.id === selected))
      b.setAttribute('aria-label', f.say ? t('{floor}: {say}', { floor: f.title, say: f.say }) : t('{floor}: quiet', { floor: f.title }))
    })
    if (selected !== this.opened || !before) {
      const opens = selected !== null && selected !== this.opened
      this.opened = selected
      this.root.classList.toggle('open', selected !== null)
      this.layout()
      if (opens) {
        this.drawer.classList.remove('opening')
        void this.drawer.offsetHeight
        this.drawer.classList.add('opening')
      }
    }
    if (!before || this.still) {
      this.trips = []
      this.settle()
      return
    }
    for (const [n, to] of Object.entries(scene.place)) {
      const topic = Number(n)
      const from = before.place[topic]
      const waiting = this.trips.find((x) => x.topic === topic)
      if (waiting) waiting.to = to
      else if (from !== undefined && from !== to) this.trips.push({ topic, from, to })
    }
    this.trips = this.trips.filter((x) => scene.place[x.topic] !== undefined && x.from !== x.to)
    // After a long absence everything moved: show the result, not a parade.
    if (this.trips.length > 5) this.trips = []
    const seen = new Set(before.shipped.map((s) => s.topic))
    if (scene.shipped.some((s) => !seen.has(s.topic))) this.party++
    if (!this.script) this.settle()
  }

  /** Puts the keyboard back on a floor. */
  focus(id: string): void {
    this.buttons.find((_, i) => this.floorAt(i - 1)?.id === id)?.focus({ preventScroll: true })
  }

  /** Every robot as the scene says, where it stands now. */
  private settle(): void {
    const s = this.scene as Scene
    for (const a of Object.values(this.actors)) {
      const f = a.k === 'discovery' ? s.roof : s.floors[a.k === 'gatekeeper' ? s.gatekeeper : HOME[a.k]]
      a.mode = modeIn(f, a.k)
      if (a.mode === 'sleep' && (a.k === 'discovery' || a.k === 'foreman')) a.mode = 'idle'
    }
    for (const f of s.floors) if (f.wrong.length && !f.jobs.length && !f.asks.length) for (const a of Object.values(this.actors)) if (a.floor === s.floors.indexOf(f)) a.mode = 'bad'
    if (this.still) {
      const g = this.actors.gatekeeper
      g.floor = s.gatekeeper
      g.y = feet(g.floor)
      g.x = this.spot(g)
    }
  }

  private spot(a: Actor): number {
    return a.k === 'gatekeeper' && a.floor !== GATE_FLOOR ? 108 : LOOK[a.k].x
  }

  // ---------- what moves, one thing at a time; each `yield` is a frame ----------

  private *glide(get: () => number, set: (v: number) => void, to: number, step: number): Generator<void> {
    while (Math.abs(get() - to) > step) {
      set(get() + Math.sign(to - get()) * step)
      yield
    }
    set(to)
  }

  private *callLift(y: number): Generator<void> {
    yield* this.glide(() => this.cab, (v) => (this.cab = v), y, 9)
  }

  private *trip(t: Trip): Generator<void> {
    const o: Folder = { topic: t.topic, x: DESK, y: feet(t.from) - 8, red: t.to < t.from }
    this.moving = o
    if (o.red) for (let i = 0; i < 12; i++) yield
    yield* this.callLift(feet(t.from))
    o.y = feet(t.from)
    yield* this.glide(() => o.x, (v) => (o.x = v), SHAFT - 5, 6)
    yield* this.glide(() => this.cab, (v) => (this.cab = o.y = v), feet(t.to), 5)
    yield* this.glide(() => o.x, (v) => (o.x = v), DESK, 6)
    this.moving = null
  }

  private *ride(a: Actor, floor: number): Generator<void> {
    a.mode = 'walk'
    yield* this.callLift(a.y)
    yield* this.glide(() => a.x, (v) => (a.x = v), SHAFT, 5)
    yield* this.glide(() => this.cab, (v) => (this.cab = a.y = v), feet(floor), 5)
    a.floor = floor
    yield* this.glide(() => a.x, (v) => (a.x = v), this.spot(a), 5)
  }

  private *celebrate(): Generator<void> {
    const colours = ['#f0b445', '#5fd38d', '#e86a9a', '#62b7e8', '#ffffff']
    for (let i = 0; i < 70; i++)
      this.specks.push({ x: 150 + Math.random() * 20, y: 262, vx: (Math.random() - 0.7) * 3.2, vy: -Math.random() * 7 - 1, c: colours[i % 5] })
    for (const a of Object.values(this.actors)) if (a.mode === 'sleep' || a.mode === 'idle') a.mode = 'joy'
    yield* this.glide(() => this.truck, (v) => (this.truck = v), this.W - this.ox + 10, 1.4)
    for (let i = 0; i < 25; i++) yield
    this.truck = this.W - this.ox
    yield* this.glide(() => this.truck, (v) => (this.truck = v), 163, 1.4)
  }

  private tick(): void {
    if (!this.scene || this.still) return
    this.t++
    for (const p of this.specks) {
      p.x += p.vx
      p.y += p.vy
      p.vy += 0.12
    }
    this.specks = this.specks.filter((p) => p.y < 285)
    if (this.script) {
      if (this.script.next().done) {
        this.script = null
        this.settle()
      }
      return
    }
    const g = this.actors.gatekeeper
    const trip = this.trips.shift()
    if (trip) this.script = this.trip(trip)
    else if (g.floor !== this.scene.gatekeeper) this.script = this.ride(g, this.scene.gatekeeper)
    else if (this.party) {
      this.party--
      this.script = this.celebrate()
    }
  }

  // ---------- drawing ----------

  private r(x: number, y: number, w: number, h: number, c: string): void {
    this.g.fillStyle = c
    this.g.fillRect(Math.round(x) + this.ox, Math.round(y), w, h)
  }

  /** The bots drawn alone, big, beside what they do: every `<canvas data-face>` of the page. */
  private faces(): void {
    const { g, ox } = this
    this.ox = 0
    for (const c of this.root.ownerDocument.querySelectorAll<HTMLCanvasElement>('canvas[data-face]')) {
      const k = c.dataset.face as Crew
      if (!LOOK[k]) continue
      this.g = c.getContext('2d') as CanvasRenderingContext2D
      this.g.clearRect(0, 0, c.width, c.height)
      this.robot({ k, x: 12, y: c.height - 1, floor: 0, mode: (c.dataset.mode ?? 'idle') as Mode, ph: this.actors[k].ph })
    }
    this.g = g
    this.ox = ox
  }

  /** The city around: as wide as the panel. */
  private backdrop(): void {
    const { W, t, g } = this
    const B = (x: number, y: number, w: number, h: number, c: string) => { g.fillStyle = c; g.fillRect(x, y, w, h) }
    const ground = TOP + FH * MACHINES
    B(0, 0, W, H, '#141a33'); B(0, 60, W, 130, '#1d2547'); B(0, 190, W, 95, '#33305a'); B(0, 250, W, 35, '#5a3f5e')
    const cut = this.cut() - 1
    for (let i = 0; i < W / 7; i++) if ((i * 29) % 150 !== cut && (t + i * 9) % 70 > 6) B((i * 53) % W, (i * 29) % 150, 1, 1, '#8e9ad0')
    const m = W - 28
    B(m + 6, 10, 6, 14, '#f6e7b8'); B(m + 4, 11, 10, 12, '#f6e7b8'); B(m + 2, 13, 14, 8, '#f6e7b8'); B(m + 6, 13, 3, 2, '#dcc98f'); B(m + 10, 18, 2, 2, '#dcc98f')
    for (const [far, c] of [[1, '#2b2850'], [0, '#241f3c']] as const)
      for (let i = 0, x = far ? -6 : 3; x < W; i++) {
        const w = 13 + ((i * 7 + far * 5) % 11), h = far ? 62 + ((i * 37) % 58) : 22 + ((i * 23) % 40)
        B(x, ground - h, w, h, c)
        for (let k = 0; k < h / 9 - 1; k++) for (let n = 0; n < 2; n++) if ((i * 5 + k * 3 + n * 7 + far) % 4 === 0) B(x + 3 + n * 6, ground - h + 4 + k * 9, 2, 3, far ? '#6b5a72' : '#f0b445')
        x += w + (far ? 3 : 7 + ((i * 11) % 9))
      }
    B(0, ground, W, H, '#2b1d1a')
    for (let i = 0; i < W / 5; i++) B((i * 37) % W, ground + 6 + ((i * 7) % 28), 2, 1, '#4a322b')
    B(0, ground - 1, W, 4, '#59556a')
    for (let x = 2; x < W; x += 8) B(x, ground + 1, 4, 1, '#d9cdb0')
  }

  private hat(k: Crew, x: number, y: number): void {
    const R = this.r.bind(this)
    if (k === 'po') { R(x - 6, y, 12, 1, '#3c2413'); R(x - 4, y - 3, 8, 3, '#543319'); R(x - 4, y - 1, 8, 1, '#c8452f') }
    else if (k === 'spec') { R(x - 5, y, 10, 1, '#d8d2bd'); R(x - 6, y + 1, 12, 2, '#3fa56a') }
    else if (k === 'spec-review') { R(x, y + 2, 6, 6, '#d5a24a'); R(x + 1, y + 3, 4, 4, '#bfe6f2'); R(x + 2, y + 4, 2, 2, '#fff') }
    else if (k === 'gatekeeper') { R(x - 6, y - 3, 12, 2, '#23253a'); R(x - 5, y - 1, 10, 2, '#7a3b2e'); R(x - 6, y + 1, 12, 1, '#11121c'); R(x - 1, y - 2, 2, 2, '#f3c451') }
    else if (k === 'tests') { R(x - 5, y - 2, 10, 3, '#e8e2d2'); R(x - 1, y - 4, 2, 2, '#ffe27a') }
    else if (k === 'dev') { R(x - 5, y - 1, 4, 3, '#8a5a24'); R(x + 1, y - 1, 4, 3, '#8a5a24'); R(x - 4, y, 2, 1, '#ffe9a8'); R(x + 2, y, 2, 1, '#ffe9a8') }
    else if (k === 'review') { R(x - 5, y - 3, 10, 3, '#8f8a80'); R(x - 6, y, 12, 1, '#54504a') }
    else if (k === 'release') { R(x - 5, y - 2, 10, 2, '#3d5a80'); R(x - 6, y, 12, 1, '#26394f') }
    else if (k === 'discovery') { R(x - 6, y + 2, 2, 4, '#d86f4a'); R(x + 4, y + 2, 2, 4, '#d86f4a'); R(x - 5, y - 1, 10, 1, '#d86f4a') }
    else { R(x - 5, y - 2, 10, 2, '#f2b632'); R(x - 6, y, 12, 1, '#c98d17') }
  }

  private robot(a: Actor): void {
    const R = this.r.bind(this)
    const { c, d } = LOOK[a.k]
    const t = this.t + a.ph
    const x = Math.round(a.x)
    const m = a.mode
    const zz = m === 'sleep'
    const s = zz ? 1 : 0
    const Y = Math.round(a.y) - (m === 'joy' ? ((t >> 1) % 2) * 3 : 0)
    R(x - 6, Math.round(a.y), 12, 1, 'rgba(0,0,0,.35)')
    const l = m === 'walk' ? (t >> 1) % 2 : 0
    R(x - 3, Y - 3, 2, 3 - l, d); R(x + 1, Y - 3, 2, 2 + l, d)
    R(x - 4, Y - 9 + s, 8, 6, d); R(x - 3, Y - 8 + s, 6, 4, c)
    if (a.k === 'dev') R(x - 4, Y - 9 + s, 8, 2, '#c33b32')
    else if (a.k === 'review') R(x, Y - 8 + s, 1, 4, '#c33b32')
    else R(x - 1, Y - 7 + s, 2, 1, zz ? '#444' : '#ffd36b')
    const hy = Y - 16 + s * 2 - (m === 'work' ? (t >> 2) % 2 : 0)
    R(x - 5, hy, 10, 7, d); R(x - 5, hy, 10, 6, c); R(x - 5, hy, 10, 1, 'rgba(255,255,255,.18)')
    R(x - 6, hy + 2, 1, 3, d); R(x + 5, hy + 2, 1, 3, d)
    if (zz) { R(x - 3, hy + 4, 2, 1, '#2a1c10'); R(x + 1, hy + 4, 2, 1, '#2a1c10') }
    else if (t % 47 > 1) { const eye = m === 'bad' ? '#ff5a4d' : '#ffe08a'; R(x - 3, hy + 3, 2, 2, eye); R(x + 1, hy + 3, 2, 2, eye) }
    this.hat(a.k, x, hy)
    const h = (t >> 1) % 2
    if (m === 'work') { R(x + 4, Y - 8 + h, 4, 2, c); R(x + 4, Y - 6 - h, 4, 2, d) }
    else if (m === 'ask') {
      const w = (t >> 2) % 2
      R(x - 7, Y - 13, 2, 6, c); R(x - 8, Y - 20, 1, 11, '#d9cdb0')
      R(x - 17, Y - 20 + w, 9, 6, '#f0b445'); R(x - 14, Y - 19 + w, 6, 3, '#ffe3a3'); R(x + 4, Y - 8, 2, 4, c)
    } else if (m === 'joy' || m === 'bad') { R(x - 7, Y - 14 + h, 2, 6, c); R(x + 5, Y - 14 + (m === 'bad' ? 1 - h : h), 2, 6, c) }
    else { R(x - 6, Y - 8 + s, 2, 4, c); R(x + 4, Y - 8 + s, 2, 4, c) }
    if (zz && !this.still)
      for (let i = 0; i < 2; i++) {
        const q = (t + i * 22) % 44
        if (q >= 34) continue
        const zx = x + 8 + (q >> 3), zy = Y - 13 - (q >> 2)
        R(zx, zy, 3, 1, '#b9c4ea'); R(zx + 1, zy + 1, 1, 1, '#b9c4ea'); R(zx, zy + 2, 3, 1, '#b9c4ea')
      }
  }

  private desk(x: number, y: number, on: boolean): void {
    const R = this.r.bind(this)
    R(x, y - 8, 22, 2, '#8a5a34'); R(x + 1, y - 6, 2, 6, '#5d3a20'); R(x + 19, y - 6, 2, 6, '#5d3a20')
    R(x + 8, y - 17, 12, 9, '#cfc6ae'); R(x + 9, y - 16, 10, 6, on ? '#143b2c' : '#1a1d26'); R(x + 12, y - 9, 4, 1, '#8f8772')
    if (on) for (let i = 0; i < 3; i++) R(x + 10, y - 15 + i * 2, 2 + (((this.t >> 1) + i * 3) % 6), 1, '#6df2a0')
  }

  private furniture(f: number, y: number, lit: boolean, twin: boolean): void {
    const R = this.r.bind(this)
    const t = this.t
    if (f === 0) for (let i = 0; i < 4; i++) { R(128 - (i % 2), y - 3 - i * 3, 14, 3, i % 2 ? '#e9dfc6' : '#cbbf9f'); R(134, y - 2 - i * 3, 2, 1, '#c8452f') }
    if (f === 1) { R(98, y - 17, 1, 17, '#5d3a20'); R(134, y - 7, 18, 2, '#8a5a34'); R(136, y - 5, 2, 5, '#5d3a20'); R(148, y - 5, 2, 5, '#5d3a20') }
    if (f === 2) { R(122, y - 11, 5, 11, '#c33b32'); for (let i = 0; i < 7; i++) R(127 + i * 4, y - 9, 4, 3, i % 2 ? '#c33b32' : '#fff') }
    if (f === 3) {
      R(118, y - 7, 34, 2, '#8a5a34'); R(120, y - 5, 2, 5, '#5d3a20'); R(148, y - 5, 2, 5, '#5d3a20')
      ;(['#5fd38d', '#e86a9a', '#62b7e8'] as const).forEach((c, i) => {
        const x = 122 + i * 10
        R(x + 1, y - 14, 3, 3, '#dfe9ee'); R(x, y - 11, 5, 4, c)
        if (lit) R(x + 1 + ((t >> 2) % 3), y - 15 - (((t + i * 5) >> 1) % 5), 1, 1, c)
      })
    }
    if (f === 4) { this.desk(118, y, twin); R(146, y - 6, 5, 6, '#e8e2d2'); R(147, y - 5, 3, 2, '#6b3f1c') }
    if (f === 5) {
      R(120, y - 19, 28, 19, '#5d3a20')
      ;['#c33b32', '#3fa56a', '#d5a24a', '#62b7e8', '#e9dfc6', '#a5672f'].forEach((c, i) => { R(122 + i * 4, y - 17, 3, 7, c); R(122 + ((i * 5) % 24), y - 8, 3, 7, c) })
      R(122, y - 10, 24, 1, '#3c2413')
    }
    if (f === 6) for (const [x, h] of [[116, 0], [128, 0], [122, 9]]) { R(x, y - 9 - h, 11, 9, '#b9793a'); R(x + 4, y - 9 - h, 3, 9, '#e3b172') }
    if (f === MACHINES) {
      R(104, y - 26, 54, 3, '#7a5a3a'); R(120, y - 26, 3, 26, '#7a5a3a'); R(130, y - 18, 20, 18, '#4d5870'); R(133, y - 15, 14, 7, '#1a2030')
      for (let i = 0; i < 4; i++) { const v = (Math.floor(t / 4) + i * 2) % 5; R(134 + i * 3, y - 9 - v, 2, 1 + v, '#6df2a0') }
      R(134, y - 5, 2, 2, (t >> 3) % 2 ? '#ff7b54' : '#5a2c20')
    }
  }

  private folder(x: number, y: number, red: boolean): void {
    const R = this.r.bind(this)
    R(x, y - 7, 5, 2, '#e8b23c'); R(x, y - 6, 10, 6, '#f5cd62'); R(x + 1, y - 7, 8, 1, '#fff'); R(x, y - 1, 10, 1, '#b98a26')
    if (red) { R(x + 2, y - 5, 6, 3, '#d3372d'); R(x + 3, y - 4, 4, 1, '#ffd7d2') }
  }

  /** The folders of a floor: on the desks of those at work, piled on a desk for the owner, piled on
   *  the ground for the queue. Three of a pile at most: the bubble gives the count. */
  private folders(f: Floor, i: number): void {
    const away = new Set([...this.trips.map((t) => t.topic), ...(this.moving ? [this.moving.topic] : [])])
    const y = feet(i)
    const here = (n: number | null): n is number => n !== null && !away.has(n)
    f.asks.filter((a) => here(a.topic)).slice(0, 3).forEach((_, k) => this.folder(DESK + (k % 2), y - 8 - k * 5, false))
    const used: Partial<Record<Crew, number>> = {}
    for (const j of f.jobs) {
      const nth = used[j.bot] ?? 0
      used[j.bot] = nth + 1
      if (!here(j.topic) || nth > 1) continue
      if (j.bot === 'spec-review') this.folder(138, y - 8, false)
      else if (nth === 1) this.folder(119, y - 8, false)
      else this.folder(i === 1 ? 68 : DESK, y - 8, false)
    }
    ;[...f.wrong, ...f.queue, ...f.held].filter(here).slice(0, 3).forEach((n, k) => this.folder(46 + (k % 2), y - k * 5, f.wrong.includes(n)))
    // Those that will leave, where they were.
    this.trips.filter((t) => t.from === i).slice(0, 3).forEach((_, k) => this.folder(DESK + (k % 2), y - 8 - k * 5, false))
  }

  private draw(): void {
    const s = this.scene
    if (!s) return
    if (this.resized) this.resize()
    const R = this.r.bind(this)
    const t = this.t
    const ground = TOP + FH * MACHINES
    this.backdrop()
    R(4, TOP - 3, 156, 4, '#7b4a33'); R(6, TOP - 5, 152, 2, '#9a6144')
    R(140, TOP - 21, 1, 16, '#8b8fa8'); R(136, TOP - 21, 9, 1, '#8b8fa8'); R(138, TOP - 17, 5, 1, '#8b8fa8')
    if ((t >> 3) % 3 === 0) R(140, TOP - 23, 1, 2, '#ff5a4d')
    R(116, TOP - 17, 9, 3, '#c9a45a'); R(124, TOP - 19, 5, 4, '#e3c27c'); R(118, TOP - 14, 1, 9, '#5d3a20'); R(115, TOP - 9, 1, 4, '#5d3a20'); R(121, TOP - 9, 1, 4, '#5d3a20')
    const crew = Object.values(this.actors)
    s.floors.forEach((f, i) => {
      const y = TOP + FH * i
      const here = crew.filter((a) => a.floor === i)
      const lit = here.some((a) => a.mode !== 'sleep')
      const bad = f.wrong.length > 0
      R(6, y, 152, FH, '#4a2f26')
      R(26, y, 130, FH - 3, i === MACHINES ? (lit ? '#3a4256' : '#272c3b') : bad ? '#5e2b2a' : lit ? '#9c6b45' : '#3b2f3f')
      for (let k = 0; k < 5; k++) R(26, y + 15 + k * 4, 130, 1, i === MACHINES ? 'rgba(0,0,0,.14)' : 'rgba(0,0,0,.07)')
      R(26, y, 130, 13, 'rgba(0,0,0,.28)')
      R(26, y + FH - 3, 130, 3, '#5d3a28'); R(26, y + FH - 3, 130, 1, '#a87350')
      if (i < MACHINES) { R(34, y + 15, 12, 10, '#5d3a20'); R(35, y + 16, 10, 8, '#253158'); R(39, y + 16, 1, 8, '#5d3a20') }
      if (lit) { R(103, y + 13, 1, 1, '#ddd'); R(101, y + 14, 5, 1, '#ffe9a8') }
      const twin = this.doubled(f)
      this.furniture(i, feet(i), lit, twin !== null)
      if (i !== MACHINES) this.desk((i === 1 ? 62 : 74) + 5, feet(i), here.some((a) => a.mode === 'work' && a.x < 100))
    })
    R(9, TOP, 15, FH * FLOORS - 3, '#171525')
    for (let i = 0; i < FLOORS; i++) R(9, TOP + FH * i + FH - 3, 15, 1, '#3a3450')
    R(16, TOP, 1, Math.max(0, this.cab - 24 - TOP), '#8b8fa8')
    R(10, this.cab - 24, 13, 25, '#c9a45a'); R(11, this.cab - 22, 11, 21, '#6a4a2c'); R(12, this.cab - 21, 9, 2, '#ffe9a8')

    const x = this.truck
    R(x, ground - 15, 17, 12, '#e8e2d2'); R(x + 3, ground - 11, 10, 3, '#c8452f'); R(x + 17, ground - 11, 8, 8, '#c8452f'); R(x + 19, ground - 10, 5, 4, '#bfe6f2')
    for (const k of [4, 18]) { R(x + k, ground - 4, 4, 4, '#1a1722'); R(x + k + 1 + (Math.round(x) % 2), ground - 3, 1, 1, '#aaa') }

    for (const a of crew) this.robot(a)
    s.floors.forEach((f, i) => {
      const k = this.doubled(f)
      if (k) this.robot({ ...this.actors[k], x: 112, y: feet(i), mode: 'work', ph: 37 })
      this.folders(f, i)
      if (f.wrong.length)
        for (let n = 0; n < 9; n++) {
          const q = (t + n * 6) % 54
          R(50 + Math.sin(q / 5 + n) * 5 + (n % 3) * 3, feet(i) - 10 - q / 2.6, 4 + (q >> 4), 3 + (q >> 4), q < 20 ? '#8d8792' : '#6b6672')
        }
    })
    if (this.moving) this.folder(this.moving.x, this.moving.y, this.moving.red)
    for (const p of this.specks) R(p.x, p.y, 2, 2, p.c)
    const cut = this.cut()
    this.parts.forEach(({ box, view }, i) => {
      if (!box.hidden) view.getContext('2d')?.drawImage(this.world, 0, i === 0 ? 0 : -cut)
    })
    if (this.opened !== null) this.gap.getContext('2d')?.drawImage(this.world, 0, 1 - cut)
  }

  /** The bot of a floor that has two topics in hand at once: drawn twice. */
  private doubled(f: Floor): Crew | null {
    const k = f.jobs.find((j, i) => f.jobs.findIndex((o) => o.bot === j.bot) !== i)?.bot ?? null
    return k === 'spec-review' ? null : k
  }
}
