import { apiClient } from '../client'
import type {
  CarpoolAdminCycle,
  CarpoolAdminTerm,
  CarpoolBucket,
  CarpoolBillingException,
  CarpoolBillingReconcileRequest,
  CarpoolBoostGrantRequest,
  CarpoolBoostGrantResult,
  CarpoolDualAdminTerm,
  CarpoolDualOpenTermRequest,
  CarpoolDualPreview,
  CarpoolDualPreviewRequest,
  CarpoolDualRenewTermRequest,
  CarpoolLedgerEntry,
  CarpoolListParams,
  CarpoolListResponse,
  CarpoolOpenTermRequest,
  CarpoolPaymentInput,
  CarpoolPaymentRecord,
  CarpoolPlan,
  CarpoolPlanVersionRequest,
  CarpoolPreview,
  CarpoolPreviewRequest,
  CarpoolRenewTermRequest,
  CarpoolResetBatch,
  CarpoolResetObservation,
  CarpoolResetScanResult,
  CarpoolUserConcurrencyResult,
} from '@/types/carpool'

const idempotencyHeaders = (key: string) => ({ 'Idempotency-Key': key })

type NullableCarpoolListResponse<T> = Omit<CarpoolListResponse<T>, 'items'> & { items: T[] | null }

function normalizeListResponse<T>(data: NullableCarpoolListResponse<T>): CarpoolListResponse<T> {
  return { ...data, items: Array.isArray(data.items) ? data.items : [] }
}

