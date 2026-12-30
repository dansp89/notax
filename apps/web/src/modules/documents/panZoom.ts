export interface PanZoomOptions {
  max: number
  /** Menor tamanho aceito: 1 é a largura da área. */
  min(): number
  /** Se a página rola quando a folha já chegou à borda. */
  chain(): boolean
  /** A cada movimento, para os indicadores da tela. */
  moved(zoom: number): void
  /** O tamanho parou de mudar: hora de desenhar com nitidez. */
  settled(): void
}
interface Point {
  x: number
  y: number
}

const SLOP = 8 // px que um toque pode tremer sem virar arrasto
const DOUBLE = 300 // ms entre os dois toques
const FRICTION = 0.004 // quanto da velocidade se perde por ms
const middle = (a: Point, b: Point): Point => ({ x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 })
const spread = (a: Point, b: Point) => Math.max(1, Math.hypot(a.x - b.x, a.y - b.y))

/** Posição dentro dos limites; o que é menor que a área fica no centro. */
export const place = (at: number, area: number, size: number) => (size <= area ? (area - size) / 2 : Math.min(0, Math.max(area - size, at)))

/**
 * Pinça, arrasto com inércia e toque duplo sobre `stage`, visto através de `box`.
 * Durante o gesto só a transformação muda; o tamanho real é aplicado no fim.
 */
