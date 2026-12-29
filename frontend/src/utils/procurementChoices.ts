import { offers, type AccountChoices } from '@/types/procurement'

// Do not retain changing balances, account IDs from another operator, or any
// account credentials. Only the offer and a short optional source label persist.
function key() {
  const id = JSON.parse(localStorage.getItem('auth_user') || 'null')?.id
  return Number.isSafeInteger(id) && id > 0 ? 'procurement:labels:v1:' + id : null
}
function labels(choices: AccountChoices) {
  const clean: AccountChoices = {}
  for (const [id, choice] of Object.entries(choices)) {
    if (!Number.isSafeInteger(+id) || +id < 1 || !choice) continue
    const offer = choice.offer && (choice.offer === 'skip' || offers.includes(choice.offer)) ? choice.offer : undefined
    const channel = typeof choice.channel === 'string' ? choice.channel.trim().slice(0, 48) : undefined
    if (offer || channel) clean[+id] = { offer, channel }
  }
  return clean
}
export function readLabels(): AccountChoices {
  try {
    const k = key()
    return k ? labels(JSON.parse(localStorage.getItem(k) || '{}')) : {}
  } catch { return {} }
}
export function saveLabels(choices: AccountChoices) {
  try {
    const k = key()
    if (!k) return false
    localStorage.setItem(k, JSON.stringify(labels(choices)))
    return true
  } catch { return false }
}
