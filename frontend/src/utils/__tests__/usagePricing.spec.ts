import { describe, expect, it } from 'vitest'
import { resolveAccountCost } from '../usagePricing'

describe('resolveAccountCost', () => {
  it('prefers P0 purchase cost when available and falls back to legacy formula when missing', () => {
    expect(resolveAccountCost({
      total_cost: 10,
      account_rate_multiplier: 1,
      purchase_cost: 2.5,
      purchase_currency: 'USD',
      pricing_currency: 'USD',
    })).toBe(2.5)

    expect(resolveAccountCost({
      total_cost: 10,
      account_rate_multiplier: 1,
      account_stats_cost: 4,
    })).toBe(4)

    expect(resolveAccountCost({
      total_cost: 10,
      account_rate_multiplier: 1.5,
    })).toBe(15)
  })

  it('converts purchase cost into sell-currency basis using the snapshot FX rate', () => {
    expect(resolveAccountCost({
      total_cost: 10,
      account_rate_multiplier: 1,
      purchase_cost: 2,
      purchase_currency: 'USD',
      pricing_currency: 'CNY',
      purchase_fx_rate: 7,
    })).toBe(14)

    expect(resolveAccountCost({
      total_cost: 10,
      account_rate_multiplier: 1,
      purchase_cost: 14,
      purchase_currency: 'CNY',
      pricing_currency: 'USD',
      purchase_fx_rate: 7,
    })).toBe(2)
  })

  it('falls back to legacy formula when FX rate is missing or invalid', () => {
    expect(resolveAccountCost({
      total_cost: 10,
      account_rate_multiplier: 1,
      purchase_cost: 2,
      purchase_currency: 'USD',
      pricing_currency: 'CNY',
    })).toBe(10)

    expect(resolveAccountCost({
      total_cost: 10,
      account_rate_multiplier: 1,
      purchase_cost: 2,
      purchase_currency: 'USD',
      pricing_currency: 'CNY',
      purchase_fx_rate: 0,
    })).toBe(10)
  })
})
