import type { Core, Position } from 'cytoscape'

export const reducedMotionQuery = '(prefers-reduced-motion: reduce)'

function mix(a: Position, b: Position, t: number): Position {
  return { x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t }
}

export function animateTransfers(graph: Core, canvas: HTMLCanvasElement, motion: MediaQueryList) {
  const drawingContext = canvas.getContext('2d')
  if (!drawingContext) return () => {}
  const context = drawingContext

  let frame = 0
  let last = -Infinity
  let previousSample = -Infinity
  let links = graph.edges()
  const emphasis = (edge: typeof links[number]) => edge.hasClass('traced') || edge.hasClass('active')
  function clear() {
    context.clearRect(0, 0, canvas.width, canvas.height)
  }

  function paint(time: number) {
    frame = requestAnimationFrame(paint)
    if (time - last < 32) return
    last = time
    if (time - previousSample >= 160) {
      const visible = graph.edges().not('.dimmed')
      const selected = visible.filter(emphasis)
      links = selected.union(visible.difference(selected)).slice(0, selected.length ? 48 : 26)
      previousSample = time
    }
    const width = canvas.clientWidth
    const height = canvas.clientHeight
    const scale = Math.min(window.devicePixelRatio || 1, 2)
    const pixelsWide = Math.round(width * scale)
    const pixelsHigh = Math.round(height * scale)
    if (canvas.width !== pixelsWide || canvas.height !== pixelsHigh) {
      canvas.width = pixelsWide
      canvas.height = pixelsHigh
    }
    context.setTransform(scale, 0, 0, scale, 0, 0)
    context.clearRect(0, 0, width, height)
    const zoom = graph.zoom()
    const pan = graph.pan()
    links.forEach((edge, index) => {
      const source = edge.renderedSourceEndpoint()
      const target = edge.renderedTargetEndpoint()
      if (!source || !target) return
      const control = (edge.controlPoints() ?? []).map(({ x, y }) => ({ x: x * zoom + pan.x, y: y * zoom + pan.y }))
      const focused = emphasis(edge)
      const phase = (time / (focused ? 1650 : 2350) + index * .38197) % 1
      const point = (t: number) => {
        if (control.length === 1) return mix(mix(source, control[0], t), mix(control[0], target, t), t)
        if (control.length === 2) {
          const middle = mix(control[0], control[1], .5)
          const [a, b, c, u] = t < .5 ? [source, control[0], middle, 2 * t] : [middle, control[1], target, 2 * t - 1]
          return mix(mix(a, b, u), mix(b, c, u), u)
        }
        return mix(source, target, t)
      }
      const head = point(phase)
      if (head.x < -12 || head.x > width + 12 || head.y < -12 || head.y > height + 12) return
      const opacity = Math.min(1, phase * 10, (1 - phase) * 10)
      context.lineCap = 'round'
      for (let step = 4; step >= 0; step--) {
        const from = point(Math.max(0, phase - (step + 1) * .012))
        const to = point(Math.max(0, phase - step * .012))
        context.strokeStyle = '#fff'
        context.globalAlpha = opacity * (focused ? .72 : .40) * (1 - step / 5)
        context.lineWidth = focused ? 2.4 : 1.4
        context.beginPath()
        context.moveTo(from.x, from.y)
        context.lineTo(to.x, to.y)
        context.stroke()
      }
      context.fillStyle = '#fff'
      for (const [radius, alpha] of [[focused ? 6 : 4, .14], [focused ? 2.3 : 1.5, focused ? 1 : .75]]) {
        context.globalAlpha = opacity * alpha
        context.beginPath()
        context.arc(head.x, head.y, radius, 0, Math.PI * 2)
        context.fill()
      }
    })
    context.globalAlpha = 1
  }

  function update() {
    cancelAnimationFrame(frame)
    canvas.hidden = motion.matches
    if (motion.matches) clear()
    else frame = requestAnimationFrame(paint)
  }
  motion.addEventListener('change', update)
  update()
  return () => {
    motion.removeEventListener('change', update)
    cancelAnimationFrame(frame)
    clear()
  }
}
