import { TRIP_SECONDS, type CarPose, type Railway } from './railway'

/** Paint onto a canvas whose transform maps CSS page coordinates into the backing store. */
export function createPainter(
  ctx: CanvasRenderingContext2D,
  artwork: HTMLImageElement,
  sprite: HTMLCanvasElement,
  route: Railway,
  size: number,
  text: { left: number; right: number; base: number }
): (position: number) => void {
  const canvas = ctx.canvas
  let lastBounds: [number, number, number, number] | null = null

  // All steam is deterministic. Each puff starts where the stack was on that
  // exhaust stroke, keeping its trajectory in world space as the engine climbs.
  const TAU = 2 * Math.PI
  const lerp = (a: number, b: number, t: number) => a + (b - a) * t
  const clamp = (x: number) => Math.min(1, Math.max(0, x))
  function noise(n: number) {
    const v = Math.sin(n * 13.739 + 12.713) * 7489.573
    return v - Math.floor(v)
  }
  function local(p: CarPose, x: number, y: number) {
    const dx = (x - p.axle) * p.k,
      dy = (y - p.ground) * p.k
    return { x: p.x + dx * p.cs - dy * p.sn, y: p.y + dx * p.sn + dy * p.cs }
  }
  function wisp(x: number, y: number, rx: number, ry: number, turn: number, seed: number, strength: number) {
    if (strength < 0.008 || ry < 0.2 || rx < 0.2) return
    ctx.save()
    ctx.translate(x, y)
    ctx.rotate(turn)
    ctx.scale(rx, ry)
    ctx.globalAlpha = strength
    const cloud = new Path2D()
    // Irregular watercolor edges, with the lit side facing the upper left.
    const v = 0.37 * noise(seed),
      u = 0.29 * noise(seed + 111)
    cloud.moveTo(-0.8, 0.44)
    cloud.bezierCurveTo(-1.22, 0.27, -1.08, -0.48, -0.64, -0.5)
    cloud.bezierCurveTo(-0.61, -0.96, -0.24, -1.15 - v, 0.18, -0.77 - u)
    cloud.bezierCurveTo(0.52, -0.95, 0.77, -0.67, 0.79, -0.34)
    cloud.bezierCurveTo(1.19, -0.2, 1, 0.51, 0.74, 0.53)
    cloud.bezierCurveTo(0.63, 0.91, 0.1, 0.89, -0.18, 0.69)
    cloud.bezierCurveTo(-0.45, 0.98, -0.81, 0.75, -0.8, 0.44)
    const wash = ctx.createLinearGradient(-0.18, -1, 0.18, 0.84)
    wash.addColorStop(0, '#b7cbd1')
    wash.addColorStop(0.18, '#f2f6f3')
    wash.addColorStop(0.58, '#c7d9dd')
    wash.addColorStop(1, '#9db7bf')
    ctx.fillStyle = wash
    ctx.fill(cloud)
    ctx.lineWidth = 0.075
    ctx.strokeStyle = '#95b1ba49'
    ctx.stroke(cloud)
    ctx.fillStyle = 'rgba(255,255,248,.68)'
    ctx.beginPath()
    ctx.moveTo(-0.62, -0.21)
    ctx.bezierCurveTo(-0.54, -0.84, -0.17, -1.03, 0.092, -0.69 - u)
    ctx.quadraticCurveTo(-0.34, -0.78, -0.62, -0.21)
    ctx.fill()
    ctx.restore()
  }
  function steam(engine: CarPose, t: number) {
    const { k, radius, stack } = engine
    if (!stack) return
    const step = (TAU * radius * k) / 4
    const beat = step / route.velocity
    const pulse = Math.floor(t / beat)
    const life = Math.min(2.15, Math.max(1.18, (4.9 * size) / route.velocity))
    // Suppress steam at type height on phones without moving the baseline.
    for (let n = pulse - Math.ceil(life / beat); n <= pulse; n++) {
      const sec = n * beat
      const age = t - sec
      if (age > life || sec < 0) continue
      const p = route.pose(engine, route.origin + route.velocity * sec - engine.offset)
      const s = local(p, ...stack)
      const fill = noise(n + 7),
        f = age / life
      const swirl = noise(n + 17) - 0.5
      const pressure = (n % 2 === 0 ? 1 : 0.73) * (0.9 + fill * 0.22)
      const drift = route.velocity * 0.087 * (1 - Math.exp(-age / 0.087))
      const x = s.x + drift - size * (0.34 * f + 0.34 * f * f + swirl * 0.18 * f)
      const up = (0.35 * (1 - Math.exp(-age * 5.5)) + 0.94 * f) * size * (1 + swirl * 0.45)
      const r = size * (0.08 + 0.33 * Math.sqrt(f) + 0.11 * f) * pressure
      const edge = clamp((Math.max(text.left - x, x - text.right) - size * 0.75) / (size * 2))
      const clearY = lerp(text.base, route.base - 4 * size, edge * edge * (3 - 2 * edge))
      const room = Math.max(0, s.y - clearY - 1)
      const lift = Math.min(up, room * 0.8)
      const y = s.y - lift
      const ry = Math.min(r, Math.max(0, (y - clearY) / 1.65))
      const alpha =
        pressure * 0.95 * Math.pow(1 - f, 1.22) * clamp(room / (size * 0.43)) * clamp((room - up * 0.72) / r)
      const rx = Math.min(r * (1.13 + f * 0.58), ry * 1.9)
      wisp(x, y, rx, ry, swirl * 0.46, n, alpha)
      if (n % 3 === 0) wisp(x - rx * 0.83, y - 0.28 * ry, rx * 0.56, ry * 0.45, swirl, n + 45, 0.72 * alpha)
    }
  }

  // Short cylinder drain releases at the front of the engine, then they
  // peel backwards and disperse just above the rails.
  function drain(engine: CarPose, t: number) {
    const beat = (TAU * engine.radius * engine.k) / route.velocity
    const cycle = beat * 5
    const start = Math.floor(t / cycle) * cycle
    for (let i = 0; i < 4; i++) {
      const at = start + beat * i * 0.115
      const f = (t - at) / 0.49
      if (f < 0 || f >= 1) continue
      const p = route.pose(engine, route.origin + route.velocity * at - engine.offset)
      const s = local(p, 739, 344)
      const x = s.x + size * (0.24 * Math.sin(f * 3.2) - 0.29 * f)
      const y = s.y + size * (0.117 * Math.sin(f * 5) - 0.11 * f)
      const radius = size * (0.042 + f * 0.235)
      wisp(x, y, radius * 1.3, radius * 0.8, -0.15, 21 + i, 0.88 * (1 - f) ** 1.4)
    }
  }

  function circle(x: number, y: number, r: number, color: string | CanvasGradient) {
    ctx.fillStyle = color
    ctx.beginPath()
    ctx.arc(x, y, r, 0, TAU)
    ctx.fill()
  }
  function stroke(x0: number, y0: number, x1: number, y1: number, color: string, width: number) {
    ctx.strokeStyle = color
    ctx.lineWidth = width
    ctx.lineCap = 'round'
    ctx.beginPath()
    ctx.moveTo(x0, y0)
    ctx.lineTo(x1, y1)
    ctx.stroke()
  }
  function bearing(x: number, y: number, r: number) {
    circle(x, y, r + 4, '#3a2c28')
    circle(x, y, r, '#d68a39')
    circle(x - 2, y - 2, r * 0.72, '#ffe9a8')
    circle(x, y, r * 0.38, '#70503b')
  }
  function headlamp(x: number, y: number, r: number, warm: boolean) {
    const h = ctx.createRadialGradient(x, y, 0, x, y, r)
    h.addColorStop(0, warm ? '#ffea97d9' : '#ff7840b8')
    h.addColorStop(0.33, warm ? '#ffcf7682' : '#ff593734')
    h.addColorStop(1, warm ? '#ffd88700' : '#ff594500')
    circle(x, y, r, h)
    circle(x, y, warm ? 12 : 7, warm ? '#ffffcd' : '#ffe5ab')
  }

  // The inner spoked disks rotate independently. The steel tire and its
  // painted reflection stay in world light. One crank phase for all drivers.
  function drive(p: CarPose, theta: number) {
    const cy = 338,
      crank = 38
    const dx = crank * Math.cos(theta),
      dy = crank * Math.sin(theta)
    for (const x of p.wheels) {
      ctx.save()
      ctx.translate(x, cy)
      circle(0, 0, 60.5, '#302422')
      ctx.beginPath()
      ctx.arc(0, 0, 60, 0, TAU)
      ctx.clip()
      ctx.rotate(theta)
      ctx.drawImage(artwork, x - 64, cy - 64, 128, 128, -64, -64, 128, 128)
      ctx.beginPath()
      ctx.arc(0, 0, 48, Math.PI - 0.6, Math.PI + 0.6)
      ctx.strokeStyle = '#922f24'
      ctx.lineWidth = 14
      ctx.stroke()
      stroke(0, 0, crank, 0, '#672e24', 21)
      stroke(0, -2, crank, -2, '#dc8438', 13)
      bearing(0, 0, 11)
      ctx.restore()
    }
    // Slider-crank geometry, connecting the middle crankpin to a crosshead.
    const x = p.wheels[1] + dx,
      y = cy + dy
    const sy = 317,
      rod = 204
    const sx = x + Math.sqrt(rod * rod - (sy - y) * (sy - y))
    ctx.fillStyle = '#403837'
    ctx.fillRect(716, 288, 53, 56)
    stroke(718, 290, 766, 290, '#cf9766', 6)
    stroke(719, 340, 766, 340, '#8e6648', 5)
    stroke(sx, sy, 735, sy, '#593e32', 14)
    stroke(sx, sy - 2, 735, sy - 2, '#efd996', 7)
    const a = p.wheels[0] + dx,
      b = p.wheels[p.wheels.length - 1] + dx
    stroke(a, y, b, y, '#312827', 18)
    stroke(a, y, b, y, '#9e8770', 12)
    stroke(a, y - 3, b, y - 3, '#f1d9aa', 5)
    stroke(x, y, sx, sy, '#49362d', 16)
    stroke(x, y - 1, sx, sy - 1, '#d8b777', 10)
    stroke(x, y - 4, sx, sy - 4, '#ffedbc', 4)
    bearing(a, y, 10)
    bearing(b, y, 10)
    bearing(x, y, 13)
    bearing(sx, sy, 9)
    headlamp(760, 156, 94, true)
  }

  function coach(p: CarPose, theta: number) {
    // Only the lower wheel rim is exposed below the stationary axle boxes.
    for (const x of p.wheels) {
      const y = p.ground - p.radius
      for (let i = 0; i < 4; i++) {
        const phase = theta + i * Math.PI * 0.5
        if (Math.sin(phase) < 0.45) continue
        ctx.beginPath()
        ctx.arc(x, y, p.radius - 6, phase - 0.13, phase + 0.13)
        ctx.lineWidth = 4
        ctx.strokeStyle = 'rgba(240,210,157,.45)'
        ctx.stroke()
      }
    }
  }

  // Keep the couplers and wheels on the lower frame. Where the body
  // lifts, reveal the bolsters instead of stretching the painted wheels.
  function sprungBody(p: CarPose, sx: number, sy: number, sw: number, sh: number) {
    const [x, y, w, h] = p.source
    const [left, right, deck] =
      p.index === 5 ? [947, 1684, 785] : p.index % 2 === 1 ? [982, 1685, 330] : [94, 789, 783]
    const base = deck + 4
    const cut = (base - y) / h
    ctx.drawImage(sprite, sx, sy + sh * cut, sw, sh * (1 - cut), x, base, w, h * (1 - cut))
    const part = (l: number, t: number, r: number, b: number) => {
      ctx.drawImage(
        sprite,
        sx + ((l - x) * sw) / w,
        sy + ((t - y) * sh) / h,
        ((r - l) * sw) / w,
        ((b - t) * sh) / h,
        l,
        t,
        r - l,
        b - t
      )
    }
    part(x, deck - 22, left, base + 2)
    part(right, deck - 22, x + w, base + 2)
    ctx.fillStyle = '#473933'
    ctx.fillRect(left + 17, deck - 7, right - left - 34, 19)
    for (const hub of p.wheels) {
      ctx.fillStyle = '#302b29'
      ctx.fillRect(hub - 57, deck - 40, 114, 47)
      for (let i = 0; i < 4; i++)
        stroke(hub - 48, deck - 34 + 9 * i, hub + 48, deck - 34 + 9 * i, '#806552', 3)
    }
    ctx.save()
    ctx.translate(p.axle, deck + 2.55 + p.heave / p.k)
    ctx.rotate(p.pitch)
    ctx.translate(-p.axle, -deck)
    ctx.beginPath()
    ctx.rect(x, y, w, deck - 24 - y)
    ctx.rect(left - 2, deck - 25, right - left + 4, 31)
    ctx.clip()
    part(x, y, x + w, deck + 6)
    stroke(left + 10, deck + 4, right - 10, deck + 4, '#382d29', 10)
    if (p.index === 5) headlamp(958, 641, 64, false)
    ctx.restore()
  }

  function paintCar(p: CarPose) {
    ctx.save()
    ctx.translate(p.x, p.y)
    ctx.rotate(p.angle)
    ctx.scale(p.k, p.k)
    ctx.translate(-p.axle, -p.ground)
    const theta = p.s / (p.k * p.radius)
    const [x, y, w, h] = p.source
    const [sx, sy, sw, sh] = [
      (x * sprite.width) / 1774,
      (y * sprite.height) / 887,
      (w * sprite.width) / 1774,
      (h * sprite.height) / 887
    ]
    if (p.index) {
      sprungBody(p, sx, sy, sw, sh)
      coach(p, theta)
    } else {
      ctx.drawImage(sprite, sx, sy, sw, sh, x, y, w, h)
      drive(p, theta)
    }
    ctx.restore()
  }

  function couplers(cars: CarPose[]) {
    for (let i = 1; i < cars.length; i++) {
      const a = route.pin(cars[i - 1], false),
        b = route.pin(cars[i], true)
      const angle = (cars[i - 1].angle + cars[i].angle) / 2
      const dx = 1.15 * Math.cos(angle),
        dy = 1.15 * Math.sin(angle)
      stroke(a.x + dx, a.y + dy, b.x - dx, b.y - dy, '#4e3d32', size * 0.061)
      stroke(a.x + dx, a.y + dy - 0.23, b.x - dx, b.y - dy - 0.23, '#b29671', size * 0.023)
    }
  }

  return (position: number) => {
    if (lastBounds) ctx.clearRect(...lastBounds)
    lastBounds = null
    canvas.hidden = position < 0 || position >= TRIP_SECONDS
    if (canvas.hidden) return
    const cars = route.poses(position)
    const a = Math.floor(cars[cars.length - 1].x - 3 * size)
    const b = Math.ceil(cars[0].x + 3 * size)
    // The backing store is at least as tall as the CSS canvas at all supported scales.
    lastBounds = [a, route.base - size * 5, b - a, canvas.height + size * 6]
    steam(cars[0], position)
    couplers(cars)
    for (let i = cars.length - 1; i >= 0; i--) paintCar(cars[i])
    drain(cars[0], position)
  }
}
