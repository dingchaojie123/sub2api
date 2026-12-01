import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const getGroupLineRoutes = vi.fn()
const setGroupLineRoute = vi.fn()
const getLineRoutesSwitch = vi.fn()
const setLineRoutesSwitch = vi.fn()
const showError = vi.fn()
const showSuccess = vi.fn()

vi.mock('@/api/admin', () => ({
  adminAPI: {
    groups: {
      getGroupLineRoutes: (...args: unknown[]) => getGroupLineRoutes(...args),
      setGroupLineRoute: (...args: unknown[]) => setGroupLineRoute(...args),
      getLineRoutesSwitch: (...args: unknown[]) => getLineRoutesSwitch(...args),
      setLineRoutesSwitch: (...args: unknown[]) => setLineRoutesSwitch(...args),
    },
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError, showSuccess }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

import GroupLineRoutesModal from '../GroupLineRoutesModal.vue'

const BaseDialogStub = {
  name: 'BaseDialog',
  props: ['show'],
  template: '<div v-if="show"><slot /><slot name="footer" /></div>',
}

const W = 'Seedance2.5--720p--pro--按次--W'
const HH = 'Seedance2.5--720p--满参稳定--按次--HH'

const group = { id: 7, name: 'TT---Seedance--【GY专用】', platform: 'seedance-hub' } as const

const lines = (target = '', targetAccounts = 0) => [
  {
    line_name: W,
    platform: 'miaowu-seedance',
    version: '2.5',
    billing: 'per_request',
    hidden: false,
    accounts: 1,
    target_line_name: target,
    target_accounts: targetAccounts,
    candidates: [{ line_name: HH, platform: 'huahuo-seedance', accounts: 1 }],
  },
  {
    line_name: HH,
    platform: 'huahuo-seedance',
    version: '2.5',
    billing: 'per_request',
    hidden: false,
    accounts: 1,
    target_line_name: '',
    target_accounts: 0,
    candidates: [{ line_name: W, platform: 'miaowu-seedance', accounts: 1 }],
  },
]

const mountModal = async () => {
  const wrapper = mount(GroupLineRoutesModal, {
    props: { show: false, group: group as never },
    global: { stubs: { BaseDialog: BaseDialogStub } },
  })
  await wrapper.setProps({ show: true })
  await flushPromises()
  return wrapper
}

describe('GroupLineRoutesModal', () => {
  beforeEach(() => {
    getGroupLineRoutes.mockReset()
    setGroupLineRoute.mockReset()
    getLineRoutesSwitch.mockReset()
    getLineRoutesSwitch.mockResolvedValue(true)
    setLineRoutesSwitch.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
  })

  it('lists the lines of the group and loads them when opened', async () => {
    getGroupLineRoutes.mockResolvedValue(lines())
    const wrapper = await mountModal()

    expect(getGroupLineRoutes).toHaveBeenCalledWith(7)
    const rows = wrapper.findAll('[data-testid="line-route-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain(W)
    expect(rows[1].text()).toContain(HH)
  })

  it('saves nothing until a different target is chosen, then saves the choice', async () => {
    getGroupLineRoutes.mockResolvedValue(lines())
    setGroupLineRoute.mockResolvedValue(lines(HH, 1))
    const wrapper = await mountModal()

    const save = wrapper.findAll('[data-testid="line-route-save"]')[0]
    expect(save.attributes('disabled')).toBeDefined()

    await wrapper.findAll('[data-testid="line-route-select"]')[0].setValue(HH)
    expect(save.attributes('disabled')).toBeUndefined()

    await save.trigger('click')
    await flushPromises()

    expect(setGroupLineRoute).toHaveBeenCalledWith(7, W, HH, '', 0)
    expect(showSuccess).toHaveBeenCalledWith('admin.groups.lineRoutesSaved')
  })

  it('saves a short rule on its own: short requests go to the chosen line, line 1 stays the line itself', async () => {
    getGroupLineRoutes.mockResolvedValue(lines())
    const saved = lines()
    Object.assign(saved[0], { short_target_line_name: HH, short_target_accounts: 1, max_duration_seconds: 15 })
    setGroupLineRoute.mockResolvedValue(saved)
    const wrapper = await mountModal()

    const save = wrapper.findAll('[data-testid="line-route-save"]')[0]
    await wrapper.findAll('[data-testid="line-route-short-select"]')[0].setValue(HH)

    // A short target needs its seconds: until they are typed the row cannot be saved.
    expect(wrapper.find('[data-testid="line-route-max-invalid"]').exists()).toBe(true)
    expect(save.attributes('disabled')).toBeDefined()

    await wrapper.find('[data-testid="line-route-max-input"]').setValue('15')
    expect(wrapper.find('[data-testid="line-route-max-invalid"]').exists()).toBe(false)
    expect(save.attributes('disabled')).toBeUndefined()

    await save.trigger('click')
    await flushPromises()

    expect(setGroupLineRoute).toHaveBeenCalledWith(7, W, '', HH, 15)
    expect(wrapper.find('[data-testid="line-route-max-badge"]').text()).toContain('admin.groups.lineRoutesMaxBadge')
    expect((wrapper.find('[data-testid="line-route-max-input"]').element as HTMLInputElement).value).toBe('15')
    expect((wrapper.findAll('[data-testid="line-route-short-select"]')[0].element as HTMLSelectElement).value).toBe(HH)
  })

  it('saves both targets together', async () => {
    const FLASH = 'Seedance2.5--480p/720p--flash--按次--W'
    const withTwo = lines()
    withTwo[0].candidates = [
      { line_name: HH, platform: 'huahuo-seedance', accounts: 1 },
      { line_name: FLASH, platform: 'miaowu-seedance', accounts: 1 },
    ]
    getGroupLineRoutes.mockResolvedValue(withTwo)
    setGroupLineRoute.mockResolvedValue(withTwo)
    const wrapper = await mountModal()

    await wrapper.findAll('[data-testid="line-route-select"]')[0].setValue(FLASH)
    await wrapper.findAll('[data-testid="line-route-short-select"]')[0].setValue(HH)
    await wrapper.find('[data-testid="line-route-max-input"]').setValue('15')
    await wrapper.findAll('[data-testid="line-route-save"]')[0].trigger('click')
    await flushPromises()

    expect(setGroupLineRoute).toHaveBeenCalledWith(7, W, FLASH, HH, 15)
  })

  it('treats a changed short target or limit on an existing rule as an unsaved change', async () => {
    const withRule = lines()
    Object.assign(withRule[0], { short_target_line_name: HH, short_target_accounts: 1, max_duration_seconds: 15 })
    getGroupLineRoutes.mockResolvedValue(withRule)
    setGroupLineRoute.mockResolvedValue(lines())
    const wrapper = await mountModal()

    const save = wrapper.findAll('[data-testid="line-route-save"]')[0]
    expect(save.attributes('disabled')).toBeDefined()

    await wrapper.find('[data-testid="line-route-max-input"]').setValue('16')
    expect(save.attributes('disabled')).toBeUndefined()
    await wrapper.find('[data-testid="line-route-max-input"]').setValue('15')
    expect(save.attributes('disabled')).toBeDefined()

    // Removing the short target removes the rule, whatever is left in the seconds box.
    await wrapper.findAll('[data-testid="line-route-short-select"]')[0].setValue('')
    expect(save.attributes('disabled')).toBeUndefined()
    await save.trigger('click')
    await flushPromises()
    expect(setGroupLineRoute).toHaveBeenCalledWith(7, W, '', '', 0)
  })

  it('refuses seconds that are not a whole number of 1-600 once a short target is chosen', async () => {
    getGroupLineRoutes.mockResolvedValue(lines())
    const wrapper = await mountModal()

    await wrapper.findAll('[data-testid="line-route-short-select"]')[0].setValue(HH)
    for (const bad of ['', '0', '601', '1.5', '-3']) {
      await wrapper.find('[data-testid="line-route-max-input"]').setValue(bad)
      expect(wrapper.find('[data-testid="line-route-max-invalid"]').exists()).toBe(true)
      expect(wrapper.findAll('[data-testid="line-route-save"]')[0].attributes('disabled')).toBeDefined()
    }
    expect(setGroupLineRoute).not.toHaveBeenCalled()

    // Without a short target the seconds box means nothing and is not checked.
    await wrapper.findAll('[data-testid="line-route-short-select"]')[0].setValue('')
    await wrapper.find('[data-testid="line-route-max-input"]').setValue('999')
    expect(wrapper.find('[data-testid="line-route-max-invalid"]').exists()).toBe(false)
  })

  it('flags a route whose target no longer has an account in the group', async () => {
    getGroupLineRoutes.mockResolvedValue(lines(HH, 0))
    const wrapper = await mountModal()

    expect(wrapper.text()).toContain('admin.groups.lineRoutesBroken')
  })

  it('shows what the chosen target accepts, so a request outside it is understood to stay on the original line', async () => {
    const withLimits = lines()
    withLimits[0].candidates = [
      {
        line_name: HH,
        platform: 'huahuo-seedance',
        accounts: 1,
        duration: { min: 5, max: 30 },
        resolutions: ['720p'],
      },
    ] as never
    getGroupLineRoutes.mockResolvedValue(withLimits)
    const wrapper = await mountModal()

    // Nothing chosen: no limits shown.
    expect(wrapper.find('[data-testid="line-route-limits"]').exists()).toBe(false)

    await wrapper.findAll('[data-testid="line-route-select"]')[0].setValue(HH)
    expect(wrapper.find('[data-testid="line-route-limits"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('admin.groups.lineRoutesTargetLimits')

    // A target whose limits are unknown shows nothing.
    await wrapper.findAll('[data-testid="line-route-select"]')[1].setValue(W)
    expect(wrapper.findAll('[data-testid="line-route-limits"]')).toHaveLength(1)
  })

  it('shows the server message when a route is rejected', async () => {
    getGroupLineRoutes.mockResolvedValue(lines())
    setGroupLineRoute.mockRejectedValue(new Error('the group has no schedulable account'))
    const wrapper = await mountModal()

    await wrapper.findAll('[data-testid="line-route-select"]')[0].setValue(HH)
    await wrapper.findAll('[data-testid="line-route-save"]')[0].trigger('click')
    await flushPromises()

    expect(showError).toHaveBeenCalledWith('the group has no schedulable account')
  })

  it('shows the master switch and turns it on and off', async () => {
    getGroupLineRoutes.mockResolvedValue(lines())
    getLineRoutesSwitch.mockResolvedValue(false)
    setLineRoutesSwitch.mockResolvedValue(true)
    const wrapper = await mountModal()

    // Off until an operator turns it on: the dialog says so and offers to turn it on.
    expect(wrapper.find('[data-testid="line-route-switch-state"]').text()).toBe('admin.groups.lineRoutesSwitchOff')
    expect(wrapper.find('[data-testid="line-route-switch"]').text()).toContain('admin.groups.lineRoutesSwitchOffHint')

    await wrapper.find('[data-testid="line-route-switch-toggle"]').trigger('click')
    await flushPromises()

    expect(setLineRoutesSwitch).toHaveBeenCalledWith(true)
    expect(wrapper.find('[data-testid="line-route-switch-state"]').text()).toBe('admin.groups.lineRoutesSwitchOn')
    expect(showSuccess).toHaveBeenCalledWith('admin.groups.lineRoutesSwitchSaved')
  })

  it('does not let the switch be toggled when its state could not be read', async () => {
    getGroupLineRoutes.mockResolvedValue(lines())
    getLineRoutesSwitch.mockRejectedValue(new Error('boom'))
    const wrapper = await mountModal()

    expect(wrapper.find('[data-testid="line-route-switch-toggle"]').attributes('disabled')).toBeDefined()
    expect(setLineRoutesSwitch).not.toHaveBeenCalled()
  })
})
