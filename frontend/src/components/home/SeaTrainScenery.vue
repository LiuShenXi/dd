<template>
  <div ref="sea" class="sea-train-scenery pointer-events-none absolute inset-0 overflow-hidden" aria-hidden="true">
    <canvas ref="strip" hidden class="absolute left-0 w-full"></canvas>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import artworkUrl from '@/assets/coastal-steam.webp'
import { createRailway } from './seaTrain/railway'
import { createPainter } from './seaTrain/paint'
import { startPlayback } from './seaTrain/playback'

const props = defineProps<{ intro: HTMLElement | null }>()
const sea = ref<HTMLElement | null>(null)
const strip = ref<HTMLCanvasElement | null>(null)
let observer: ResizeObserver | undefined
let artwork: HTMLImageElement
let sprite: HTMLCanvasElement
let paint: ((seconds: number) => void) | undefined
let stop: (() => void) | undefined
let reduced: MediaQueryList | undefined
let time = -1

function measure() {
  const root = sea.value
  const canvas = strip.value
  const intro = props.intro
  if (!root || !canvas || !intro || !root.clientWidth) return
  const origin = root.getBoundingClientRect()
  const hero = intro.querySelector('[data-home-hero]')
  const invitation = intro.querySelector('[data-home-invitation]')
  const small = window.innerWidth < 1024
  const fallback = small ? hero || intro : intro
  const top = invitation?.getBoundingClientRect().top ?? fallback.getBoundingClientRect().bottom + 36
  const inviteTop = Math.round(top - origin.top)
  const bounds = (hero?.lastElementChild ?? hero)?.getBoundingClientRect()
  const text = {
    left: (bounds?.left ?? origin.left) - origin.left,
    right: (bounds?.right ?? origin.left) - origin.left,
    base: (bounds?.bottom ?? origin.top) - origin.top + 2
  }
  // A live reset-count note or a wrapped translation may fill the gap
  // above the invitation. Move only the waterline to clear it.
  const size = small ? 15.2 : Math.min(22, 18 + root.clientWidth / 420)
  root.style.setProperty('--intro-end', inviteTop + 'px')
  const edge = getComputedStyle(root, '::before')
  const rx = parseFloat(edge.width) / 2
  const ry = parseFloat(edge.borderTopLeftRadius.split(' ').pop() || '')
  const cx = parseFloat(edge.left) + rx
  const base = parseFloat(edge.top) - 0.55
  if (!(rx > 0 && ry > 0 && Number.isFinite(base) && Number.isFinite(cx))) return
  const u = Math.min(1, Math.max(0, (cx - text.right) / rx))
  const lowPoint = base + ry * (1 - Math.sqrt(1 - u * u))
  const shift = Math.max(0, Math.ceil(text.base + size + 4 - lowPoint))
  if (shift) root.style.setProperty('--intro-end', inviteTop + shift + 'px')
  if (!artwork?.naturalWidth) return

  const w = root.clientWidth
  const route = createRailway(w, base + shift, rx, ry, cx, inviteTop, small, size)
  const y = Math.floor(route.base - size * 4.25)
  const height = Math.ceil(Math.max(route.rail(0), route.rail(w)) - y + 14)
  const ratio = Math.min(4, Math.max(2, window.devicePixelRatio))
  // Only allocate the strip traversed by the train, even on a long page.
  canvas.style.top = y + 'px'
  canvas.style.height = height + 'px'
  canvas.width = Math.ceil(w * ratio)
  canvas.height = Math.ceil(height * ratio)
  const ctx = canvas.getContext('2d')
  if (!ctx) return
  ctx.setTransform(canvas.width / w, 0, 0, canvas.height / height, 0, -y * canvas.height / height)
  ctx.imageSmoothingQuality = 'high'
  const sw = Math.ceil(artwork.naturalWidth * size / 385 * ratio * 2.3)
  if (sprite.width !== sw) {
    sprite.width = sw
    sprite.height = Math.round(sw / 2)
    const g = sprite.getContext('2d')
    if (!g) return
    g.imageSmoothingQuality = 'high'
    g.drawImage(artwork, 0, 0, sw, sprite.height)
  }
  paint = createPainter(ctx, artwork, sprite, route, size, text)
  if (reduced?.matches) paint(route.poseTime)
  else {
    paint(time)
    stop ??= startPlayback(seconds => {
      time = seconds
      paint?.(time)
    })
  }
}

function motionChanged() {
  stop?.()
  stop = undefined
  time = -1
  measure()
}

watch(() => props.intro, (intro, old) => {
  if (old) observer?.unobserve(old)
  if (intro) observer?.observe(intro)
  measure()
}, { flush: 'post' })

onMounted(() => {
  if (!window.ResizeObserver || !sea.value) return
  observer = new ResizeObserver(measure)
  observer.observe(sea.value)
  if (props.intro) observer.observe(props.intro)
  window.addEventListener('resize', measure)
  reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
  reduced.addEventListener?.('change', motionChanged)
  sprite = document.createElement('canvas')
  artwork = new Image()
  artwork.decoding = 'async'
  artwork.onload = measure
  artwork.src = artworkUrl
  measure()
})

onBeforeUnmount(() => {
  observer?.disconnect()
  stop?.()
  window.removeEventListener('resize', measure)
  reduced?.removeEventListener?.('change', motionChanged)
  if (artwork) artwork.onload = null
})
</script>

<style scoped>
.sea-train-scenery {
  background: linear-gradient(#fafdff, #fff 35rem, #fbfcfe 67rem);
  --sea: linear-gradient(180deg, #e4f4f6 0rem, #f0f7f9 28rem, #f7fafc 63rem);
  --shore: 0 -1px #cfe9ec, 0 -10px #f9fdfd, 0 -11px #e0f0f2;
}
:global(.dark .sea-train-scenery) {
  background: transparent;
  --sea: linear-gradient(180deg, #102533, #101c29 28rem, #101723 63rem);
  --shore: 0 -1px #27414d, 0 -10px #152431, 0 -11px #203642;
}
.sea-train-scenery::before {
  content: '';
  position: absolute;
  top: calc(var(--intro-end, 32.5rem) - 3.5rem);
  bottom: -25rem;
  width: 187%;
  left: -12%;
  background: var(--sea);
  border-radius: 50% 50% 0 0 / clamp(14rem, 21vw, 38rem) clamp(14rem, 21vw, 38rem) 0 0;
  box-shadow: var(--shore);
}
@media (max-width: 1023px) {
  .sea-train-scenery::before {
    top: calc(var(--intro-end, 24rem) - 1.5rem);
    width: 215%;
    left: -38%;
    border-radius: 50% 50% 0 0 / 11rem 11rem 0 0;
  }
}
</style>
