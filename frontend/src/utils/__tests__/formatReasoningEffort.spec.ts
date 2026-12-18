import { describe, expect, it } from 'vitest'
import { formatReasoningEffort } from '../format'

describe('formatReasoningEffort', () => {
  it('preserves every real effort level', () => {
    expect(formatReasoningEffort('none')).toBe('None')
    expect(formatReasoningEffort('minimal')).toBe('Minimal')
    expect(formatReasoningEffort('low')).toBe('Low')
    expect(formatReasoningEffort('medium')).toBe('Medium')
    expect(formatReasoningEffort('high')).toBe('High')
    expect(formatReasoningEffort('xhigh')).toBe('XHigh')
    expect(formatReasoningEffort('extrahigh')).toBe('XHigh')
    expect(formatReasoningEffort('max')).toBe('Max')
    expect(formatReasoningEffort('ultra')).toBe('Ultra')
  })

  it('normalizes spelling variants without folding levels', () => {
    expect(formatReasoningEffort('X-HIGH')).toBe('XHigh')
    expect(formatReasoningEffort(' MAX ')).toBe('Max')
  })

  it('returns a dash only for empty values', () => {
    expect(formatReasoningEffort(null)).toBe('-')
    expect(formatReasoningEffort(undefined)).toBe('-')
    expect(formatReasoningEffort('')).toBe('-')
  })
})