export function panZoom(box: HTMLElement, stage: HTMLElement, options: PanZoomOptions) {
  let zoom = 1
  let laid = 1 // o tamanho já aplicado ao conteúdo
  let [x, y] = [0, 0]
  let width = box.clientWidth
  let frame = 0
  let wheeling: ReturnType<typeof setTimeout> | undefined
  const fingers = new Map<number, Point>()
  let start: Point | undefined // enquanto ainda pode ser só um toque
  let trail: (Point & { t: number })[] = []
  let tap: (Point & { t: number }) | undefined

  /** Devolve quanto faltou andar na vertical por ter chegado à borda. */
  function apply() {
    const from = y
    x = place(x, box.clientWidth, width * zoom)
    y = place(y, box.clientHeight, (stage.offsetHeight * zoom) / laid)
    stage.style.transform = `translate(${x}px, ${y}px) scale(${zoom / laid})`
    options.moved(zoom)
    return from - y
  }
  function move(dx: number, dy: number, chain = options.chain()) {
    x += dx
    y += dy
    const rest = apply()
    if (chain && rest) window.scrollBy({ top: -rest, behavior: 'instant' })
  }
  function scaleAt(next: number, at: Point) {
    const after = Math.min(options.max, Math.max(options.min(), next))
    const area = box.getBoundingClientRect()
    const [px, py] = [at.x - area.left - box.clientLeft, at.y - area.top - box.clientTop]
    x = px - ((px - x) * after) / zoom
    y = py - ((py - y) * after) / zoom
    zoom = after
    apply()
  }
  function begin() {
    cancelAnimationFrame(frame)
    stage.style.willChange = 'transform'
  }
  function settle() {
    stage.style.willChange = ''
    if (laid === zoom) return
    laid = zoom
    stage.style.width = `${zoom * 100}%`
    apply()
    options.settled()
  }

  /** Chama `step` a cada quadro com os ms decorridos, até ele devolver false. */
  function animate(step: (elapsed: number) => boolean) {
    begin()
    let last = performance.now()
    const tick = (now: number) => {
      const more = step(Math.max(0, now - last))
      last = now
      if (more) frame = requestAnimationFrame(tick)
      else settle()
    }
    frame = requestAnimationFrame(tick)
  }
  function zoomTo(next: number, at?: Point) {
    const area = box.getBoundingClientRect()
    const point = at ?? { x: area.left + area.width / 2, y: area.top + area.height / 2 }
    const from = zoom
    const total = matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 200
    let time = 0
    animate((elapsed) => {
      time += elapsed
      const part = total ? Math.min(1, time / total) : 1
      scaleAt(from * (next / from) ** (1 - (1 - part) ** 3), point)
      return part < 1
    })
  }
  function glide() {
    const [first, last] = [trail[0], trail.at(-1)]
    const time = first && last ? last.t - first.t : 0
    // Dedo parado antes de soltar: a folha fica onde está.
    if (!first || !last || time < 10 || performance.now() - last.t > 60) return settle()
    let [vx, vy] = [(last.x - first.x) / time, (last.y - first.y) / time]
    animate((elapsed) => {
      move(vx * elapsed, vy * elapsed)
      const keep = Math.exp(-FRICTION * elapsed)
      ;[vx, vy] = [vx * keep, vy * keep]
      return Math.hypot(vx, vy) > 0.03
    })
  }

  function down(event: PointerEvent) {
    if (event.pointerType === 'mouse' && event.button !== 0) return
    begin()
    // A folha é redesenhada no meio do caminho: quem recebe o gesto é a área, que não muda.
    box.setPointerCapture(event.pointerId)
    const point = { x: event.clientX, y: event.clientY }
    fingers.set(event.pointerId, point)
    start = fingers.size === 1 ? point : undefined
    if (fingers.size > 1) tap = undefined
    trail = []
  }
  function drag(event: PointerEvent) {
    const before = fingers.get(event.pointerId)
    if (!before) return
    const now = { x: event.clientX, y: event.clientY }
    if (start) {
      if (Math.hypot(now.x - start.x, now.y - start.y) < SLOP) return
      start = undefined
      fingers.set(event.pointerId, now)
      return
    }
    const old = [...fingers.values()]
    fingers.set(event.pointerId, now)
    if (old.length === 1) {
      trail = [...trail.filter((p) => event.timeStamp - p.t < 80), { ...now, t: event.timeStamp }]
      return move(now.x - before.x, now.y - before.y)
    }
    const [a, b] = [...fingers.values()]
    const [from, to] = [middle(old[0]!, old[1]!), middle(a!, b!)]
    move(to.x - from.x, to.y - from.y, false)
    scaleAt((zoom * spread(a!, b!)) / spread(old[0]!, old[1]!), to)
  }
  function up(event: PointerEvent) {
    if (!fingers.delete(event.pointerId)) return
    if (fingers.size) return void (trail = []) // o dedo que ficou continua arrastando
    if (!start) return glide()
    const now = { ...start, t: event.timeStamp }
    start = undefined
    if (event.type === 'pointercancel') return settle()
    if (tap && now.t - tap.t < DOUBLE && Math.hypot(now.x - tap.x, now.y - tap.y) < 40) {
      tap = undefined
      return zoomTo(Math.abs(zoom - 1) > 0.01 ? 1 : 2.5, now)
    }
    tap = now
    settle()
  }

  function wheel(event: WheelEvent) {
    const line = event.deltaMode === 1 ? 16 : 1
    const [oldX, oldY] = [x, y]
    if (event.ctrlKey) {
      begin()
      scaleAt(zoom * Math.exp((-event.deltaY * line) / 250), { x: event.clientX, y: event.clientY })
      clearTimeout(wheeling)
      wheeling = setTimeout(settle, 150)
    } else move(-event.deltaX * line, -event.deltaY * line, false)
    if (event.ctrlKey || x !== oldX || y !== oldY) event.preventDefault()
  }
  function key(event: KeyboardEvent) {
    const arrows: Record<string, [number, number]> = { ArrowLeft: [60, 0], ArrowRight: [-60, 0], ArrowUp: [0, 60], ArrowDown: [0, -60] }
    const arrow = arrows[event.key]
    const [oldX, oldY] = [x, y]
    if (arrow) move(...arrow, false)
    if (x !== oldX || y !== oldY) event.preventDefault()
  }

  /** A área mudou de tamanho, ou a folha foi girada. */
  function refresh() {
    if (!box.clientWidth) return
    const change = box.clientWidth / width
    width = box.clientWidth
    ;[x, y] = [x * change, y * change]
    zoom = Math.min(options.max, Math.max(options.min(), zoom))
    apply()
    if (!fingers.size) settle()
  }

  box.addEventListener('pointerdown', down)
  box.addEventListener('pointermove', drag)
  box.addEventListener('pointerup', up)
  box.addEventListener('pointercancel', up)
  box.addEventListener('wheel', wheel, { passive: false })
  box.addEventListener('keydown', key)
  const resizer = new ResizeObserver(refresh)
  resizer.observe(box)
  apply()

  return {
    zoomTo,
    zoomBy: (factor: number) => zoomTo(zoom * factor),
    refresh,
    /** Os ouvintes somem junto com a área. */
    stop() {
      cancelAnimationFrame(frame)
      clearTimeout(wheeling)
      resizer.disconnect()
    },
  }
}
