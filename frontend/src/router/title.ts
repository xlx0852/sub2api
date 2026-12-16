import { i18n } from '@/i18n'
import type { RouteLocationNormalizedLoaded } from 'vue-router'

const DEFAULT_SITE_NAME = 'SicTs'
const LEGACY_SITE_NAMES = new Set(['Sub2API'])

function normalizeSiteName(siteName?: string): string {
  const normalized = typeof siteName === 'string' ? siteName.trim() : ''
  return normalized && !LEGACY_SITE_NAMES.has(normalized) ? normalized : DEFAULT_SITE_NAME
}

/**
 * 统一生成页面标题，避免多处写入 document.title 产生覆盖冲突。
 * 优先使用 titleKey 通过 i18n 翻译，fallback 到静态 routeTitle。
 */
export function resolveDocumentTitle(routeTitle: unknown, siteName?: string, titleKey?: string): string {
  const normalizedSiteName = normalizeSiteName(siteName)

  if (typeof titleKey === 'string' && titleKey.trim()) {
    const translated = i18n.global.t(titleKey)
    if (translated && translated !== titleKey) {
      return `${translated} - ${normalizedSiteName}`
    }
  }

  if (typeof routeTitle === 'string' && routeTitle.trim()) {
    return `${routeTitle.trim()} - ${normalizedSiteName}`
  }

  return normalizedSiteName
}

export function resolveRouteDocumentTitle(
  route: Pick<RouteLocationNormalizedLoaded, 'name' | 'params' | 'meta'>,
  siteName: string | undefined,
): string {
  return resolveDocumentTitle(route.meta.title, siteName, route.meta.titleKey as string)
}
