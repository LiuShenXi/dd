export const TRIP_SECONDS = 34

interface CarSpec {
  box: [number, number, number, number]
  source: [number, number, number, number]
  wheels: [number, number] | [number, number, number]
  stack?: [number, number]
  ground: number
  radius: number
  height: number
}

// Positions in the hand-painted atlas, measured at the wheel rims and couplers.
const engine: CarSpec = {
  box: [47, 10, 832, 424],
  ground: 410,
  wheels: [312, 473, 635],
  radius: 72,
  stack: [692, 20],
  source: [0, 0, 890, 445],
  height: 1.058
}
const blue: CarSpec = {
  box: [920, 26, 1749, 421],
  ground: 411,
  wheels: [1130, 1498],
  radius: 51,
  source: [890, 0, 884, 445],
  height: 1
}
const luggage: CarSpec = {
  box: [27, 470, 857, 870],
  ground: 864,
  wheels: [243, 609],
  radius: 52,
  source: [0, 445, 890, 442],
  height: 1.021
}
const balcony: CarSpec = {
  box: [916, 468, 1750, 873],
  ground: 866,
  wheels: [1121, 1535],
  radius: 52,
  source: [890, 445, 884, 442],
  height: 1.034
}
const fleet = [engine, blue, luggage, blue, luggage, balcony]

type Car = ReturnType<typeof layout>['cars'][number]
export interface CarPose extends Car {
  x: number
  y: number
  angle: number
  cs: number
  sn: number
  s: number
  heave: number
  pitch: number
}

export type Railway = ReturnType<typeof createRailway>

function layout(height: number, gap: number) {
  let behind = 0
  const cars = fleet.map((item, index) => {
    const { box, wheels, ground } = item
    const [l, , r] = box
    const axle = (wheels[0] + wheels[wheels.length - 1]) / 2
    const k = (height * item.height) / (ground - box[1])
    const front = (r - axle) * k,
      back = (axle - l) * k
    const car = {
      ...item,
      index,
      k,
      axle,
      front,
      back,
      pin: height * 0.193,
      offset: behind + front,
      halfLength: ((r - l) * k) / 2,
      halfBase: ((wheels[wheels.length - 1] - wheels[0]) * k) / 2
    }
    behind += front + back + gap
    return car
  })
  return { cars, length: behind - gap, gap }
}

