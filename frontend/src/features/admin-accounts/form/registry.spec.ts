import { describe, expect, it } from 'vitest'
import {
  ACCOUNT_PLATFORM_REGISTRY,
  createPickerPlatforms,
  isFieldVisible,
  isHeaderOverridePlatform,
  platformAPIKeyConfig,
  platformCategories,
  platformCategoryPicker,
  platformsShareField,
  platformSupportsType
} from './registry'

describe('account form registry', () => {
  it('lists every supported platform once', () => {
    expect(ACCOUNT_PLATFORM_REGISTRY.map((item) => item.id)).toEqual([
      'anthropic',
      'openai',
      'antigravity',
      'grok',
      'kimi',
      'gemini',
      'typesafe'
    ])
  })

  it('keeps the create picker aligned with the current CreateAccountModal buttons', () => {
    // antigravity 平台已下线，不再出现在创建器
    expect(createPickerPlatforms().map((item) => item.id)).toEqual([
      'anthropic',
      'openai',
      'grok',
      'gemini',
      'typesafe'
    ])
  })

  it('exposes platform types and header-override eligibility for all three modals', () => {
    expect(platformCategories('anthropic')).not.toContain('bedrock')
    expect(platformCategories('anthropic')).toEqual(['apikey'])
    expect(platformSupportsType('anthropic', 'oauth')).toBe(false)
    expect(platformSupportsType('anthropic', 'setup-token')).toBe(false)
    expect(platformSupportsType('anthropic', 'apikey')).toBe(true)
    expect(platformSupportsType('anthropic', 'bedrock')).toBe(false)
    expect(platformSupportsType('openai', 'apikey')).toBe(true)
    expect(platformSupportsType('kimi', 'oauth')).toBe(false)
    expect(platformSupportsType('kimi', 'apikey')).toBe(true)
    expect(platformSupportsType('openai', 'oauth')).toBe(false)
    expect(platformSupportsType('grok', 'oauth')).toBe(false)
    expect(isHeaderOverridePlatform('anthropic')).toBe(true)
    expect(isHeaderOverridePlatform('openai')).toBe(true)
    expect(isHeaderOverridePlatform('gemini')).toBe(false)
    expect(isFieldVisible('antigravityProjectId', { platform: 'antigravity' })).toBe(true)
    expect(isFieldVisible('antigravityProjectId', { platform: 'openai' })).toBe(false)
  })

  it('drives every platform subtype block from registry with Gemini and TypeSafe exposed in the create picker', () => {
    expect(platformCategoryPicker('anthropic')?.options.map((item) => item.id)).toEqual([
      'apikey'
    ])
    // 只剩单一类别时不应再出现可点击的选择器
    expect(platformCategoryPicker('anthropic')?.model).toBe('none')
    expect(platformCategoryPicker('openai')?.model).toBe('none')
    expect(platformCategoryPicker('openai')?.options.map((item) => item.id)).toEqual(['apikey'])
    expect(platformCategoryPicker('grok')?.model).toBe('none')
    expect(platformCategoryPicker('grok')?.options.map((item) => item.id)).toEqual(['apikey'])
    expect(platformCategoryPicker('kimi')?.model).toBe('none')
    expect(platformCategoryPicker('kimi')?.options).toEqual([])
    expect(platformCategoryPicker('antigravity')?.model).toBe('antigravityAccountType')
    // Gemini OAuth/Code Assist 已退役，只剩 API Key 原生协议供给。
    expect(platformCategoryPicker('gemini')?.options.map((item) => item.id)).toEqual([
      'apikey'
    ])
    expect(platformCategoryPicker('anthropic')?.options.some((item) => item.id === 'service_account')).toBe(false)
    expect(platformCategoryPicker('gemini')?.options.some((item) => item.id === 'service_account')).toBe(false)
    expect(platformCategoryPicker('anthropic')?.layoutClass).toBe('grid-cols-1')
    expect(platformCategoryPicker('gemini')?.layoutClass).toBe('grid-cols-1')
    expect(createPickerPlatforms().some((item) => item.id === 'gemini')).toBe(true)
    expect(createPickerPlatforms().some((item) => item.id === 'typesafe')).toBe(true)
  })

  it('requires every selected platform to share a field', () => {
    expect(platformsShareField(['anthropic', 'openai'], 'headerOverride')).toBe(true)
    // anthropic APIKey 账号（含 Mirasim 中转）仍依赖该开关展示 models 页的模型限制面板
    expect(isFieldVisible('oauthModelRestriction', { platform: 'anthropic' })).toBe(true)
    expect(platformsShareField(['anthropic', 'gemini'], 'headerOverride')).toBe(false)
    expect(platformsShareField(['antigravity'], 'antigravityProjectId')).toBe(true)
    expect(platformsShareField([], 'headerOverride')).toBe(false)
  })

  it('centralizes platform blocks and API key presentation metadata', () => {
    expect(isFieldVisible('vertexServiceAccount', { platform: 'gemini' })).toBe(false)
    expect(isFieldVisible('vertexServiceAccount', { platform: 'anthropic' })).toBe(false)
    expect(isFieldVisible('upstreamCredentials', { platform: 'antigravity' })).toBe(true)
    expect(isFieldVisible('oauthModelRestriction', { platform: 'antigravity' })).toBe(false)
    expect(platformsShareField(['openai'], 'openAIAdvanced')).toBe(true)
    expect(platformsShareField(['openai', 'grok'], 'openAIAdvanced')).toBe(false)
    expect(platformAPIKeyConfig('grok')).toMatchObject({
      baseUrl: 'https://api.x.ai/v1',
      placeholder: 'xai-...'
    })
  })
})
