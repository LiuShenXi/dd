import { TRIP_SECONDS } from './railway'

const FIRST_WAIT = 3
const NEXT_WAIT = 6

// Negative time is the wait before a departure. Only the time spent with
// the document visible counts, including during the gap between trains.
export function startPlayback(draw: (time: number) => void) {
  let time = -FIRST_WAIT
  let last = performance.now()
  let frame = 0
  let alarm = 0

  function stop() {
    cancelAnimationFrame(frame)
    clearTimeout(alarm)
    frame = alarm = 0
  }

  function schedule() {
    if (document.hidden) return
    last = performance.now()
    if (time < 0) {
      alarm = window.setTimeout(() => {
        alarm = 0
        time = 0
        schedule()
      }, -time * 1000)
    } else {
      frame = requestAnimationFrame(tick)
    }
  }

  function tick(now: number) {
    frame = 0
    if (document.hidden) return
    time += Math.max(0, Math.min(100, now - last)) / 1000
    last = now
    draw(time)
    if (time >= TRIP_SECONDS) {
      time = -NEXT_WAIT
      schedule()
    } else {
      frame = requestAnimationFrame(tick)
    }
  }

  function visibilityChanged() {
    if (alarm) time = Math.min(0, time + (performance.now() - last) / 1000)
    stop()
    schedule()
  }

  document.addEventListener('visibilitychange', visibilityChanged)
  schedule()
  return () => {
    document.removeEventListener('visibilitychange', visibilityChanged)
    stop()
  }
}
