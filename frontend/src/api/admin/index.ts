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
import antigravityAPI from './antigravity'
import grokAPI from './grok'
import kimiAPI from './kimi'
import opsAPI from './ops'
import apiKeysAPI from './apiKeys'
import scheduledTestsAPI from './scheduledTests'
import channelsAPI from './channels'
import adminPaymentAPI from './payment'
import affiliatesAPI from './affiliates'
import adminComplianceAPI from './compliance'
import deviceOAuthAPI from './deviceOAuth'
import modelRegistryAPI from './modelRegistry'
import pricingDiagnosticsAPI from './pricingDiagnostics'

/**
 * Unified admin API object for convenient access
 */
export const adminAPI = {
  dashboard: dashboardAPI,
  models: modelRegistryAPI,
  pricingDiagnostics: pricingDiagnosticsAPI,
  users: usersAPI,
  groups: groupsAPI,
  accounts: accountsAPI,
  proxies: proxiesAPI,
  redeem: redeemAPI,
  settings: settingsAPI,
  system: systemAPI,
  usage: usageAPI,
  antigravity: antigravityAPI,
  grok: grokAPI,
  kimi: kimiAPI,
  ops: opsAPI,
  apiKeys: apiKeysAPI,
  scheduledTests: scheduledTestsAPI,
  channels: channelsAPI,
  payment: adminPaymentAPI,
  affiliates: affiliatesAPI,
  compliance: adminComplianceAPI,
  deviceOAuth: deviceOAuthAPI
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
  antigravityAPI,
  grokAPI,
  kimiAPI,
  opsAPI,
  apiKeysAPI,
  scheduledTestsAPI,
  channelsAPI,
  adminPaymentAPI,
  affiliatesAPI,
  adminComplianceAPI,
  deviceOAuthAPI
}

export default adminAPI

// Re-export types used by components
export type { BalanceHistoryItem } from './users'
export type {
  DeviceAuthorization,
  DeviceAuthorizationStatus,
  DeviceCreateAccountRequest,
  DeviceOAuthProvider
} from './deviceOAuth'
