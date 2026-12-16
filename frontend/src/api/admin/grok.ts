/**
 * Admin Grok/xAI API endpoints
 * Handles xAI account quota operations for administrators.
 */

import { apiClient } from '../client'

export interface GrokQuotaWindow {
  limit?: number | null
  remaining?: number | null
  reset_unix?: number | null
  reset_at?: string | null
}

export interface GrokQuotaSnapshot {
  requests?: GrokQuotaWindow | null
  tokens?: GrokQuotaWindow | null
  retry_after_seconds?: number | null
  subscription_tier?: string
  entitlement_status?: string
  status_code?: number
  headers?: Record<string, string>
  headers_observed: boolean
  observation_source?: string
  last_probe_at?: string
  last_headers_seen_at?: string
  updated_at: string
}

/** Official SuperGrok billing snapshot from cli-chat-proxy /v1/billing (CPAMC-compatible). */
export interface GrokBillingProductUsage {
  product: string
  usage_percent?: number | null
}

export interface GrokBillingSnapshot {
  period_type?: string
  usage_percent?: number | null
  period_start?: string
  period_end?: string
  product_usage?: GrokBillingProductUsage[]
  monthly_limit_cents?: number | null
  used_cents?: number | null
  included_used_cents?: number | null
  on_demand_cap_cents?: number | null
  on_demand_used_cents?: number | null
  on_demand_used_percent?: number | null
  billing_period_start?: string
  billing_period_end?: string
  used_percent?: number | null
  plan?: string
  status_code?: number
  fetched_at?: string
  source?: string
}

export interface GrokQuotaProbeResult {
  source: 'billing_probe' | 'active_probe' | string
  billing?: GrokBillingSnapshot | null
  snapshot?: GrokQuotaSnapshot | null
  status_code?: number
  headers_observed: boolean
  reset_supported: boolean
  fetched_at: number
}

export interface GrokQuotaResetResult {
  supported: boolean
  code: string
  message: string
}




export async function queryQuota(id: number): Promise<GrokQuotaProbeResult> {
  const { data } = await apiClient.get<GrokQuotaProbeResult>(`/admin/grok/accounts/${id}/quota`)
  return data
}

export async function resetQuota(id: number): Promise<GrokQuotaResetResult> {
  const { data } = await apiClient.post<GrokQuotaResetResult>(`/admin/grok/accounts/${id}/reset-quota`)
  return data
}

export default { queryQuota, resetQuota }
