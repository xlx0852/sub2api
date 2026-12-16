import { shallowMount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { describe, expect, it, vi } from 'vitest'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import { createPickerPlatforms } from '@/features/admin-accounts/form/registry'
import CreateAccountModal from '../CreateAccountModal.vue'

vi.mock('@/api/admin', () => ({
  adminAPI: { settings: { getSettings: vi.fn().mockResolvedValue({}) } }
}))

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key })
}))

describe('CreateAccountModal', () => {
  it('每个供应商按钮都显示对应的平台标志', () => {
    const wrapper = shallowMount(CreateAccountModal, {
      props: { show: true, proxies: [], groups: [] },
      global: {
        plugins: [createPinia()],
        stubs: {
          BaseDialog: { template: '<div><slot /></div>' },
          PlatformIcon: false
        }
      }
    })

    const buttons = wrapper.findAll('[data-tour="account-form-platform"] button')
    const platforms = createPickerPlatforms()
    expect(buttons).toHaveLength(platforms.length)
    const paths = buttons.map((button, index) => {
      const platform = platforms[index]!
      expect(button.text()).toBe(platform.label)
      expect(button.getComponent(PlatformIcon).props('platform')).toBe(platform.id)
      return button.get('svg path').attributes('d')
    })
    expect(new Set(paths).size).toBe(platforms.length)
    wrapper.unmount()
  })
})
