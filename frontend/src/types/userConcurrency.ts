export type ScopedConcurrencyStatus = 'available' | 'unavailable' | 'not_configured'

export interface UserConcurrencyProjection {
  concurrency?: number
  current_concurrency?: number | null
  legacy_current_concurrency?: number | null
  legacy_concurrency_status?: 'available' | 'unavailable'
  claude_subscription_concurrency?: number | null
  default_claude_subscription_concurrency?: number
  effective_claude_subscription_concurrency?: number | null
  claude_current_concurrency?: number | null
  claude_waiting_count?: number | null
  claude_concurrency_status?: ScopedConcurrencyStatus
  gemini_carpool_concurrency?: number | null
  default_gemini_carpool_concurrency?: number
  effective_gemini_carpool_concurrency?: number | null
  gemini_current_concurrency?: number | null
  gemini_waiting_count?: number | null
  gemini_concurrency_status?: ScopedConcurrencyStatus
  dual_carpool_concurrency?: number | null
  default_dual_carpool_concurrency?: number
  effective_dual_carpool_concurrency?: number | null
  dual_gpt_current_concurrency?: number | null
  dual_gpt_waiting_count?: number | null
  dual_gpt_concurrency_status?: ScopedConcurrencyStatus
  dual_gemini_current_concurrency?: number | null
  dual_gemini_waiting_count?: number | null
  dual_gemini_concurrency_status?: ScopedConcurrencyStatus
  // Pre-split responses have one reading for the entire dual plan.
  dual_current_concurrency?: number | null
  dual_waiting_count?: number | null
  dual_concurrency_status?: ScopedConcurrencyStatus
}
