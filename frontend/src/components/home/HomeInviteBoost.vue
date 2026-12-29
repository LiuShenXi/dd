<template>
  <section class="boost" aria-labelledby="home-boost-title" data-testid="home-invite-boost">
    <div class="boost-card" :class="{ ticket: trialQuota }">
      <div v-if="trialQuota" class="welcome">
        <p class="flex items-center gap-1.5 text-sm font-semibold">
          <Icon name="gift" size="md" :stroke-width="1.8" aria-hidden="true" />
          {{ t('home.inviteBoost.newUser') }}
        </p>
        <p class="credit" :class="{ 'long-amount': trialQuota.length > 5 }">
          <b>{{ trialQuota }}</b>
          {{ t('home.inviteBoost.credit') }}
        </p>
      </div>

      <div class="panel">
        <svg aria-hidden="true" class="waves" viewBox="0 0 600 180" preserveAspectRatio="none" fill="none">
          <path
            v-for="n in 18" :key="n" stroke="currentColor" stroke-width="0.8"
            :d="`M0 ${154 + n * 4} C185 ${217 - n * 7} 348 ${74 + n * 10} 615 ${6 + n * 2}`"
          />
        </svg>

        <div class="copy">
          <h2 id="home-boost-title" class="text-2xl font-bold tracking-tight text-gray-900 dark:text-white">
            {{ t('home.inviteBoost.title') }}
          </h2>
          <p class="mt-2 text-balance text-sm leading-6 text-gray-600 dark:text-dark-300">
            {{ t(trialQuota ? 'home.inviteBoost.shortRule' : 'home.inviteBoost.rule', { count: reward.card_count }) }}
          </p>
        </div>

        <dl class="values">
          <div>
            <dt>{{ t(trialQuota ? 'home.inviteBoost.trialReward' : 'home.inviteBoost.trial') }}</dt>
            <dd><strong>${{ reward.trial_total_usd }}</strong></dd>
          </div>
          <div>
            <dt>{{ t(trialQuota ? 'home.inviteBoost.monthlyReward' : 'home.inviteBoost.paid') }}</dt>
            <dd>
              <span class="sr-only">{{ t('home.inviteBoost.minimum') }}</span>
              <strong>${{ reward.monthly_min_usd }}</strong>
              <template v-if="reward.monthly_max_usd !== reward.monthly_min_usd">
                <span class="upper">
                  <span aria-hidden="true" class="range">–</span>
                  <span class="sr-only">{{ t('home.inviteBoost.maximum') }}</span>
                  <strong>${{ reward.monthly_max_usd }}</strong>
                </span>
              </template>
            </dd>
          </div>
        </dl>

        <router-link to="/affiliate" class="btn-reward action min-h-12 gap-2 px-6 text-base">
          <Icon name="userPlus" size="md" aria-hidden="true" />
          {{ t('home.inviteBoost.invite') }}
        </router-link>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { HomeInviteBoost } from '@/api/homeProducts'
import Icon from '@/components/icons/Icon.vue'

defineProps<{ reward: HomeInviteBoost; trialQuota?: string }>()
const { t } = useI18n()
</script>

