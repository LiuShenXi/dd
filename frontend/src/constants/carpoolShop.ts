import type { CarpoolShopScope } from '@/api/carpoolShop'
import type { CarpoolProductId } from './carpoolProducts'

export const scopeNames: Record<CarpoolShopScope, string> = {
  1: 'home.products.gpt.name',
  2: 'home.products.gemini.name',
  3: 'home.products.dual.name'
}

const productScopes: Partial<Record<CarpoolProductId, CarpoolShopScope>> = {
  'gpt-carpool': 1,
  'gemini-carpool': 2,
  'dual-carpool': 3
}

export function carpoolShopPath(id: CarpoolProductId): string | undefined {
  const scope = productScopes[id]
  return scope && `/redeem?scope_id=${scope}`
}
