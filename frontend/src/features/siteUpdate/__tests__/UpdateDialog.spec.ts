import { mount, enableAutoUnmount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import UpdateDialog from '../UpdateDialog.vue'

const locale = vi.hoisted(() => vi.fn(() => 'zh'))
vi.mock('@/i18n', () => ({ getLocale: locale }))
const replace = vi.fn()
const show = vi.fn(function (this: HTMLDialogElement) { this.open = true })
const open = () => mount(UpdateDialog, { attachTo: document.body, props: { target: 'New_1234' } })
const original = HTMLDialogElement.prototype.showModal

enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.useFakeTimers()
  HTMLDialogElement.prototype.showModal = show.mockClear()
  locale.mockReturnValue('zh')
  vi.stubGlobal('location', { href: 'https://test.invalid/keys?query=private#plans', replace: replace.mockReset() })
})
afterEach(() => {
  HTMLDialogElement.prototype.showModal = original
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('forced update', () => {
  it('only shows the exact message and a focused action, protecting an underlying editor', async () => {
    const editor = vi.fn()
    document.addEventListener('keydown', editor)
    const wrapper = open()
    expect(show).toHaveBeenCalledOnce()
    const dialog = wrapper.get('dialog')
    const button = wrapper.get('button')
    expect(dialog.text()).toBe('站点已更新，点击刷新立即刷新')
    expect(wrapper.findAll('button')).toHaveLength(1)
    expect(document.activeElement).toBe(button.element)
    for (const key of ['Escape', 'Tab']) {
      const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, shiftKey: true })
      button.element.dispatchEvent(event)
      expect(event.defaultPrevented).toBe(true)
    }
    expect(editor).not.toHaveBeenCalled()
    document.removeEventListener('keydown', editor)
    expect(dialog.element.dispatchEvent(new Event('cancel', { cancelable: true }))).toBe(false)
    await dialog.trigger('click')
    expect(dialog.element.open).toBe(true)
    expect(document.activeElement).toBe(button.element)
    expect(replace).not.toHaveBeenCalled()
  })

  it('does not navigate until activated and admits one GET per attempt', async () => {
    locale.mockReturnValue('en')
    const wrapper = open()
    const button = wrapper.get('button')
    expect(button.text()).toBe('Refresh now')
    await vi.advanceTimersByTimeAsync(60000)
    expect(replace).not.toHaveBeenCalled()
    await button.trigger('click')
    await button.trigger('click')
    expect(replace).toHaveBeenCalledOnce()
    expect(replace.mock.calls[0][0]).toMatch(/^https:\/\/test\.invalid\/keys\?__leyia_refresh=New_1234\.[a-z0-9]+#plans$/)
    await vi.advanceTimersByTimeAsync(10000)
    expect(replace).toHaveBeenCalledOnce()
    await button.trigger('click')
    expect(replace).toHaveBeenCalledTimes(2)
  })

  it('keeps the only button usable if the browser blocks navigation', async () => {
    replace.mockImplementationOnce(() => { throw new Error('navigation blocked') })
    const button = open().get('button')
    await button.trigger('click')
    expect(button.attributes('aria-busy')).toBe('false')
    await button.trigger('click')
    expect(replace).toHaveBeenCalledTimes(2)
  })
})
