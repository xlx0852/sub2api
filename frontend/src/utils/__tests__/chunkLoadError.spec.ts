import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  isChunkLoadError,
  recoverFromChunkLoadError,
  resolveChunkReloadTarget,
} from '@/utils/chunkLoadError'

describe('chunkLoadError', () => {
  beforeEach(() => {
    sessionStorage.clear()
    window.history.replaceState({}, '', '/')
  })

  it.each([
    'Failed to fetch dynamically imported module: https://example.com/assets/a.js',
    'error loading dynamically imported module: https://example.com/assets/a.js',
    'Importing a module script failed.',
    'Failed to load module script: Expected a JavaScript module script',
    'Loading chunk 42 failed.',
    'Loading CSS chunk 7 failed.',
    'Unable to preload CSS for /assets/app.css',
  ])('recognizes browser chunk error: %s', (message) => {
    expect(isChunkLoadError(new Error(message))).toBe(true)
  })

  it('recognizes ChunkLoadError by name and rejects unrelated errors', () => {
    const chunkError = new Error('anything')
    chunkError.name = 'ChunkLoadError'

    expect(isChunkLoadError(chunkError)).toBe(true)
    expect(isChunkLoadError(new Error('Invalid credentials'))).toBe(false)
    expect(isChunkLoadError(null)).toBe(false)
    expect(isChunkLoadError('Importing a module script failed.')).toBe(false)
  })

  it('reloads the requested target once and guards against reload loops', () => {
    const reload = vi.fn()

    expect(recoverFromChunkLoadError('/admin/accounts', { reload, now: 1000 })).toBe(true)
    expect(reload).toHaveBeenCalledWith('/admin/accounts')

    expect(recoverFromChunkLoadError('/admin/accounts', { reload, now: 5000 })).toBe(false)
    expect(reload).toHaveBeenCalledTimes(1)

    expect(recoverFromChunkLoadError('/admin/accounts', { reload, now: 12001 })).toBe(true)
    expect(reload).toHaveBeenCalledTimes(2)
  })

  it('uses the redirect target when recovering from the login page', () => {
    window.history.replaceState({}, '', '/login?redirect=/admin/accounts')

    expect(resolveChunkReloadTarget('/admin/accounts')).toBe('/admin/accounts')
  })

  it('keeps the requested route when it is not on the login page', () => {
    window.history.replaceState({}, '', '/dashboard')

    expect(resolveChunkReloadTarget('/admin/accounts')).toBe('/admin/accounts')
  })

  it('does not trust off-site redirect query values', () => {
    window.history.replaceState({}, '', '/login?redirect=//evil.example/phish')

    expect(resolveChunkReloadTarget('/admin/accounts')).toBe('/admin/accounts')
  })

  it('falls back to reloading the current document for unsafe targets', () => {
    window.history.replaceState({}, '', '/login?redirect=/admin/accounts')
    const reload = vi.fn()

    expect(recoverFromChunkLoadError('//evil.example/phish', { reload, now: 1000 })).toBe(true)
    expect(reload).toHaveBeenCalledWith(undefined)
  })
})
