// 首页展示的拼车产品（车次）。价格与额度来自 /api/v1/home/products（真实套餐），
// 这里只保留卡片的静态外观和默认规则文案；接口不可用时卡片显示「待定」。
import type { HomePageCopy, HomeProductCopy, HomeProducts, HomeProductStatus } from '@/api/homeProducts'

export type CarpoolProductId = 'gpt-carpool' | 'gemini-carpool' | 'dual-carpool' | 'claude-weekly' | 'claude-monthly'

export type CarpoolProductStatus = HomeProductStatus

export interface CarpoolProductTier {
  key: string
  name: string
  priceCny: number
  weeklyQuotaUsd: number
  durationDays?: number
  cycleDays?: number
  defaultConcurrency?: number
}

export interface CarpoolProduct {
  id: CarpoolProductId
  // home.products.<i18nKey>.*
  i18nKey: 'gpt' | 'gemini' | 'dual' | 'claudeWeekly' | 'claudeMonthly'
  status: CarpoolProductStatus
  accent: 'teal' | 'gemini' | 'dual' | 'orange' | 'violet'
  quotaFormat?: 'single' | 'dual'
  // 起售价，null 表示价格待定
  priceCny: number | null
  durationDays?: number
  tiers?: CarpoolProductTier[]
  // 卡片亮点文案的插值参数，缺失时使用 home.products.<i18nKey>.highlightPending
  highlight?: Record<string, string | number>
  // home.products.<i18nKey>.rules.<key> 默认规则
  ruleKeys: string[]
  // 需要 ruleParams 插值的默认规则；参数缺失（接口未返回）时不展示
  paramRuleKeys?: string[]
  pageCopy?: HomePageCopy
  copy?: HomeProductCopy
  hideRules?: boolean
  // 管理端配置的规则，非空时替代默认规则
  customRules?: string[]
  rulesMarkdown?: string
  // 默认规则文案的插值参数
  ruleParams?: Record<string, string | number>
}

export const DEFAULT_CARPOOL_CONTACT = {
  wechat: 'lfx916182218',
  qq: '916182218'
}

const BASE_PRODUCTS: CarpoolProduct[] = [
  {
    id: 'gpt-carpool',
    i18nKey: 'gpt',
    status: 'available',
    accent: 'teal',
    priceCny: null,
    ruleKeys: ['term', 'refill', 'boost', 'officialReset', 'noCarry'],
    paramRuleKeys: ['term', 'refill', 'boost', 'officialReset']
  },
  {
    id: 'gemini-carpool',
    i18nKey: 'gemini',
    status: 'pilot',
    accent: 'gemini',
    priceCny: null,
    ruleKeys: ['term', 'refill', 'boost', 'agyOnly', 'noCarry'],
    paramRuleKeys: ['term', 'refill', 'boost']
  },
  {
    id: 'dual-carpool',
    i18nKey: 'dual',
    status: 'pilot',
    accent: 'dual',
    quotaFormat: 'dual',
    priceCny: null,
    ruleKeys: ['term', 'refill', 'boost', 'agyOnly', 'noCarry'],
    paramRuleKeys: ['term', 'refill', 'boost']
  },
  {
    id: 'claude-weekly',
    i18nKey: 'claudeWeekly',
    status: 'pilot',
    accent: 'orange',
    priceCny: null,
    ruleKeys: ['quota', 'term', 'models', 'rate'],
    paramRuleKeys: ['quota', 'rate']
  },
  {
    id: 'claude-monthly',
    i18nKey: 'claudeMonthly',
    status: 'soon',
    accent: 'violet',
    priceCny: null,
    ruleKeys: ['term', 'models', 'pricing', 'notify']
  }
]

// 暂时不在首页展示的卡片。Claude 月卡尚未上线，第五张卡会单独换到第二行；
// 上线时从这里移除即可恢复。
const HIDDEN_PRODUCT_IDS: ReadonlySet<CarpoolProductId> = new Set(['claude-monthly'])

function visible(product: CarpoolProduct): boolean {
  return !HIDDEN_PRODUCT_IDS.has(product.id)
}

function num(value: string | number | null | undefined): number | null {
  if (value === null || value === undefined || value === '') return null
  const n = Number(value)
  return Number.isFinite(n) ? n : null
}

