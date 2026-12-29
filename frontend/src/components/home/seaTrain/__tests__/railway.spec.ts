import { describe, expect, it } from 'vitest'
import { createRailway, TRIP_SECONDS } from '../railway'

function track(w: number) {
  return w < 1024
    ? createRailway(w, 359.45, w * 1.075, 176, w * 0.695, 384, true, 15.2)
    : createRailway(w, 462.45, w * 0.935, w * 0.21, w * 0.815, 519, false, Math.min(22, 18 + w / 420))
}

describe('Sea train on the curved horizon', () => {
  it.each([390, 1440, 2240])('keeps the wheels and couplers on track over a complete %ipx pass', (width) => {
    const route = track(width)
    expect(TRIP_SECONDS).toBe(34)
    const engine = route.poses(0)[0]
    const tail = route.poses(TRIP_SECONDS)[5]
    expect(engine.x + engine.front * engine.cs).toBeLessThan(0)
    expect(tail.x - tail.back * tail.cs).toBeGreaterThan(width)
    let wheelError = 0
    let gapError = 0
    let maxLift = 0
    let maxPitch = 0
    for (let i = 0; i <= TRIP_SECONDS * 10; i++) {
      const cars = route.poses(i / 10)
      expect(cars).toHaveLength(6)
      expect(cars[0].heave).toBe(0)
      expect(cars[0].pitch).toBe(0)
      for (const [index, p] of cars.entries()) {
        for (const sign of [-1, 1]) {
          const x = p.x + sign * p.halfBase * p.cs
          const y = p.y + sign * p.halfBase * p.sn
          wheelError = Math.max(wheelError, Math.abs(y - route.rail(x)))
        }
        if (index === 0) continue
        const a = route.pin(cars[index - 1], false)
        const b = route.pin(p, true)
        gapError = Math.max(gapError, Math.abs(Math.hypot(a.x - b.x, a.y - b.y) - route.gap))
        maxLift = Math.max(maxLift, -p.heave)
        maxPitch = Math.max(maxPitch, Math.abs(p.pitch))
      }
    }
    expect(wheelError).toBeLessThan(0.00001)
    expect(gapError).toBeLessThan(0.04)
    expect(maxLift).toBeCloseTo(width < 1024 ? 1.04 : 1.63, 1)
    expect(maxPitch).toBeCloseTo(0.027, 2)
  })

  it('matches the approved frame with different coaches rising and settling together', () => {
    const route = track(1440)
    const cars = route.poses(14.12)
    expect(cars[0].x).toBeCloseTo(685.446869, 5)
    expect(cars[0].y).toBeCloseTo(483.033939, 5)
    expect(cars[0].angle).toBeCloseTo(-0.087157, 5)
    expect(cars.map(p => Number(p.heave.toFixed(3)))).toEqual([0, -0.062, -1.033, -0.149, 0.252, -1.426])
    expect(cars[2].pitch).toBeCloseTo(0.024906, 5)
    expect(cars[4].pitch).toBeCloseTo(-0.009064, 5)
    route.poses(TRIP_SECONDS)
    expect(route.poses(14.12)).toEqual(cars)
  })

  it('rejects unusable measurements before computing joint positions', () => {
    expect(() => createRailway(390, 360, 0, 176, 271, 384, true, 15.2)).toThrow(RangeError)
    expect(() => createRailway(390, 360, 420, 176, 271, 384, true, 0)).toThrow(RangeError)
  })
})
