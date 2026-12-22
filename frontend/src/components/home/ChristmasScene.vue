<template>
  <div
    ref="scene"
    class="christmas-scene"
    :class="{ stopped: paused || !inView || hidden }"
    aria-hidden="true"
  >
    <div class="bay"></div>
    <div class="moon"></div>
    <div class="rail">
      <div class="train">
        <img :src="train" width="540" height="179" alt="" />
        <img class="reflection" :src="train" width="540" height="179" alt="" />
      </div>
    </div>
    <div class="friends">
      <img src="@/assets/christmas-friends.webp" width="540" height="284" alt="" />
      <i class="star"></i>
      <i
        v-for="([x, y], n) in lights"
        :key="n"
        class="bulb"
        :style="{ left: x + '%', top: y + '%', animationDelay: -n * 0.63 + 's' }"
      ></i>
    </div>
    <div class="snow">
      <i v-for="(flake, n) in flakes" :key="n" :style="flake"></i>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import train from '@/assets/christmas-train.webp'

defineProps<{ paused: boolean }>()
const scene = ref<HTMLElement>()
const inView = ref(true)
const hidden = ref(document.hidden)
let observer: IntersectionObserver | undefined

function syncVisibility() {
  hidden.value = document.hidden
}

onMounted(() => {
  document.addEventListener('visibilitychange', syncVisibility)
  if (scene.value && 'IntersectionObserver' in window) {
    observer = new IntersectionObserver(([entry]) => { inView.value = entry.isIntersecting })
    observer.observe(scene.value)
  }
})

onUnmounted(() => {
  document.removeEventListener('visibilitychange', syncVisibility)
  observer?.disconnect()
})

// Light positions in the transparent illustration, in percent of its dimensions.
const lights = [
  [55.7, 26.2], [51.4, 33], [42.9, 39], [50.2, 53.6],
  [60, 52.5], [41, 63.5], [55.9, 69.2], [41.2, 79.6]
]

// Seed each depth once. Only compositor transforms and opacity change during playback.
const flakes = Array.from({ length: 38 }, (_, i) => ({
  left: (i * 61.8034) % 100 + '%',
  '--drift': (i % 2 ? -1 : 1) * (15 + i * 19 % 42) + 'px',
  animationDuration: (i % 3 === 0 ? 10 : 16) + i * 17 % 9 + 's',
  animationDelay: -(i * 7.31 % 23) + 's'
}))
</script>

<style scoped>
.christmas-scene {
  position: absolute;
  z-index: -1;
  inset: -6rem auto -2.75rem 50%;
  width: 100vw;
  transform: translateX(-50%);
  overflow: hidden;
  pointer-events: none;
  user-select: none;
}

.bay {
  position: absolute;
  inset: 0;
  background: url('@/assets/christmas-bay.webp') center 88% / cover;
  mask-image: linear-gradient(black 91%, transparent);
}