<style scoped>
.boost {
  container-type: inline-size;
  width: 100%;
  min-width: 0;
}
.boost-card {
  @apply overflow-hidden rounded-2xl border text-left;
  @apply border-purple-200/70 bg-white dark:border-purple-400/25 dark:bg-dark-900;
  box-shadow: 0 14px 40px -24px rgb(99 51 156 / 24%);
}
.panel {
  @apply relative isolate grid min-w-0 flex-1 items-center overflow-hidden;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.16fr) auto;
  gap: 4cqw;
  padding: 32px 4cqw;
}
.panel::before {
  @apply dark:opacity-40;
  content: '';
  position: absolute;
  inset: 0;
  z-index: -1;
  background:
    radial-gradient(ellipse 34% 165% at 80% 138%, #f0abfc59, transparent),
    radial-gradient(ellipse 39% 174% at 103% 4%, #c4b5fd80, transparent),
    radial-gradient(ellipse 24% 155% at 0% 0%, #fbcfe840, transparent);
}
.waves {
  position: absolute;
  z-index: -1;
  right: -2%;
  bottom: -8%;
  width: 53%;
  height: 110%;
  color: #9752ed;
  opacity: .2;
  mask-image: linear-gradient(90deg, transparent, #000 88%);
}
@media (prefers-reduced-motion: no-preference) {
  .waves { animation: drift 3.3s ease-in-out infinite alternate; }
}
@keyframes drift {
  to { opacity: .29; transform: translate3d(-1%, 7%, 0) scaleY(.88); }
}

.copy p { font-size: clamp(14px, 1.32cqw, 15px); }
.values {
  --column-gap: 3.6cqw;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 16px calc(2 * var(--column-gap));
  overflow: hidden;
}
.values > div {
  position: relative;
  width: max-content;
  max-width: 100%;
}
/* Keep the divider in the gap so it disappears when a longer range wraps. */
.values > div + div::before {
  @apply absolute inset-y-0 w-px bg-purple-900/10 dark:bg-white/15;
  content: '';
  left: calc(-1 * var(--column-gap));
}
dt {
  @apply text-sm font-medium text-gray-600 dark:text-dark-300;
}
dd {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  margin-top: 8px;
  font-size: clamp(28px, 3.2cqw, 38px);
  line-height: 1.15;
  letter-spacing: -.045em;
  font-variant-numeric: lining-nums;
  overflow-wrap: anywhere;
}
strong {
  @apply bg-gradient-to-r from-pink-600 to-fuchsia-600 bg-clip-text font-bold text-transparent;
  @apply dark:from-pink-300 dark:to-fuchsia-300;
}
.upper { display: inline-flex; align-items: baseline; max-width: 100%; }
.values > div + div strong {
  @apply from-fuchsia-600 to-violet-700 dark:from-fuchsia-300 dark:to-violet-300;
}
.range {
  @apply font-normal text-violet-400 dark:text-violet-300;
  margin-inline: .18em;
}
@media (forced-colors: active) {
  strong { color: CanvasText; }
}

@container (max-width: 920px) {
  .panel {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 24px;
  }
  .values { --column-gap: 4cqw; }
  .action { grid-column: 2; grid-row: 1 / 3; }
  .waves { width: 70%; }
}
@container (max-width: 580px) {
  .panel { grid-template-columns: 1fr; padding: 22px 6cqw; gap: 20px; }
  h2 { font-size: 20px; }
  .values { --column-gap: min(5cqw, 22px); }
  dt { font-size: 13px; }
  dd { margin-top: 6px; font-size: clamp(23px, 7.5cqw, 32px); }
  .action { grid-area: auto; }
  .waves { width: 112%; height: 54%; }
}

/* The ticket stub shares the same referral terms and amounts as the regular banner. */
.ticket {
  --stub: clamp(196px, 20cqw, 232px);
  display: flex;
}
.welcome {
  @apply relative isolate flex shrink-0 flex-col justify-center border-dashed border-violet-300 text-violet-950;
  @apply bg-gradient-to-br from-rose-50 to-violet-100 dark:from-[#422043] dark:to-[#2e2152];
  @apply dark:border-violet-400/60 dark:text-violet-100;
  width: var(--stub);
  padding: 18px 12px calc(var(--stub) * .34) 2.5cqw;
  border-right-width: 1px;
}
.welcome::before {
  content: '';
  position: absolute;
  inset: 0;
  z-index: -1;
  background: url('@/assets/invite-train.svg') bottom center / 100% auto no-repeat;
}
.credit {
  @apply flex flex-wrap items-baseline gap-x-2 text-base font-semibold;
  margin-top: 3px;
}
.credit b {
  @apply text-pink-700 dark:text-pink-300;
  font-size: clamp(38px, 4cqw, 46px);
  line-height: 1.1;
  letter-spacing: -.045em;
  overflow-wrap: anywhere;
}
.long-amount b { font-size: clamp(23px, 8.5cqw, 28px); }
.ticket .panel { gap: 2.3cqw; padding: 26px 3cqw; }
.ticket h2 { font-size: clamp(19px, 2cqw, 23px); line-height: 1.35; text-wrap: balance; }
.ticket .values { --column-gap: clamp(14px, 5cqw - 33px, 25px); }
.ticket dd { margin-top: 6px; font-size: clamp(26px, 3cqw, 35px); }
.ticket strong {
  @apply bg-none text-violet-700 dark:text-violet-300;
}
.ticket .range { margin-inline: .13em; }
.ticket .action { @apply px-5; }
.ticket .waves { width: 40%; }

@container (max-width: 970px) {
  .ticket .panel {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 18px 3cqw;
  }
  .ticket .action { grid-column: 2; grid-row: 1 / 3; }
}
@container (min-width: 691px) and (max-width: 820px) {
  .ticket .copy { grid-column: 1 / -1; }
  .ticket .action { grid-row: 2; }
}
@container (max-width: 690px) {
  .ticket { flex-direction: column; }
  .welcome {
    width: 100%;
    padding: 16px 5.5cqw;
    border-width: 0 0 1px;
  }
  .welcome::before {
    left: auto;
    width: min(100% - 124px, 260px);
    mask-image: linear-gradient(90deg, transparent, #000 42%);
  }
  .credit { max-width: 168px; }
  .ticket .panel { padding: 22px 5.5cqw; }
}
@container (max-width: 530px) {
  .ticket .panel { grid-template-columns: minmax(0, 1fr); gap: 19px; }
  .ticket .values { --column-gap: min(4.5cqw, 20px); }
  .ticket dd { font-size: clamp(22px, 7.5cqw, 30px); }
  .ticket .action { grid-area: auto; }
  .ticket .waves { width: 100%; height: 58%; }
}
@container (max-width: 300px) {
  .ticket .copy p { font-size: 13px; line-height: 1.65; }
  .ticket .values { --column-gap: 3.2cqw; }
  .credit { max-width: 140px; font-size: 14px; }
}
</style>
