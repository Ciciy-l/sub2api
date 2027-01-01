import { afterEach, expect, it, vi } from 'vitest'

const check = vi.fn()
vi.mock('@/i18n', () => ({ getLocale: () => 'zh' }))
vi.mock('../monitor', async importOriginal => ({
  ...await importOriginal<typeof import('../monitor')>(),
  watchSite: vi.fn(), checkSiteUpdate: (...args: unknown[]) => check(...args)
}))

afterEach(() => {
  document.body.replaceChildren()
  vi.resetModules()
  vi.restoreAllMocks()
})

it('offers a manual same-site retry on an empty initial route, without a false update notice', async () => {
  document.body.innerHTML = '<meta name="leyia-frontend" content="sub2api"><div id="app"></div>' +
    '<script type="module" src="/assets/index-test1234.js"></script>'
  const { recoverStartup } = await import('../start')
  const report = vi.spyOn(console, 'error').mockImplementation(() => {})
  expect(() => recoverStartup(new Error('unrelated'))).toThrow('unrelated')
  const error = new TypeError('Failed to fetch dynamically imported module')
  recoverStartup(error)
  expect(check).toHaveBeenCalledWith('resource')
  expect(report).toHaveBeenCalledWith('Startup resource unavailable', error)
  const retry = document.querySelector<HTMLAnchorElement>('#app a')!
  expect(new URL(retry.href).origin).toBe(location.origin)
  expect(retry.rel).toBe('noreferrer')
  expect(retry.textContent).toContain('重试')
  expect(document.querySelector('dialog')).toBeNull()
})

it('starts with the original entry even when a CDN module is injected before startup', async () => {
  document.body.innerHTML = '<meta name="leyia-frontend" content="sub2api"><div id="app"></div>' +
    '<script type="module" src="https://static.cloudflareinsights.com/beacon.min.js"></script>' +
    '<script type="module" src="/assets/index-Mpx9oEm7.js"></script>'
  const monitor = await import('../monitor')
  await import('../start')
  const extra = document.createElement('script')
  extra.type = 'module'
  extra.src = '/analytics.js'
  document.body.prepend(extra)
  expect(monitor.watchSite).toHaveBeenCalledOnce()
  expect(monitor.watchSite).toHaveBeenCalledWith('Mpx9oEm7', expect.any(Function), undefined)
})
