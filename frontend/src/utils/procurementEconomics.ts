import type { ProcurementInput } from '@/types/procurement'
import type { ProcurementResult } from './procurement'

// Remaining life can be used after the forecast window. Both the optimizer
// and the operating report must charge the same share of each regular account.
export function regularExpense(input: ProcurementInput, regular10: number, regular20: number) {
  return (input.days ?? 28) * (regular10 * input.regularPrice / input.regularDays
    + regular20 * input.maxPrice / input.maxDays)
}

export function periodEconomics(input: ProcurementInput, result: ProcurementResult, plan = result.recommended) {
  const regular = regularExpense(input, plan.regular10, plan.regular20)
  const cost = regular + plan.cheapCost + input.extraCost
  const profit = result.revenue - cost
  return { ...plan, regular, cost, profit, margin: result.revenue ? profit / result.revenue : 0 }
}
