import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { startPlayback } from '../playback'

describe('homepage train timetable', () => {
  let dispose: () => void

  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'performance'] })
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation(cb =>
      window.setTimeout(() => cb(performance.now()), 16)
    )
    vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(id => window.clearTimeout(id))
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
  })

  afterEach(() => {
    dispose()
    vi.restoreAllMocks()
    vi.useRealTimers()
  })

  it('starts offscreen after three seconds and runs again six seconds after leaving', () => {
    const draw = vi.fn()
    dispose = startPlayback(draw)
    vi.advanceTimersByTime(2999)
    expect(draw).not.toHaveBeenCalled()
    vi.advanceTimersByTime(40)
    expect(draw.mock.calls[0][0]).toBeLessThan(0.05)
    document.body.click()
    vi.advanceTimersByTime(34000)
    expect(draw.mock.lastCall?.[0]).toBeGreaterThanOrEqual(34)
    draw.mockClear()
    vi.advanceTimersByTime(5900)
    expect(draw).not.toHaveBeenCalled()
    vi.advanceTimersByTime(150)
    expect(draw.mock.calls[0][0]).toBeLessThan(0.05)
    dispose()
    draw.mockClear()
    vi.advanceTimersByTime(50000)
    expect(draw).not.toHaveBeenCalled()
  })

  it('keeps the remaining wait when the tab is hidden', () => {
    const draw = vi.fn()
    dispose = startPlayback(draw)
    vi.advanceTimersByTime(2000)
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
    document.dispatchEvent(new Event('visibilitychange'))
    vi.advanceTimersByTime(50000)
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    document.dispatchEvent(new Event('visibilitychange'))
    vi.advanceTimersByTime(950)
    expect(draw).not.toHaveBeenCalled()
    vi.advanceTimersByTime(100)
    expect(draw.mock.calls[0][0]).toBeLessThan(0.05)
  })
})
