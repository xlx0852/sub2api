import { apiClient } from '../client'

export interface ModelOfficialPrice {
  billing_mode?: string
  currency?: string
  input_price?: number | null
  output_price?: number | null
  cache_write_price?: number | null
  cache_read_price?: number | null
  input_price_priority?: number | null
  output_price_priority?: number | null
  image_output_price?: number | null
  per_request_price?: number | null
}

export interface ModelRegistryEntry {
  id: string
  platform: string
  display_name: string
  family: string
  owned_by: string
  context_window: number | null
  max_context_window: number | null
  max_output_tokens: number | null
  media: Record<string, boolean>
  input_types: string[]
  supports_structured_outputs: boolean
  supports_web_search: boolean
  supports_system_messages: boolean
  is_reasoning: boolean
  supported_reasoning_levels: string[]
  default_reasoning_level: string
  enabled: boolean
  retired: boolean
  is_default_chat: boolean
  is_default_test: boolean
  upstream_id: string
  version: number
  notes: string
  official_price: ModelOfficialPrice | null
  price_row_count: number
}

export interface ModelAliasEntry {
  alias: string
  platform: string
  model_id: string
  kind: string
}

export interface ModelContextTier {
  min: number
  max: number | null
  multiplier: number
}

export interface ModelImageTier {
  tier?: string
  min?: number
  max?: number | null
  price: number
}

export interface ModelPriceRow {
  id: number
  model_id: string
  group_id: number | null
  billing_mode: string
  currency: string
  fx_mode: string
  cost_id: number | null
  fx_rate: number | null
  markup_pct: number
  input_price: number | null
  output_price: number | null
  cache_write_price: number | null
  cache_read_price: number | null
  input_price_priority: number | null
  output_price_priority: number | null
  image_output_price: number | null
  per_request_price: number | null
  context_tiers?: ModelContextTier[]
  image_tiers?: ModelImageTier[]
  price_mode: 'official' | 'manual'
  price_multiplier: number
  enabled: boolean
  version: number
}

export interface AllModelPriceRow extends ModelPriceRow {
  group_name: string
  model_platform: string
  model_display: string
  model_family: string
  model_enabled: boolean
  model_retired: boolean
  model_context_window: number | null
  model_official_price: ModelOfficialPrice | null
}

export interface ModelPriceUpsertPayload {
  group_id: number | null
  billing_mode?: string
  currency: string
  fx_mode: string
  cost_id?: number | null
  fx_rate?: number | null
  markup_pct?: number
  input_price?: number | null
  output_price?: number | null
  cache_read_price?: number | null
  cache_write_price?: number | null
  input_price_priority?: number | null
  output_price_priority?: number | null
  image_output_price?: number | null
  per_request_price?: number | null
  context_tiers?: ModelContextTier[] | null
  image_tiers?: ModelImageTier[] | null
  price_mode?: 'official' | 'manual'
  price_multiplier?: number
}

export async function listModels(params?: { platform?: string; search?: string }): Promise<ModelRegistryEntry[]> {
  const { data } = await apiClient.get<{ items: ModelRegistryEntry[] }>('/admin/models', { params })
  return data.items || []
}

export async function upsertModel(entry: Partial<ModelRegistryEntry> & { id: string; platform: string }): Promise<void> {
  await apiClient.put('/admin/models', entry)
}

export async function listModelAliases(modelID: string): Promise<ModelAliasEntry[]> {
  const { data } = await apiClient.get<{ items: ModelAliasEntry[] }>(`/admin/models/${encodeURIComponent(modelID)}/aliases`)
  return data.items || []
}

export async function replaceModelAliases(
  modelID: string,
  aliases: { alias: string; platform: string; kind: string }[],
): Promise<void> {
  await apiClient.put(`/admin/models/${encodeURIComponent(modelID)}/aliases`, { aliases })
}

export async function listModelPrices(modelID: string): Promise<ModelPriceRow[]> {
  const { data } = await apiClient.get<{ items: ModelPriceRow[] }>(`/admin/models/${encodeURIComponent(modelID)}/prices`)
  return data.items || []
}

export async function listAllModelPrices(params?: { search?: string; group_id?: number }): Promise<AllModelPriceRow[]> {
  const { data } = await apiClient.get<{ items: AllModelPriceRow[] }>('/admin/model-prices', { params })
  return data.items || []
}

export async function upsertModelPrice(modelID: string, row: ModelPriceUpsertPayload): Promise<void> {
  await apiClient.put(`/admin/models/${encodeURIComponent(modelID)}/price`, row)
}

export async function deleteModelPrice(modelID: string, groupID: number | null): Promise<void> {
  await apiClient.delete(`/admin/models/${encodeURIComponent(modelID)}/price`, {
    params: groupID == null ? {} : { group_id: groupID },
  })
}

export async function deleteModel(modelID: string): Promise<void> {
  await apiClient.delete(`/admin/models/${encodeURIComponent(modelID)}`)
}

export default {
  listModels,
  upsertModel,
  listModelAliases,
  replaceModelAliases,
  listModelPrices,
  listAllModelPrices,
  upsertModelPrice,
  deleteModelPrice,
  deleteModel,
}
