/**
 * Admin API barrel export
 * Centralized exports for all admin API modules
 */

import dashboardAPI from './dashboard'
import usersAPI from './users'
import groupsAPI from './groups'
import accountsAPI from './accounts'
import proxiesAPI from './proxies'
import redeemAPI from './redeem'
import settingsAPI from './settings'
import systemAPI from './system'
import usageAPI from './usage'
import grokAPI from './grok'
import opsAPI from './ops'
import apiKeysAPI from './apiKeys'
import adminPaymentAPI from './payment'
import affiliatesAPI from './affiliates'
import adminComplianceAPI from './compliance'
import modelRegistryAPI from './modelRegistry'

/**
 * Unified admin API object for convenient access
 */
export const adminAPI = {
  dashboard: dashboardAPI,
  models: modelRegistryAPI,
  users: usersAPI,
  groups: groupsAPI,
  accounts: accountsAPI,
  proxies: proxiesAPI,
  redeem: redeemAPI,
  settings: settingsAPI,
  system: systemAPI,
  usage: usageAPI,
  grok: grokAPI,
  ops: opsAPI,
  apiKeys: apiKeysAPI,
  payment: adminPaymentAPI,
  affiliates: affiliatesAPI,
  compliance: adminComplianceAPI
}

export {
  dashboardAPI,
  usersAPI,
  groupsAPI,
  accountsAPI,
  proxiesAPI,
  redeemAPI,
  settingsAPI,
  systemAPI,
  usageAPI,
  grokAPI,
  opsAPI,
  apiKeysAPI,
  adminPaymentAPI,
  affiliatesAPI,
  adminComplianceAPI
}

export default adminAPI

// Re-export types used by components
export type { BalanceHistoryItem } from './users'