// 去掉多余小数位用于展示：150.00000000 → 150
function plain(n: number): number {
  return Number(n.toFixed(2))
}

/** 将接口数据合并进卡片定义；data 为 null（加载中或失败）时返回待定卡片。 */
export function buildCarpoolProducts(data: HomeProducts | null): CarpoolProduct[] {
  const [gptBase, geminiBase, dualBase, weeklyBase, monthly] = BASE_PRODUCTS
  if (!data) return BASE_PRODUCTS.filter(visible).map((p) => ({ ...p }))

  const products: CarpoolProduct[] = []

  function addCarpool(base: CarpoolProduct, card?: HomeProducts['gpt_carpool']) {
    if (!card?.enabled) return
    const tiers: CarpoolProductTier[] = card.tiers
      .map((tier) => ({
        key: tier.code,
        name: tier.name,
        priceCny: plain(num(tier.price_cny) ?? 0),
        weeklyQuotaUsd: plain(num(tier.weekly_quota_usd) ?? 0),
        durationDays: tier.duration_days,
        cycleDays: tier.cycle_days,
        defaultConcurrency: tier.default_concurrency
      }))
      .sort((a, b) => a.priceCny - b.priceCny)
    const first = card.tiers[0]
    const maxQuota = tiers.reduce((max, tier) => Math.max(max, tier.weeklyQuotaUsd), 0)
    products.push({
      ...base,
      pageCopy: data?.copy,
      copy: card.copy,
      hideRules: card.hide_rules,
      status: card.status,
      priceCny: tiers.length ? tiers[0].priceCny : null,
      tiers,
      highlight: tiers.length ? { quota: maxQuota } : undefined,
      customRules: card.rules,
      rulesMarkdown: card.rules_markdown,
      ruleParams: first
        ? {
            days: first.duration_days,
            cycle: first.cycle_days,
            boosts: first.boost_count,
            percent: plain((num(first.boost_ratio) ?? 0) * 100)
          }
        : undefined
    })
  }

  addCarpool(gptBase, data.gpt_carpool)
  addCarpool(geminiBase, data.gemini_carpool)
  addCarpool(dualBase, data.dual_carpool)
  if (data.claude_weekly.enabled) {
    const w = data.claude_weekly
    const quota = num(w.quota_usd)
    const rate = num(w.rate_multiplier)
    const priced = w.price_cny !== null && quota !== null && rate !== null
    products.push({
      ...weeklyBase,
      pageCopy: data.copy,
      copy: w.copy,
      hideRules: w.hide_rules,
      status: w.status,
      durationDays: w.duration_days,
      priceCny: priced ? plain(w.price_cny as number) : null,
      highlight: priced ? { quota: plain(quota as number), rate } : undefined,
      customRules: w.rules,
      rulesMarkdown: w.rules_markdown,
      ruleParams: priced ? { quota: plain(quota as number), rate: rate as number } : undefined
    })
  }

  products.push({ ...monthly })
  return products.filter(visible)
}

export function findCarpoolProduct(products: CarpoolProduct[], id: string): CarpoolProduct | undefined {
  return products.find((product) => product.id === id)
}

// 仅替换套餐变量。未关联套餐时跳过依赖缺失数据的整条文案，其他内容按纯文本展示。
export function formatProductText(template: string, params: Record<string, string | number> = {}): string {
  let missing = false
  const text = template.replace(/\{(quota|days|cycle|boosts|percent|rate|n)\}/g, (_, key: string) => {
    if (params[key] == null) missing = true
    return String(params[key])
  })
  return missing ? '' : text.trim()
}

/** 卡片规则：优先使用管理端配置，否则使用默认文案；缺少数值参数的默认规则不展示。 */
export function carpoolProductRules(
  product: CarpoolProduct,
  t: (key: string, params?: Record<string, string | number>) => string
): string[] {
  if (product.hideRules) return []
  if (product.customRules?.length) {
    const params = { ...product.ruleParams, ...product.highlight }
    return product.customRules.map((rule) => formatProductText(rule, params)).filter(Boolean)
  }
  return product.ruleKeys
    .filter((key) => product.ruleParams || !product.paramRuleKeys?.includes(key))
    .map((key) => t(`home.products.${product.i18nKey}.rules.${key}`, product.ruleParams ?? {}))
}
