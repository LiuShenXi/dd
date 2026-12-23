<template>
  <div class="water-train-decoration" :class="`water-train-decoration--${variant}`" aria-hidden="true">
    <img
      :src="waterTrain"
      alt=""
      width="1536"
      height="1024"
      decoding="async"
      draggable="false"
    />
  </div>
</template>

<script setup lang="ts">
import waterTrain from '@/assets/water-train.webp'

withDefaults(defineProps<{
  variant?: 'carpool' | 'login'
}>(), {
  variant: 'carpool'
})
</script>

<style scoped>
.water-train-decoration {
  position: fixed;
  inset: 0;
  z-index: 0;
  overflow: hidden;
  pointer-events: none;
  user-select: none;
}

.water-train-decoration img {
  --train-distance-mask: linear-gradient(
    160deg,
    transparent 8%,
    rgb(0 0 0 / 12%) 24%,
    rgb(0 0 0 / 55%) 38%,
    #000 52%
  );
  position: absolute;
  right: 0.5rem;
  bottom: -1.125rem;
  width: min(45vw, 90rem, 110vh);
  height: auto;
  aspect-ratio: 3 / 2;
  opacity: 1;
  -webkit-mask-image: var(--train-distance-mask);
  mask-image: var(--train-distance-mask);
}

.water-train-decoration--login img {
  width: min(51vw, 100rem, 115vh);
}

:global(.dark .water-train-decoration img) {
  /* 灯芯在原图里是透明的。用图片自身的背景补光，让灯和倒影随车身等比缩放。 */
  --train-lamp: #fff6d5 12%, #ffc85c 20%, #ffaf48a6 36%, #ff9d4326 60%, transparent;
  --train-reflection: #ffcc7bab, #ffa33540 40%, transparent;
  background:
    radial-gradient(8% 12% at 63.5% 40.7%, var(--train-lamp)),
    radial-gradient(5% 7.5% at 54.95% 62.4%, var(--train-lamp)),
    radial-gradient(5% 7.5% at 71.95% 63%, var(--train-lamp)),
    radial-gradient(4% 19% at 54.5% 86%, var(--train-reflection)),
    radial-gradient(4% 19% at 72% 86%, var(--train-reflection)),
    radial-gradient(27% 18% at 73% 48%, #ffcc886b 30%, transparent 91%),
    radial-gradient(36% 47% at 64% 53%, #538ca1 8%, #30648599 47%, #19446b33 73%, transparent);
  filter: brightness(1.4) saturate(0.8);
}

:global(.dark .water-train-decoration--carpool img) {
  /* 矮屏上收小车身，给拼车详情和重置窗口留出空间。 */
  max-width: max(16rem, (100vh - 36rem) * 2);
}

@media (max-width: 1023px) {
  .water-train-decoration img {
    width: min(70vw, 48rem);
  }

  :global(.dark .water-train-decoration--login img) {
    max-width: 54vw;
  }
}

@media (max-width: 639px) {
  .water-train-decoration img {
    right: -1rem;
    bottom: -0.75rem;
    width: min(85vw, 30rem);
  }

  :global(.dark .water-train-decoration--carpool img) {
    max-width: 68vw;
  }
}

@media (max-height: 639px), (max-width: 639px) and (max-height: 799px) {
  :global(.dark .water-train-decoration--carpool) {
    opacity: 0.2;
  }
}
</style>
