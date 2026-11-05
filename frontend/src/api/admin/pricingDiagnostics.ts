import { apiClient } from '../client'

// 定价解析诊断（openspec: retire-legacy-pricing-layers Phase 2，只读端点）。

export interface PricingLayerReport {
  layer: string
  present: boolean
  skipped?: boolean
  detail?: string
}

export interface PricingResolutionReport {
  model: string
  group_id: number | null
  winning_source: string
  billing_mode: string
  fail_closed: boolean
  model_pricing_source_setting: string
  pipeline_mode: string
  layers: PricingLayerReport[]
}

export interface PricingPriceSummary {
  input_per_mtok?: number
  output_per_mtok?: number
  cache_read_per_mtok?: number
  currency?: string
}

export interface PricingCoverageEntry {
  model: string
  platform: string
  status: string
  has_default_row: boolean
  group_rows: number
  legacy_source: string
  registry_price?: PricingPriceSummary | null
  legacy_price?: PricingPriceSummary | null
  note?: string
}

export interface PricingCoverageAudit {
  generated_at: string
  total_models: number
  summary: Record<string, number>
  entries: PricingCoverageEntry[]
}

export async function describePricingResolution(
  model: string,
  groupID?: number | null,
): Promise<PricingResolutionReport> {
  const params: Record<string, string | number> = { model }
  if (groupID != null) params.group_id = groupID
  const { data } = await apiClient.get<PricingResolutionReport>('/admin/pricing/resolution', { params })
  return data
}

export async function describePricingCoverageAudit(): Promise<PricingCoverageAudit> {
  const { data } = await apiClient.get<PricingCoverageAudit>('/admin/pricing/coverage-audit')
  return data
}

export default {
  describePricingResolution,
  describePricingCoverageAudit,
}
