export const TOKENS_PER_MILLION = 1_000_000

interface TokenPriceFormatOptions {
  fractionDigits?: number
  withCurrencySymbol?: boolean
  currency?: string | null
  emptyValue?: string
}

export function normalizePricingCurrency(value: string | null | undefined): 'USD' | 'CNY' {
  return String(value || '').trim().toUpperCase() === 'CNY' ? 'CNY' : 'USD'
}

export function pricingCurrencySymbol(value: string | null | undefined): '$' | '¥' {
  return normalizePricingCurrency(value) === 'CNY' ? '¥' : '$'
}

export function formatPricingAmount(
  value: number | null | undefined,
  currency: string | null | undefined,
  fractionDigits = 6,
): string {
  const amount = typeof value === 'number' && Number.isFinite(value) ? value : 0
  return `${pricingCurrencySymbol(currency)}${amount.toFixed(fractionDigits)}`
}

function isFiniteNumber(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value)
}

export function calculateTokenUnitPrice(
  cost: number | null | undefined,
  tokens: number | null | undefined
): number | null {
  if (!isFiniteNumber(cost) || !isFiniteNumber(tokens) || tokens <= 0) {
    return null
  }

  return cost / tokens
}

export function calculateTokenPricePerMillion(
  cost: number | null | undefined,
  tokens: number | null | undefined
): number | null {
  const unitPrice = calculateTokenUnitPrice(cost, tokens)
  if (unitPrice == null) {
    return null
  }

  return unitPrice * TOKENS_PER_MILLION
}

export function formatTokenPricePerMillion(
  cost: number | null | undefined,
  tokens: number | null | undefined,
  options: TokenPriceFormatOptions = {}
): string {
  const pricePerMillion = calculateTokenPricePerMillion(cost, tokens)
  if (pricePerMillion == null) {
    return options.emptyValue ?? '-'
  }

  const fractionDigits = options.fractionDigits ?? 4
  const formatted = pricePerMillion.toFixed(fractionDigits)
  return options.withCurrencySymbol == false
    ? formatted
    : `${pricingCurrencySymbol(options.currency)}${formatted}`
}

/** 账号口径成本（售价币种）：有采购成本快照时使用采购成本层结果，缺失/无法换算时回退旧公式。 */
export function resolveAccountCost(row: {
  total_cost?: number | null
  actual_cost?: number | null
  account_stats_cost?: number | null
  account_rate_multiplier?: number | null
  purchase_cost?: number | null
  purchase_currency?: string | null
  pricing_currency?: string | null
  purchase_fx_rate?: number | null
}): number {
  if (row.purchase_cost != null && Number.isFinite(row.purchase_cost)) {
    const purchaseCurrency = row.purchase_currency ? normalizePricingCurrency(row.purchase_currency) : null
    const pricingCurrency = normalizePricingCurrency(row.pricing_currency)
    if (!purchaseCurrency || purchaseCurrency === pricingCurrency) {
      return row.purchase_cost
    }
    const rate = row.purchase_fx_rate
    if (rate != null && Number.isFinite(rate) && rate > 0) {
      const converted = pricingCurrency === 'CNY' ? row.purchase_cost * rate : row.purchase_cost / rate
      if (Number.isFinite(converted)) {
        return converted
      }
    }
  }
  const base = row.account_stats_cost != null ? row.account_stats_cost : (row.total_cost ?? 0)
  const result = base * (row.account_rate_multiplier ?? 1)
  return Number.isFinite(result) ? result : 0
}
