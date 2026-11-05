/**
 * API Keys management endpoints
 * Handles CRUD operations for user API keys
 */

import { controlPlaneRequest } from '@/api/generated/request'
import type { ApiKey, CreateApiKeyRequest, UpdateApiKeyRequest, PaginatedResponse } from '@/types'

/**
 * List all API keys for current user
 * @param page - Page number (default: 1)
 * @param pageSize - Items per page (default: 10)
 * @param filters - Optional filter parameters
 * @param options - Optional request options
 * @returns Paginated list of API keys
 */
export async function list(
  page: number = 1,
  pageSize: number = 10,
  filters?: {
    search?: string
    status?: string
    group_id?: number | string
    sort_by?: string
    sort_order?: 'asc' | 'desc'
  },
  options?: {
    signal?: AbortSignal
  }
): Promise<PaginatedResponse<ApiKey>> {
  const { data } = await controlPlaneRequest<
    '/api/v1/keys',
    'get',
    PaginatedResponse<ApiKey>
  >('get', '/api/v1/keys', {
    query: { page, page_size: pageSize, ...filters },
    signal: options?.signal
  })
  return data
}

/**
 * Get API key by ID
 * @param id - API key ID
 * @returns API key details
 */
export async function getById(id: number): Promise<ApiKey> {
  const { data } = await controlPlaneRequest<'/api/v1/keys/{id}', 'get', ApiKey>(
    'get',
    '/api/v1/keys/{id}',
    { pathParams: { id } }
  )
  return data
}

/**
 * Create new API key
 * @param name - Key name
 * @param groupId - Optional group ID
 * @param customKey - Optional custom key value
 * @param ipWhitelist - Optional IP whitelist
 * @param ipBlacklist - Optional IP blacklist
 * @param quota - Optional quota limit in USD (0 = unlimited)
 * @param expiresInDays - Optional days until expiry (undefined = never expires)
 * @param rateLimitData - Optional rate limit fields
 * @returns Created API key
 */
export async function create(
  name: string,
  groupId?: number | null,
  customKey?: string,
  ipWhitelist?: string[],
  ipBlacklist?: string[],
  quota?: number,
  expiresInDays?: number,
  rateLimitData?: { rate_limit_5h?: number; rate_limit_1d?: number; rate_limit_7d?: number },
  forceOpenAIFast?: boolean
): Promise<ApiKey> {
  const payload: CreateApiKeyRequest = { name }
  if (groupId !== undefined) {
    payload.group_id = groupId
  }
  if (customKey) {
    payload.custom_key = customKey
  }
  if (ipWhitelist && ipWhitelist.length > 0) {
    payload.ip_whitelist = ipWhitelist
  }
  if (ipBlacklist && ipBlacklist.length > 0) {
    payload.ip_blacklist = ipBlacklist
  }
  if (quota !== undefined && quota > 0) {
    payload.quota = quota
  }
  if (expiresInDays !== undefined && expiresInDays > 0) {
    payload.expires_in_days = expiresInDays
  }
  if (rateLimitData?.rate_limit_5h && rateLimitData.rate_limit_5h > 0) {
    payload.rate_limit_5h = rateLimitData.rate_limit_5h
  }
  if (rateLimitData?.rate_limit_1d && rateLimitData.rate_limit_1d > 0) {
    payload.rate_limit_1d = rateLimitData.rate_limit_1d
  }
  if (rateLimitData?.rate_limit_7d && rateLimitData.rate_limit_7d > 0) {
    payload.rate_limit_7d = rateLimitData.rate_limit_7d
  }
  if (forceOpenAIFast) {
    payload.force_openai_fast = true
  }

  const { data } = await controlPlaneRequest<'/api/v1/keys', 'post', ApiKey>(
    'post',
    '/api/v1/keys',
    { body: payload }
  )
  return data
}

/**
 * Update API key
 * @param id - API key ID
 * @param updates - Fields to update
 * @returns Updated API key
 */
export async function update(id: number, updates: UpdateApiKeyRequest): Promise<ApiKey> {
  const { data } = await controlPlaneRequest<'/api/v1/keys/{id}', 'put', ApiKey>(
    'put',
    '/api/v1/keys/{id}',
    { pathParams: { id }, body: updates }
  )
  return data
}

/**
 * Delete API key
 * @param id - API key ID
 * @returns Success confirmation
 */
export async function deleteKey(id: number): Promise<{ message: string }> {
  const { data } = await controlPlaneRequest<
    '/api/v1/keys/{id}',
    'delete',
    { message: string }
  >('delete', '/api/v1/keys/{id}', { pathParams: { id } })
  return data
}

/**
 * Toggle API key status (active/inactive)
 * @param id - API key ID
 * @param status - New status
 * @returns Updated API key
 */
export async function toggleStatus(id: number, status: 'active' | 'inactive'): Promise<ApiKey> {
  return update(id, { status })
}

export interface KeyAvailableModels {
  models: string[]
  platform: string
  group_id: number | null
}

/**
 * Models this key can actually call.
 *
 * Resolved server-side with the same logic as the gateway GET /v1/models for the key's
 * group, so what the user sees in the panel is exactly what their client will get.
 */
export async function getAvailableModels(id: number): Promise<KeyAvailableModels> {
  const { data } = await controlPlaneRequest<
    '/api/v1/keys/{id}/models',
    'get',
    KeyAvailableModels
  >('get', '/api/v1/keys/{id}/models', { pathParams: { id } })
  return data
}

export const keysAPI = {
  list,
  getById,
  getAvailableModels,
  create,
  update,
  delete: deleteKey,
  toggleStatus
}

export default keysAPI
