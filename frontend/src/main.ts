import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import i18n, { initI18n } from './i18n'
import { useAppStore } from '@/stores/app'
import { isChunkLoadError, recoverFromChunkLoadError, resolveChunkReloadTarget } from '@/utils/chunkLoadError'
import './style.css'

function initThemeClass() {
  const savedTheme = localStorage.getItem('theme')
  // Zen paper theme defaults to light. Dark mode is opt-in and remains persisted.
  const shouldUseDark = savedTheme === 'dark'
  document.documentElement.classList.toggle('dark', shouldUseDark)
}

async function bootstrap() {
  // Vite fires this before rejecting a failed preload; recover before a route
  // component import surfaces the same failure through the router.
  window.addEventListener('vite:preloadError', (event) => {
    if (!isChunkLoadError(event.payload)) return
    if (recoverFromChunkLoadError(resolveChunkReloadTarget())) {
      event.preventDefault()
    }
  })

  // Apply theme class globally before app mount to keep all routes consistent.
  initThemeClass()

  const app = createApp(App)
  const pinia = createPinia()
  app.use(pinia)

  // Initialize settings from injected config BEFORE mounting (prevents flash)
  // This must happen after pinia is installed but before router and i18n
  const appStore = useAppStore()
  appStore.initFromInjectedConfig()

  // Set document title immediately after config is loaded
  if (appStore.siteName && appStore.siteName !== 'Sub2API') {
    document.title = `${appStore.siteName} - AI API Gateway`
  }

  await initI18n()

  app.use(router)
  app.use(i18n)

  // 等待路由器完成初始导航后再挂载，避免竞态条件导致的空白渲染
  await router.isReady()
  app.mount('#app')
}

bootstrap()
