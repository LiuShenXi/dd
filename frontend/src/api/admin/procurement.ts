import { apiClient } from '../client'
import type { ProcurementSnapshot } from '@/types/procurement'

export async function fetchProcurement(groupID = 0): Promise<ProcurementSnapshot> {
  const url = '/admin/carpool/procurement'
  const { data } = await (groupID
    ? apiClient.get<ProcurementSnapshot>(url, { params: { group_id: groupID } })
    : apiClient.get<ProcurementSnapshot>(url))
  return {
    ...data,
    accounts: Array.isArray(data.accounts) ? data.accounts : [],
    hours: Array.isArray(data.hours) ? data.hours : [],
    recent_hours: Array.isArray(data.recent_hours) ? data.recent_hours : [],
    groups: Array.isArray(data.groups) ? data.groups : [],
    plans: Array.isArray(data.plans) ? data.plans : [],
    subscriptions: Array.isArray(data.subscriptions) ? data.subscriptions : []
  }
}