function createCarpoolAdminAPI(scope: 1 | 2 | 3) {
  const url = (path: string) => scope === 1 ? path : `${path}?scope_id=${scope}`

  async function listPlans(): Promise<CarpoolPlan[]> {
    const { data } = await apiClient.get<CarpoolPlan[] | null>(url('/admin/carpool/plans'))
    return Array.isArray(data) ? data : []
  }

  async function createPlan(input: CarpoolPlanVersionRequest, key: string): Promise<CarpoolPlan> {
    const { data } = await apiClient.post<CarpoolPlan>(url('/admin/carpool/plans'), input, {
      headers: idempotencyHeaders(key),
    })
    return data
  }

  async function deletePlan(planId: number, key: string): Promise<CarpoolPlan> {
    const { data } = await apiClient.delete<CarpoolPlan>(url(`/admin/carpool/plans/${planId}`), {
      headers: idempotencyHeaders(key),
    })
    return data
  }

  async function createPlanVersion(planId: number, input: CarpoolPlanVersionRequest, key: string): Promise<CarpoolPlan> {
    const { data } = await apiClient.post<CarpoolPlan>(url(`/admin/carpool/plans/${planId}/versions`), input, {
      headers: idempotencyHeaders(key),
    })
    return data
  }

  async function previewTerm(userId: number, input: CarpoolPreviewRequest): Promise<CarpoolPreview> {
    const { data } = await apiClient.post<CarpoolPreview>(url(`/admin/users/${userId}/carpool/preview`), input)
    return data
  }

  async function openTerm(userId: number, input: CarpoolOpenTermRequest, key: string): Promise<CarpoolAdminTerm> {
    const { data } = await apiClient.post<CarpoolAdminTerm>(url(`/admin/users/${userId}/carpool/terms`), input, {
      headers: idempotencyHeaders(key),
    })
    return data
  }

  async function renewTerm(termId: number, input: CarpoolRenewTermRequest, key: string): Promise<CarpoolAdminTerm> {
    const { data } = await apiClient.post<CarpoolAdminTerm>(url(`/admin/carpool/terms/${termId}/renew`), input, {
      headers: idempotencyHeaders(key),
    })
    return data
  }

  async function grantBoosts(termId: number, input: CarpoolBoostGrantRequest, key: string): Promise<CarpoolBoostGrantResult> {
    const { data } = await apiClient.post<CarpoolBoostGrantResult>(url(`/admin/carpool/terms/${termId}/boosts`), input, {
      headers: idempotencyHeaders(key),
    })
    return data
  }

  async function terminateTerm(termId: number, reason: string, key: string): Promise<CarpoolAdminTerm> {
    const { data } = await apiClient.post<CarpoolAdminTerm>(
      url(`/admin/carpool/terms/${termId}/terminate`),
      { reason, effective_at: null },
      { headers: idempotencyHeaders(key) }
    )
    return data
  }

  async function listTerms(params: CarpoolListParams = {}): Promise<CarpoolListResponse<CarpoolAdminTerm>> {
    const { data } = await apiClient.get<NullableCarpoolListResponse<CarpoolAdminTerm>>(url('/admin/carpool/terms'), { params })
    return normalizeListResponse(data)
  }

  async function listCycles(params: CarpoolListParams = {}): Promise<CarpoolListResponse<CarpoolAdminCycle>> {
    const { data } = await apiClient.get<NullableCarpoolListResponse<CarpoolAdminCycle>>(url('/admin/carpool/cycles'), { params })
    return normalizeListResponse(data)
  }

  async function listLedger(params: CarpoolListParams = {}): Promise<CarpoolListResponse<CarpoolLedgerEntry>> {
    const { data } = await apiClient.get<NullableCarpoolListResponse<CarpoolLedgerEntry>>(url('/admin/carpool/ledger'), { params })
    return normalizeListResponse(data)
  }

  async function listBillingExceptions(params: CarpoolListParams = {}): Promise<CarpoolListResponse<CarpoolBillingException>> {
    const { data } = await apiClient.get<NullableCarpoolListResponse<CarpoolBillingException>>(url('/admin/carpool/billing-exceptions'), { params })
    return normalizeListResponse(data)
  }

  async function reconcileBillingException(id: number, input: CarpoolBillingReconcileRequest, key: string): Promise<CarpoolBillingException> {
    const { data } = await apiClient.post<CarpoolBillingException>(url(`/admin/carpool/billing-exceptions/${id}/reconcile`), input, {
      headers: idempotencyHeaders(key),
    })
    return data
  }

  async function listPayments(termId: number, params: CarpoolListParams = {}): Promise<CarpoolListResponse<CarpoolPaymentRecord>> {
    const { data } = await apiClient.get<NullableCarpoolListResponse<CarpoolPaymentRecord>>(
      url(`/admin/carpool/terms/${termId}/payments`),
      { params }
    )
    return normalizeListResponse(data)
  }

  async function addPayment(termId: number, input: CarpoolPaymentInput, key: string): Promise<CarpoolPaymentRecord> {
    const { data } = await apiClient.post<CarpoolPaymentRecord>(
      url(`/admin/carpool/terms/${termId}/payments`),
      input,
      { headers: idempotencyHeaders(key) }
    )
    return data
  }

  async function adjustCycle(
    cycleId: number,
    input: { bucket: CarpoolBucket; delta_usd: string; reason: string; reverses_ledger_id: number | null },
    key: string
  ): Promise<CarpoolLedgerEntry[]> {
    const { data } = await apiClient.post<CarpoolLedgerEntry[]>(
      url(`/admin/carpool/cycles/${cycleId}/adjustments`),
      input,
      { headers: idempotencyHeaders(key) }
    )
    return data
  }

  async function listResetBatches(params: CarpoolListParams = {}): Promise<CarpoolListResponse<CarpoolResetBatch>> {
    const { data } = await apiClient.get<NullableCarpoolListResponse<CarpoolResetBatch>>(url('/admin/carpool/reset-batches'), { params })
    return normalizeListResponse(data)
  }

  async function registerResetQualification(
    input: { scope_id: 1 | 2; confirmed: true; source_event_key: string; reason: string },
    key: string
  ): Promise<CarpoolResetBatch> {
    const { data } = await apiClient.post<CarpoolResetBatch>(url('/admin/carpool/reset-batches'), input, {
      headers: idempotencyHeaders(key),
    })
    return data
  }

  async function executeOfficialReset(key: string): Promise<CarpoolResetBatch> {
    const { data } = await apiClient.post<CarpoolResetBatch>(
      url('/admin/carpool/reset-batches/official'),
      { scope_id: scope, confirmed: true },
      { headers: idempotencyHeaders(key) }
    )
    return data
  }

  async function scheduleResetBatch(batchId: number, reason: string, key: string): Promise<CarpoolResetBatch> {
    const { data } = await apiClient.post<CarpoolResetBatch>(
      url(`/admin/carpool/reset-batches/${batchId}/schedule`),
      { reason },
      { headers: idempotencyHeaders(key) }
    )
    return data
  }

  async function executeResetBatch(batchId: number, key: string): Promise<CarpoolResetBatch> {
    const { data } = await apiClient.post<CarpoolResetBatch>(
      url(`/admin/carpool/reset-batches/${batchId}/execute`),
      {},
      { headers: idempotencyHeaders(key) }
    )
    return data
  }

  async function listResetObservations(params: CarpoolListParams = {}): Promise<CarpoolListResponse<CarpoolResetObservation>> {
    const { data } = await apiClient.get<NullableCarpoolListResponse<CarpoolResetObservation>>(url('/admin/carpool/reset-observations'), { params })
    return normalizeListResponse(data)
  }

  async function scanResetObservations(key: string): Promise<CarpoolResetScanResult> {
    const { data } = await apiClient.post<CarpoolResetScanResult>(
      url('/admin/carpool/reset-observations/scan'),
      {},
      { headers: idempotencyHeaders(key) }
    )
    return data
  }

  async function updateUserConcurrency(userId: number, concurrency: number): Promise<CarpoolUserConcurrencyResult> {
    const { data } = await apiClient.put<CarpoolUserConcurrencyResult>(
      url(`/admin/carpool/users/${userId}/concurrency`),
      { concurrency }
    )
    return data
  }

  return {
    listPlans,
    createPlan,
    deletePlan,
    createPlanVersion,
    previewTerm,
    openTerm,
    renewTerm,
    grantBoosts,
    terminateTerm,
    listTerms,
    listCycles,
    listLedger,
    listBillingExceptions,
    reconcileBillingException,
    listPayments,
    addPayment,
    adjustCycle,
    listResetBatches,
    registerResetQualification,
    executeOfficialReset,
    scheduleResetBatch,
    executeResetBatch,
    listResetObservations,
    scanResetObservations,
    updateUserConcurrency,
  }
}