.dark .bay {
  background-color: #4a7091;
  background-image: linear-gradient(180deg, #081936ab, #15405911 87%, #111c2e66 100%), url('@/assets/christmas-bay.webp');
  background-blend-mode: normal, multiply;
}

.dark .moon {
  position: absolute;
  top: 19%;
  right: calc(50% + 5rem);
  width: 2.75rem;
  aspect-ratio: 1;
  border-radius: 50%;
  background: radial-gradient(at 65% 30%, #fffef0, #ffedbd);
  box-shadow: 0 0 15px #fff2be99, 0 0 72px 20px #ffebb73d;
}

.rail {
  position: absolute;
  inset: 86% 0 auto;
  height: 4px;
  background: linear-gradient(#557886 35%, #d1ebeb 35% 62%, #76949d 62%);
  box-shadow: 0 2px 4px #17465e4a;
}

.rail::before {
  content: '';
  position: absolute;
  inset: 100% 0 auto;
  height: 12px;
  background: repeating-linear-gradient(90deg, #30516699 0 4px, transparent 4px 48px);
  mask-image: linear-gradient(black 50%, transparent);
}

.train {
  position: absolute;
  width: clamp(16rem, 20vw, 22rem);
  top: 1px;
  translate: 0 -73%;
  animation: crossing 30s linear -5.7s infinite;
}

.train::after {
  content: '';
  position: absolute;
  left: 97%;
  top: 40%;
  width: 28%;
  height: 35%;
  transform: translate(-15%, -50%) rotate(4deg);
  background: radial-gradient(ellipse at 17% 50%, #fffbd7 2%, #ffdc7799 9%, transparent 67%);
}

.reflection {
  position: absolute;
  inset: 46% 0 auto;
  transform: scaleY(-1);
  opacity: .28;
  mask-image: linear-gradient(transparent 44%, black 67%, transparent 72%);
}

@keyframes crossing {
  from { transform: translateX(-100%); }
  to { transform: translateX(100vw); }
}

.friends {
  position: absolute;
  bottom: 1%;
  right: calc(50% + 2.5rem);
  width: 18rem;
}

.dark .friends img {
  filter: brightness(.86) saturate(.92);
}

.bulb, .star {
  position: absolute;
  translate: -50% -50%;
  border-radius: 50%;
  width: 1.45%;
  aspect-ratio: 1;
  background: #ffffdc;
  box-shadow: 0 0 4px 1px #fff9ac, 0 0 10px 3px #ffae29;
  animation: glow 2.8s ease-in-out infinite alternate;
}

.star {
  left: 51.6%;
  top: 9%;
  width: 3%;
  box-shadow: 0 0 9px 4px #fff9ac, 0 0 20px 8px #ffae29;
  animation-duration: 1.7s;
}

.star::after {
  content: '';
  position: absolute;
  inset: -170%;
  clip-path: polygon(50% 0, 56% 42%, 100% 50%, 56% 58%, 50% 100%, 44% 58%, 0 50%, 44% 42%);
  background: white;
}

@keyframes glow {
  0%, 18% { opacity: .08; transform: scale(.6); }
  85%, 100% { opacity: 1; transform: scale(1.14); }
}

.snow {
  position: absolute;
  inset: 0;
  container-type: size;
}

/* Each small cluster falls together on one layer. Start and end beyond the clip. */
.snow i {
  position: absolute;
  top: -20px;
  width: 3px;
  aspect-ratio: 1;
  border-radius: 50%;
  background: #fffe;
  box-shadow: 0 0 3px #fff, -46px -47px 1px #fff9, 28px -109px 0 #fffd;
  animation: drift linear infinite;
}

.snow i:nth-child(3n+1) {
  width: 6px;
  box-shadow: 0 0 4px #fff7, 52px -79px 2px -1px #fffe, -55px -41px 0 -1.5px white;
}
.snow i:nth-child(4n) {
  width: 2px;
  box-shadow: 65px -34px #fff9, -37px -73px 1px 1px white, -4px -118px #fffd;
}
.snow i:nth-child(6n+1) {
  width: 17px;
  background: url('@/assets/christmas-flake.svg') center / contain no-repeat;
  box-shadow: none;
  --turn: .75turn;
}

@keyframes drift {
  0% { transform: translate(0, 0); }
  26% { transform: translate(var(--drift), calc(26cqh + 37px)) rotate(calc(var(--turn, 0turn) * .26)); }
  51% { transform: translate(calc(var(--drift) * .45), calc(51cqh + 73px)) rotate(calc(var(--turn, 0turn) * .51)); }
  73% { transform: translate(calc(var(--drift) * 1.25), calc(73cqh + 105px)) rotate(calc(var(--turn, 0turn) * .73)); }
  100% { transform: translate(var(--drift), calc(100cqh + 144px)) rotate(var(--turn, 0turn)); }
}

@media (min-width: 2000px) {
  .rail .train { animation-duration: 44s; animation-delay: -10s; }
}

@media (max-width: 1023px) {
  .christmas-scene { bottom: -1.75rem; }
  .bay { background-position: 39% center; }
  .dark .moon { top: 18%; right: calc(50% + min(30vw, 11rem)); width: 1.65rem; }
  .friends { width: min(56vw, 16rem); right: calc(50% - min(40vw, 11rem)); }
  .train { width: 12rem; animation-duration: 16s; animation-delay: -4s; }
  .snow i:nth-child(n+19) { display: none; }
}

.christmas-scene.stopped * { animation-play-state: paused; }

@media (prefers-reduced-motion: reduce) {
  .christmas-scene :is(.train, .snow i, .bulb, .star) { animation: none; }
  .snow, .bulb, .star { display: none; }
  .train { left: 6%; }
}
</style>
