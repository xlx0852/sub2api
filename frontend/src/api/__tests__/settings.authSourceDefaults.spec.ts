import { describe, expect, it } from "vitest";

import {
  appendAuthSourceDefaultsToUpdateRequest,
  buildAuthSourceDefaultsState,
  normalizePlatformQuotasMap,
  sanitizePlatformQuotasMap,
  type UpdateSettingsRequest,
  type DefaultPlatformQuotasMap,
} from "@/api/admin/settings";

/** 全 null 的 6 平台 map，用于断言归一化默认值 */
const allNullQuotas: DefaultPlatformQuotasMap = {
  anthropic: { daily: null, weekly: null, monthly: null },
  openai:    { daily: null, weekly: null, monthly: null },
  gemini:    { daily: null, weekly: null, monthly: null },
  antigravity: { daily: null, weekly: null, monthly: null },
  grok: { daily: null, weekly: null, monthly: null },
  kimi: { daily: null, weekly: null, monthly: null },
}

describe("admin settings auth source defaults helpers", () => {
  it("builds email auth source defaults state from flat settings fields", () => {
    const state = buildAuthSourceDefaultsState({
      auth_source_default_email_balance: 9.5,
      auth_source_default_email_concurrency: 3,
      auth_source_default_email_grant_on_signup: false,
      auth_source_default_email_grant_on_first_bind: true,
    });

    expect(state).toEqual({
      email: {
        balance: 9.5,
        concurrency: 3,
        grant_on_signup: false,
        grant_on_first_bind: true,
        platform_quotas: allNullQuotas,
      },
    });
  });

  it("defaults grant-on-signup to disabled when settings are missing", () => {
    const state = buildAuthSourceDefaultsState({});

    expect(state.email.grant_on_signup).toBe(false);
    expect(Object.keys(state)).toEqual(["email"]);
  });

  it("reads nested platform_quotas from settings into auth source state", () => {
    const state = buildAuthSourceDefaultsState({
      auth_source_default_email_platform_quotas: {
        anthropic: { daily: 10, weekly: 50, monthly: 200 },
        openai:    { daily: null, weekly: null, monthly: null },
      } as DefaultPlatformQuotasMap,
    });

    expect(state.email.platform_quotas.anthropic).toEqual({ daily: 10, weekly: 50, monthly: 200 });
    expect(state.email.platform_quotas.openai).toEqual({ daily: null, weekly: null, monthly: null });
    expect(state.email.platform_quotas.gemini).toEqual({ daily: null, weekly: null, monthly: null });
    expect(state.email.platform_quotas.antigravity).toEqual({ daily: null, weekly: null, monthly: null });
  });

  it("appends email auth source defaults back onto update payload", () => {
    const payload: UpdateSettingsRequest = {
      site_name: "Sub2API",
    };

    appendAuthSourceDefaultsToUpdateRequest(payload, {
      email: {
        balance: 1.25,
        concurrency: 2,
        grant_on_signup: true,
        grant_on_first_bind: false,
        platform_quotas: {},
      },
    });

    expect(payload).toMatchObject({
      site_name: "Sub2API",
      auth_source_default_email_balance: 1.25,
      auth_source_default_email_concurrency: 2,
      auth_source_default_email_grant_on_signup: true,
      auth_source_default_email_grant_on_first_bind: false,
      auth_source_default_email_platform_quotas: allNullQuotas,
    });
    expect((payload as Record<string, unknown>).auth_source_default_linuxdo_balance).toBeUndefined();
  });

  it("appends sanitized nested platform_quotas with non-null values in update payload", () => {
    const payload: UpdateSettingsRequest = {};
    appendAuthSourceDefaultsToUpdateRequest(payload, {
      email: {
        balance: 0,
        concurrency: 5,
        grant_on_signup: false,
        grant_on_first_bind: false,
        platform_quotas: {
          anthropic: { daily: 10, weekly: 50, monthly: 200 },
          openai:    { daily: 0, weekly: null, monthly: null },
        },
      },
    });

    const emailQuotas = (payload as Record<string, unknown>)["auth_source_default_email_platform_quotas"] as DefaultPlatformQuotasMap;
    expect(emailQuotas.anthropic).toEqual({ daily: 10, weekly: 50, monthly: 200 });
    expect(emailQuotas.openai?.daily).toBe(0);
    expect(emailQuotas.gemini).toEqual({ daily: null, weekly: null, monthly: null });
    expect(emailQuotas.antigravity).toEqual({ daily: null, weekly: null, monthly: null });
  });
});

describe("normalizePlatformQuotasMap", () => {
  it("填充缺失的平台为全 null 三档", () => {
    const result = normalizePlatformQuotasMap({ anthropic: { daily: 5, weekly: null, monthly: null } });
    expect(result.anthropic).toEqual({ daily: 5, weekly: null, monthly: null });
    expect(result.openai).toEqual({ daily: null, weekly: null, monthly: null });
    expect(result.gemini).toEqual({ daily: null, weekly: null, monthly: null });
    expect(result.antigravity).toEqual({ daily: null, weekly: null, monthly: null });
    expect(result.grok).toEqual({ daily: null, weekly: null, monthly: null });
    expect(result.kimi).toEqual({ daily: null, weekly: null, monthly: null });
  });

  it("无参数时返回全 6 平台全 null", () => {
    const result = normalizePlatformQuotasMap();
    expect(Object.keys(result)).toHaveLength(6);
    for (const v of Object.values(result)) {
      expect(v).toEqual({ daily: null, weekly: null, monthly: null });
    }
  });

  it("非 number 类型的值归一化为 null", () => {
    const result = normalizePlatformQuotasMap({
      anthropic: { daily: "50" as unknown as number, weekly: undefined as unknown as number, monthly: null },
    });
    expect(result.anthropic).toEqual({ daily: null, weekly: null, monthly: null });
  });
});

describe("sanitizePlatformQuotasMap", () => {
  it("保留合法的正数和零值", () => {
    const result = sanitizePlatformQuotasMap({
      anthropic: { daily: 10.5, weekly: 0, monthly: null },
    });
    expect(result.anthropic?.daily).toBe(10.5);
    expect(result.anthropic?.weekly).toBe(0);
    expect(result.anthropic?.monthly).toBe(null);
  });

  it("空字符串（v-model.number 空输入）清洗为 null", () => {
    const result = sanitizePlatformQuotasMap({
      anthropic: { daily: "" as unknown as number, weekly: null, monthly: null },
    });
    expect(result.anthropic?.daily).toBe(null);
  });

  it("负数清洗为 null", () => {
    const result = sanitizePlatformQuotasMap({
      openai: { daily: -1, weekly: null, monthly: null },
    });
    expect(result.openai?.daily).toBe(null);
  });

  it("NaN/Infinity 清洗为 null", () => {
    const result = sanitizePlatformQuotasMap({
      gemini: { daily: NaN, weekly: Infinity, monthly: null },
    });
    expect(result.gemini?.daily).toBe(null);
    expect(result.gemini?.weekly).toBe(null);
  });

  it("缺失平台填充为全 null", () => {
    const result = sanitizePlatformQuotasMap({});
    expect(Object.keys(result)).toHaveLength(6);
    for (const v of Object.values(result)) {
      expect(v).toEqual({ daily: null, weekly: null, monthly: null });
    }
  });
});