const dualBaseAPI = createCarpoolAdminAPI(3)

export const carpoolAdminAPI = createCarpoolAdminAPI(1)
export const geminiCarpoolAdminAPI = createCarpoolAdminAPI(2)
export const dualCarpoolAdminAPI = {
  ...dualBaseAPI,
  async listDualTerms(params: CarpoolListParams = {}): Promise<CarpoolListResponse<CarpoolDualAdminTerm>> {
    const { data } = await apiClient.get<NullableCarpoolListResponse<CarpoolDualAdminTerm>>(
      '/admin/carpool/dual/terms',
      { params }
    )
    return normalizeListResponse(data)
  },
  async previewDualTerm(userId: number, input: CarpoolDualPreviewRequest): Promise<CarpoolDualPreview> {
    const { data } = await apiClient.post<CarpoolDualPreview>(
      `/admin/users/${userId}/carpool/dual/preview`,
      input
    )
    return data
  },
  async openDualTerm(userId: number, input: CarpoolDualOpenTermRequest, key: string): Promise<CarpoolDualAdminTerm> {
    const { data } = await apiClient.post<CarpoolDualAdminTerm>(
      `/admin/users/${userId}/carpool/dual/terms`,
      input,
      { headers: idempotencyHeaders(key) }
    )
    return data
  },
  async renewDualTerm(dualTermId: number, input: CarpoolDualRenewTermRequest, key: string): Promise<CarpoolDualAdminTerm> {
    const { data } = await apiClient.post<CarpoolDualAdminTerm>(
      `/admin/carpool/dual/terms/${dualTermId}/renew`,
      input,
      { headers: idempotencyHeaders(key) }
    )
    return data
  },
  async terminateDualTerm(dualTermId: number, reason: string, key: string): Promise<CarpoolDualAdminTerm> {
    const { data } = await apiClient.post<CarpoolDualAdminTerm>(
      `/admin/carpool/dual/terms/${dualTermId}/terminate`,
      { reason, effective_at: null },
      { headers: idempotencyHeaders(key) }
    )
    return data
  },
  async listDualPayments(dualTermId: number, params: CarpoolListParams = {}): Promise<CarpoolListResponse<CarpoolPaymentRecord>> {
    const { data } = await apiClient.get<NullableCarpoolListResponse<CarpoolPaymentRecord>>(
      `/admin/carpool/dual/terms/${dualTermId}/payments`,
      { params }
    )
    return normalizeListResponse(data)
  },
  async addDualPayment(dualTermId: number, input: CarpoolPaymentInput, key: string): Promise<CarpoolPaymentRecord> {
    const { data } = await apiClient.post<CarpoolPaymentRecord>(
      `/admin/carpool/dual/terms/${dualTermId}/payments`,
      input,
      { headers: idempotencyHeaders(key) }
    )
    return data
  },
}
export const {
  listPlans,
  createPlan,
  deletePlan,
  createPlanVersion,
  previewTerm,
  openTerm,
  renewTerm,
  grantBoosts,
  terminateTerm,
  listTerms,
  listCycles,
  listLedger,
  listBillingExceptions,
  reconcileBillingException,
  listPayments,
  addPayment,
  adjustCycle,
  listResetBatches,
  registerResetQualification,
  executeOfficialReset,
  scheduleResetBatch,
  executeResetBatch,
  listResetObservations,
  scanResetObservations,
  updateUserConcurrency,
} = carpoolAdminAPI

export default carpoolAdminAPI