/** Build a track in CSS pixels from the measured sea ellipse. */
export function createRailway(
  w: number,
  base: number,
  rx: number,
  ry: number,
  cx: number,
  inviteTop: number,
  small: boolean,
  size: number
) {
  if (!Number.isInteger(w) || w < 1 || !(size > 0 && Number.isFinite(size))) {
    throw new RangeError('Expected a positive integer track width and a positive train height')
  }
  const consist = layout(size, small ? 0.94 : 1.4)
  // Follow the lower edge of the existing CSS ellipse. Continue its tangents
  // off stage so even the final axle enters without a change in heading.
  const rail = (x: number) => {
    const u = (x - cx) / rx,
      t = (Math.max(-8, Math.min(w + 8, x)) - cx) / rx
    const v = Math.sqrt(1 - t * t)
    return base + ry * (1 - v + ((u - t) * t) / v)
  }
  const { cars, length, gap } = consist
  const ext = Math.ceil(length + 180),
    start = -ext
  const arc = new Float64Array(w + 2 * ext + 1)
  let prev = rail(start)
  for (let i = 1; i < arc.length; i++) {
    const y = rail(start + i)
    arc[i] = arc[i - 1] + Math.hypot(1, y - prev)
    prev = y
  }
  const origin = arc[ext] - 6
  const run = arc[ext + w] + length + 6 - origin
  // A malformed ellipse must never feed a NaN into the joint spacing loop.
  if (!Number.isFinite(run)) throw new RangeError('Invalid sea ellipse')
  const velocity = run / TRIP_SECONDS
  function at(s: number) {
    let lo = 0,
      hi = arc.length - 1
    while (hi > lo + 1) {
      const mid = (lo + hi) >> 1
      if (arc[mid] <= s) lo = mid
      else hi = mid
    }
    const x = start + lo + (s - arc[lo]) / (arc[lo + 1] - arc[lo])
    return { x, y: rail(x) }
  }
  function pose(car: Car, s: number): CarPose {
    // A rigid wheelbase spans a chord. Solve for its length in arc coordinates.
    const h = car.halfBase
    let a = at(s - h),
      b = at(s + h)
    const d = (2 * h - Math.hypot(b.y - a.y, b.x - a.x)) / 2
    if (d > 0.0001) {
      a = at(s - h - d)
      b = at(s + h + d)
    }
    const angle = Math.atan2(b.y - a.y, b.x - a.x)
    return {
      ...car,
      x: (a.x + b.x) / 2,
      y: (a.y + b.y) / 2,
      angle,
      cs: Math.cos(angle),
      sn: Math.sin(angle),
      s,
      heave: 0,
      pitch: 0
    }
  }
  function pin(p: CarPose, front: boolean) {
    const x = front ? p.front : -p.back,
      y = -p.pin
    return { x: p.x + x * p.cs - y * p.sn, y: p.y + x * p.sn + y * p.cs }
  }
  function poses(t: number) {
    const nose = origin + t * velocity
    const out: CarPose[] = []
    for (const car of cars) {
      let p = pose(car, nose - car.offset)
      if (out.length) {
        const lead = out[out.length - 1],
          link = pin(lead, false)
        const end = pin(p, true)
        // The coupler is above the tread, so its gap changes on a curve.
        const angle = (lead.angle + p.angle) * 0.5
        const error = (link.x - end.x) * Math.cos(angle) + (link.y - end.y) * Math.sin(angle) - gap
        p = pose(car, p.s + error)
      }
      suspension(p)
      out.push(p)
    }
    return out
  }
  const timeAt = (x: number) => (arc[ext + Math.round(x)] - origin) / velocity
  let enter = 0
  if (!small) while (enter < w * 0.58 && rail(enter) > inviteTop - 2) enter++
  const right = small ? w * 0.98 : w / 2 + 32
  const center = (enter + right) * 0.5
  // All coaches cross the same fixed joints. Unequal spacing and strengths
  // keep the bodies out of lockstep without displacing axles or couplers.
  const span = cars[1].halfLength
  const main = arc[ext + Math.round(center)]
  const joints = [{ s: main, gain: 1 }]
  const separation = [6.15, 7.5, 5.7, 7.1, 6.6]
  const strengths = [0.86, 0.74, 1, 0.78, 0.92]
  for (const dir of [-1, 1]) {
    let s = main
    for (let j = 0; j <= w; j++) {
      const ix = (j + (dir < 0 ? 2 : 0)) % separation.length
      s += dir * span * separation[ix]
      if (s < arc[ext] + span * 0.6 || s > arc[ext + w] - span * 0.6) break
      joints.push({ s, gain: strengths[ix] })
    }
  }
  joints.sort((a, b) => a.s - b.s)
  const waveAt = joints.map((q) => q.s)
  const travel = small ? 1.04 : 1.63
  const bell = (x: number) => Math.exp(-0.5 * x * x)
  // Front springs rise, rear springs follow. One softer compression and
  // a small settling movement follow the initial lift.
  const response = (d: number) =>
    -1.42 * bell(d / 0.565) + 0.72 * bell((d - 1.28) / 0.445) - 0.19 * bell((d - 2.18) / 0.42)
  function suspension(p: CarPose) {
    if (!p.index) return
    for (const { s, gain } of joints) {
      const offset = (p.s - s) / span
      if (offset < -3.7 || offset > 4.8) continue
      const front = response(offset + p.halfBase / span)
      const back = response(offset - p.halfBase / span)
      p.heave += (travel * gain * (front + back)) / 2
      p.pitch += Math.atan((0.202 * travel * gain * (front - back)) / (2 * p.halfBase))
    }
  }
  const poseTime = timeAt(Math.min(w - 8, center + length * 0.5))
  return {
    w,
    base,
    rail,
    poses,
    pose,
    waveAt,
    velocity,
    origin,
    pin,
    length,
    gap,
    cars,
    initial: 0,
    poseTime
  }
}
