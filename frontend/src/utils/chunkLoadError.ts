/**
 * Dynamic-import failures after a frontend release switch.
 *
 * Browsers report the same failure differently:
 * - Chromium: "Failed to fetch dynamically imported module: ..."
 * - Firefox: "error loading dynamically imported module: ..."
 * - Safari: "Importing a module script failed."
 *
 * Vite also reports CSS preload failures and chunk errors.
 */
const CHUNK_ERROR_PATTERNS = [
  /Failed to fetch dynamically imported module/i,
  /error loading dynamically imported module/i,
  /Importing a module script failed/i,
  /Failed to load module script/i,
  /Loading (?:CSS )?chunk/i,
  /Unable to preload CSS/i,
]

const CHUNK_RELOAD_KEY = 'chunk_reload_attempted'
const CHUNK_RELOAD_COOLDOWN_MS = 10_000

export function isChunkLoadError(error: unknown): boolean {
  if (!error || typeof error !== 'object') return false

  const candidate = error as { name?: unknown; message?: unknown }
  if (candidate.name === 'ChunkLoadError') return true
  if (typeof candidate.message !== 'string') return false

  return CHUNK_ERROR_PATTERNS.some((pattern) => pattern.test(candidate.message as string))
}

function isSafeInAppPath(path: string): boolean {
  return path.startsWith('/') && !path.startsWith('//') && !path.includes('\\')
}

/**
 * Resolve the in-app destination to use when recovering a failed navigation.
 * On /login?redirect=..., prefer the redirect target so an authenticated user
 * does not reload back into the stale login page.
 */
export function resolveChunkReloadTarget(requestedPath?: string): string {
  const { pathname, search, hash } = window.location
  const current = pathname + search + hash
  const requested = requestedPath || current

  if (pathname === '/login') {
    const redirect = new URLSearchParams(search).get('redirect')
    if (redirect && isSafeInAppPath(redirect)) {
      return redirect
    }
  }

  return isSafeInAppPath(requested) ? requested : current
}

type ChunkRecoveryOptions = {
  reload?: (target?: string) => void
  now?: number
}

function defaultReload(target?: string): void {
  if (target) {
    window.location.assign(target)
  } else {
    window.location.reload()
  }
}

/**
 * Reload once after a chunk failure so the browser fetches the new index.html
 * and its current asset hashes. The sessionStorage guard prevents reload loops
 * when the deployment itself is broken.
 */
export function recoverFromChunkLoadError(
  target?: string,
  options: ChunkRecoveryOptions = {},
): boolean {
  const now = options.now ?? Date.now()
  const lastReload = Number(sessionStorage.getItem(CHUNK_RELOAD_KEY) || 0)

  if (lastReload && now - lastReload <= CHUNK_RELOAD_COOLDOWN_MS) {
    console.error('Chunk load error persists after reload. Please clear browser cache.')
    return false
  }

  sessionStorage.setItem(CHUNK_RELOAD_KEY, String(now))
  console.warn('Chunk load error detected, loading the latest version...')
  const safeTarget = target && isSafeInAppPath(target) ? target : undefined
  ;(options.reload ?? defaultReload)(safeTarget)
  return true
}
