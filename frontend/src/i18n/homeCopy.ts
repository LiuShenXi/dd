import type { HomePageCopy } from '@/api/homeProducts'

// The API provides a single set of overrides. Match the actual source text so
// that removing or changing a promotion also retires its translation.
const english = new Map<string, string>([
  ['海上列车', 'Sea Train'],
  ['大模型 200 美元档位订阅拼车平台', 'Share the cost of $200 AI subscription plans'],
  ['开始您的旅途', 'Start your journey'],
  ['立即开始', 'Get started'],
  ['进入控制台', 'Go to dashboard']
])

export function localizedHomeCopy(copy: HomePageCopy | undefined, locale: string): HomePageCopy | undefined {
  // Retire only the expired campaign saved in existing home settings.
  if (copy?.subtitle === '🎄🎄圣诞促销，所有套餐 9.5 折🎄🎄') copy = { ...copy, subtitle: '' }
  if (!copy || locale !== 'en') return copy
  return Object.fromEntries(
    Object.entries(copy).map(([key, value]) => [key, english.get(value) ?? value])
  )
}

export function localizedTierName(name: string, locale: string): string {
  if (locale !== 'en') return name
  // The plan name can contain a seat count and an approximate multiplier.
  // Keep custom names (including parenthesized text) intact.
  const tier = name.match(/^(.+?)[（(]\s*(\d+)\s*人车\s*[,，]\s*约\s*(\d+(?:\.\d+)?)\s*[x×]\s*[）)]$/i)
  const label = tier ? tier[1].trim() : name
  const title = /^(lite|pro|max|ultra)$/.test(label) ? label[0].toUpperCase() + label.slice(1) : label
  if (!tier) return title
  const [, , seats, multiplier] = tier
  return `${title} (${seats} ${seats === '1' ? 'seat' : 'seats'}, ~${multiplier}×)`
}
