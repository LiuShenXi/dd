import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { HomePageCopy } from '@/api/homeProducts'
import { DEFAULT_CARPOOL_CONTACT } from '@/constants/carpoolProducts'
import { useAppStore } from '@/stores/app'
import { resolveSiteName, resolveSiteSubtitle } from '@/utils/branding'

// 车次配置与首页共用默认值。只保存用户改过的项，其余继续跟随站点设置与访客语言。
export function useHomeCopyDefaults() {
  const { t } = useI18n()
  const app = useAppStore()
  return computed<Required<HomePageCopy> & { contact: string }>(() => ({
    hero_title: resolveSiteName(app.cachedPublicSettings?.site_name || app.siteName, 'en', t('common.siteName')),
    hero_subtitle: resolveSiteSubtitle(app.cachedPublicSettings?.site_subtitle, 'en', t('common.siteSubtitle')),
    get_started: t('home.getStarted'),
    go_to_dashboard: t('home.goToDashboard'),
    terminal_title: 'terminal',
    terminal_command: 'curl -X POST /v1/messages',
    terminal_comment: '# Routing to upstream...',
    terminal_status: '200 OK',
    terminal_response: '{ "content": "Hello!" }',
    title: t('home.products.title'),
    subtitle: t('home.products.subtitle'),
    contact: t('home.products.contact', DEFAULT_CARPOOL_CONTACT),
    price_tbd: t('home.products.priceTbd'),
    tier_seats: t('home.products.tierSeats'),
    tier_price: t('home.products.tierPrice'),
    tier_quota: t('home.products.tierQuota'),
    tier_concurrency: t('home.products.tierConcurrency'),
    seats: t('home.products.seats', { n: '{n}' })
  }))
}
