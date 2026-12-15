<script setup lang="ts">
/* global __APP_VERSION__, __MIN_BACKEND_VERSION__ */
import { RouterView, useRouter, useRoute } from 'vue-router'
import { onMounted, onBeforeUnmount, watch, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getPublicVersion } from '@/features/public/version'
import { isBackendBelowMin, isFrontendBelowMin } from '@/utils/semver'
import Toast from '@/ui/Toast.vue'
import NavigationProgress from '@/components/common/NavigationProgress.vue'
import AdminComplianceDialog from '@/components/admin/AdminComplianceDialog.vue'
import { resolveRouteDocumentTitle } from '@/router/title'
import { useAppStore, useAuthStore, useAdminComplianceStore, useAdminSettingsStore } from '@/stores'
import { getSetupStatus } from '@/api/setup'

const router = useRouter()
const route = useRoute()
const { t } = useI18n()
const appStore = useAppStore()
const versionSkewWarning = ref('')
const authStore = useAuthStore()
const adminComplianceStore = useAdminComplianceStore()
const adminSettingsStore = useAdminSettingsStore()

function updateDocumentTitle() {
  const customMenuItems = [
    ...(appStore.cachedPublicSettings?.custom_menu_items ?? []),
    ...(authStore.isAdmin ? adminSettingsStore.customMenuItems : []),
  ]
  document.title = resolveRouteDocumentTitle(route, appStore.siteName, customMenuItems)
}

/**
 * Update favicon dynamically
 * @param logoUrl - URL of the logo to use as favicon
 */
function updateFavicon(logoUrl: string) {
  // Find existing favicon link or create new one
  let link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
  if (!link) {
    link = document.createElement('link')
    link.rel = 'icon'
    document.head.appendChild(link)
  }
  link.type = logoUrl.endsWith('.svg') ? 'image/svg+xml' : 'image/x-icon'
  link.href = logoUrl
}

// Watch for site settings changes and update favicon/title
watch(
  () => appStore.siteLogo,
  (newLogo) => {
    if (newLogo) {
      updateFavicon(newLogo)
    }
  },
  { immediate: true }
)

watch(
  [
    () => route.fullPath,
    () => route.meta.title,
    () => route.meta.titleKey,
    () => appStore.siteName,
    () => appStore.cachedPublicSettings?.custom_menu_items,
    () => authStore.isAdmin,
    () => adminSettingsStore.customMenuItems,
  ],
  updateDocumentTitle,
  { deep: true }
)

function onAdminComplianceRequired(event: Event) {
  const detail = (event as CustomEvent<Record<string, string>>).detail || {}
  adminComplianceStore.requireAcknowledgement(detail)
}

watch(
  () => authStore.isAuthenticated,
  (isAuthenticated) => {
    if (isAuthenticated) {
      if (authStore.isAdmin) {
        adminComplianceStore.fetchStatus().catch((error) => {
          console.error('Failed to fetch admin compliance status:', error)
        })
      }
    } else {
      adminComplianceStore.reset()
    }
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  window.removeEventListener('admin-compliance-required', onAdminComplianceRequired)
})

onMounted(async () => {
  window.addEventListener('admin-compliance-required', onAdminComplianceRequired)

  // Check if setup is needed
  try {
    const status = await getSetupStatus()
    if (status.needs_setup && route.path !== '/setup') {
      router.replace('/setup')
      return
    }
  } catch {
    // If setup endpoint fails, assume normal mode and continue
  }

  // Load public settings into appStore (will be cached for other components)
  await appStore.fetchPublicSettings()

  try {
    const info = await getPublicVersion()
    if (isFrontendBelowMin(__APP_VERSION__, info.min_frontend_version)) {
      versionSkewWarning.value = t('version.skewWarning', {
        frontend: __APP_VERSION__ || 'unknown',
        backend: info.version,
        min: info.min_frontend_version
      })
    } else if (isBackendBelowMin(info.version, __MIN_BACKEND_VERSION__)) {
      versionSkewWarning.value = t('version.backendSkewWarning', {
        frontend: __APP_VERSION__ || 'unknown',
        backend: info.version,
        min: __MIN_BACKEND_VERSION__
      })
    }
  } catch {
    // Older backends or network errors must not block console boot.
  }

  // Re-resolve document title now that site settings are available
  updateDocumentTitle()
})
</script>

<template>
  <NavigationProgress />
  <div
    v-if="versionSkewWarning"
    class="border-b border-amber-300 bg-amber-50 px-4 py-2 text-sm text-amber-900 dark:border-amber-700 dark:bg-amber-950 dark:text-amber-100"
    role="alert"
  >
    <div class="mx-auto flex max-w-6xl items-start justify-between gap-3">
      <p>{{ versionSkewWarning }}</p>
      <button
        type="button"
        class="shrink-0 font-medium underline"
        @click="versionSkewWarning = ''"
      >
        {{ t('version.skewDismiss') }}
      </button>
    </div>
  </div>
  <RouterView />
  <Toast />
  <AdminComplianceDialog />
</template>
