import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { checkSiteUpdate, isChunkError, watchSite } from '../monitor'
import { consumeRefresh, entryId, refreshURL } from '../entry'

const old = 'Old1-xy_'
const next = 'New2_AB-'
const script = '/assets/index-' + next + '.js'
function shell(id = next) {
  return '<!doctype html><html><head><meta name="leyia-frontend" content="sub2api">' +
    '<script nonce="changed">window.__APP_CONFIG__={version:"newer"}</script>' +
    '<script type="module" crossorigin src="/assets/index-' + id + '.js"></script>' +
    '</head><body><div id="app"></div></body></html>'
}
const moduleTag = (src: string) => '<script type="module" src="' + src + '"></script>'
const cdn = moduleTag('https://static.cloudflareinsights.com/beacon.min.js')
const unrelated = moduleTag('/assets/metrics-changed.js') + moduleTag('/unknown')
const externalEntry = moduleTag('https://cdn.invalid' + script)

function response(html = shell(), options: Partial<Response> = {}) {
  return {
    status: 200, redirected: false, url: location.origin + '/',
    headers: new Headers({ 'Content-Type': 'text/html; charset=utf-8' }),
    text: async () => html, ...options
  }
}
const asset = () => response('', { url: location.origin + script, headers: new Headers({ 'Content-Type': 'text/javascript' }) })
const notify = vi.fn()
const request = vi.fn()
const focus = () => window.dispatchEvent(new Event('focus'))
const settle = () => vi.advanceTimersByTimeAsync(1600)
let stop: (() => void) | undefined

beforeEach(() => {
  vi.useFakeTimers()
  vi.spyOn(performance, 'now').mockImplementation(() => Date.now())
  vi.stubGlobal('fetch', request.mockReset().mockResolvedValue(response(shell(old))))
  notify.mockClear()
})
afterEach(() => {
  stop?.()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  vi.useRealTimers()
  history.replaceState(null, '', '/')
})

describe('deployed frontend entry', () => {
  it('recognises route and preload failures without hiding unrelated exceptions', () => {
    for (const message of ['Failed to fetch dynamically imported module', 'Importing a module script failed',
      'error loading dynamically imported module', 'Loading CSS chunk 6 failed', 'Unable to preload CSS']) {
      expect(isChunkError(new TypeError(message))).toBe(true)
    }
    expect(isChunkError(Object.assign(new Error(), { name: 'ChunkLoadError' }))).toBe(true)
    expect(isChunkError(new Error('permission denied'))).toBe(false)
  })

  it('does not drop a restart that races an old in-flight foreground result', async () => {
    stop = watchSite(old, notify)
    checkSiteUpdate('restart')
    checkSiteUpdate('restart')
    expect(request).toHaveBeenCalledOnce()
    request.mockResolvedValueOnce(response()).mockResolvedValueOnce(response()).mockResolvedValueOnce(asset())
    await vi.advanceTimersByTimeAsync(12500)
    expect(request).toHaveBeenCalledTimes(4)
    expect(notify.mock.calls).toEqual([[next]])
  })

  it('uses the single fingerprinted module in the running document', () => {
    const doc = new DOMParser().parseFromString(shell(old), 'text/html')
    expect(entryId(doc)).toBe(old)
    doc.querySelector('script[src]')!.setAttribute('src', '/src/main.ts')
    expect(entryId(doc)).toBeUndefined()
  })

  it.each([
    ['before', cdn + shell(old)],
    ['after', shell(old) + cdn],
    ['unrelated modules on both sides', unrelated + shell(old) + externalEntry],
    ['absolute same-origin URL', shell(old).replace('/assets/', location.origin + '/assets/')]
  ])('recognises the running entry with %s', (_case, html) => {
    expect(entryId(new DOMParser().parseFromString(html, 'text/html'))).toBe(old)
  })

  it.each([
    '//cdn.invalid' + script, 'https://cdn.invalid' + script, location.origin + '.invalid' + script,
    'https://user@cdn.invalid' + script, '/other' + script, '/assets/../assets/index-' + next + '.js',
    script + '?v=1', script + '#other', '/assets/index-short.js', './assets/index-' + next + '.js'
  ])('does not use a lookalike as the app entry (%s)', src => {
    const doc = new DOMParser().parseFromString(shell().replace(script, src) + cdn, 'text/html')
    expect(entryId(doc)).toBeUndefined()
  })

  it('rejects duplicate or mixed local entries, even if the hashes match', () => {
    for (const src of [script, location.origin + script, '/assets/index-' + old + '.js']) {
      const doc = new DOMParser().parseFromString(shell() + cdn + moduleTag(src), 'text/html')
      expect(entryId(doc)).toBeUndefined()
    }
  })

  it('ignores a third-party-only change and confirms the same new app across different injections', async () => {
    request.mockResolvedValueOnce(response(cdn + shell(old) + externalEntry))
    stop = watchSite(old, notify)
    await settle()
    expect(request).toHaveBeenCalledOnce()
    expect(notify).not.toHaveBeenCalled()
    request.mockResolvedValueOnce(response(unrelated + shell() + cdn))
      .mockResolvedValueOnce(response(externalEntry + shell() + unrelated)).mockResolvedValueOnce(asset())
    checkSiteUpdate('restart')
    await settle()
    expect(notify.mock.calls).toEqual([[next]])
    expect(request.mock.calls.map(([url]) => url)).toEqual(['/', '/', '/', script])
  })

  it('ignores injected version, nonce and foreground bursts and polls visible tabs slowly', async () => {
    stop = watchSite(old, notify)
    focus()
    await settle()
    focus()
    expect(request).toHaveBeenCalledOnce()
    expect(request).toHaveBeenCalledWith('/', expect.objectContaining({ method: 'GET', cache: 'no-store',
      mode: 'same-origin', redirect: 'error', referrerPolicy: 'no-referrer', credentials: 'omit' }))
    await vi.advanceTimersByTimeAsync(300000)
    expect(request).toHaveBeenCalledTimes(2)
    expect(notify).not.toHaveBeenCalled()
  })

  it('skips hidden tabs, confirms on return and stops after exactly one notification', async () => {
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
    stop = watchSite(old, notify)
    await vi.advanceTimersByTimeAsync(300000)
    expect(request).not.toHaveBeenCalled()
    request.mockResolvedValueOnce(response()).mockResolvedValueOnce(response()).mockResolvedValueOnce(asset())
    hidden.mockReturnValue(false)
    document.dispatchEvent(new Event('visibilitychange'))
    focus()
    await vi.advanceTimersByTimeAsync(1499)
    expect(notify).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)
    expect(notify).toHaveBeenCalledOnce()
    expect(notify).toHaveBeenCalledWith(next)
    checkSiteUpdate('restart')
    focus()
    await vi.advanceTimersByTimeAsync(300000)
    expect(request.mock.calls.map(([url, opts]) => [url, opts.method])).toEqual([['/', 'GET'], ['/', 'GET'], [script, 'HEAD']])
  })

  it.each([
    ['error status', response(shell(), { status: 502 })],
    ['redirect', response(shell(), { redirected: true })],
    ['cross-origin', response(shell(), { url: 'https://other.invalid/' })],
    ['wrong content type', response(shell(), { headers: new Headers() })],
    ['challenge', response('<div id="app"></div>')],
    ['unrelated site', response(shell().replace('leyia-frontend', 'unknown'))],
    ['missing root', response(shell().replace('id="app"', 'id="other"'))],
    ['ambiguous entries', response(shell() + moduleTag('/assets/index-' + old + '.js'))],
    ['foreign script', response(shell().replace('/assets/', '//other.invalid/assets/'))],
    ['foreign base', response(shell() + '<base href="https://other.invalid/">')]
  ])('ignores %s', async (_name, first) => {
    request.mockResolvedValueOnce(first)
    stop = watchSite(old, notify)
    await settle()
    expect(request).toHaveBeenCalledOnce()
    expect(notify).not.toHaveBeenCalled()
  })

  it('rejects a transient worker mismatch and an HTML fallback for a missing chunk', async () => {
    request.mockResolvedValueOnce(response()).mockResolvedValueOnce(response(shell(old)))
    stop = watchSite(old, notify)
    await settle()
    expect(request).toHaveBeenCalledTimes(2)
    request.mockResolvedValueOnce(response()).mockResolvedValueOnce(response()).mockResolvedValueOnce(response('', { url: location.origin + script }))
    checkSiteUpdate('restart')
    await settle()
    expect(request).toHaveBeenCalledTimes(5)
    expect(notify).not.toHaveBeenCalled()
  })

  it('times out a hung request, ignores offline errors and recovers on bfcache restore', async () => {
    request.mockImplementationOnce((_url, init) => new Promise((_resolve, reject) => {
      init.signal.addEventListener('abort', () => reject(new Error('timeout')))
    })).mockRejectedValueOnce(new Error('offline'))
    stop = watchSite(old, notify)
    await vi.advanceTimersByTimeAsync(10000)
    expect(request.mock.calls[0][1].signal.aborted).toBe(true)
    focus()
    await vi.advanceTimersByTimeAsync(10000)
    expect(notify).not.toHaveBeenCalled()
    request.mockResolvedValueOnce(response()).mockResolvedValueOnce(response()).mockResolvedValueOnce(asset())
    window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true }))
    await settle()
    expect(notify).toHaveBeenCalledOnce()
    expect(notify).toHaveBeenCalledWith(next)
  })

  it('shares a single throttled check for vite and router failures without swallowing a real import error', async () => {
    stop = watchSite(old, notify, old)
    const event = new Event('vite:preloadError', { cancelable: true })
    window.dispatchEvent(event)
    checkSiteUpdate('resource')
    await settle()
    checkSiteUpdate('resource')
    expect(event.defaultPrevented).toBe(false)
    expect(request).toHaveBeenCalledOnce()
    expect(notify).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(10000)
    request.mockResolvedValueOnce(response()).mockResolvedValueOnce(response()).mockResolvedValueOnce(asset())
    checkSiteUpdate('resource')
    await settle()
    expect(notify).toHaveBeenCalledOnce()
    expect(notify).toHaveBeenCalledWith(next)
  })
})

describe('one-use GET navigation', () => {
  it('strips its marker before routing and carries only simple page context', () => {
    history.replaceState(null, '', '/admin/settings?tab=basic&page=2&code=secret&q=user#billing')
    const url = new URL(refreshURL(next))
    expect(url.origin).toBe(location.origin)
    expect(url.href).not.toMatch(/secret|user/)
    history.replaceState({ position: 1 }, '', url)
    expect(consumeRefresh()).toBe(next)
    expect(history.state.position).toBe(1)
    expect(location.href).toBe(location.origin + '/admin/settings?page=2&tab=basic#billing')
    expect(consumeRefresh()).toBeUndefined()
  })

  it.each(['/auth/callback', '/oauth/mcp/authorize', '/payment/result', '/reset-password', '//external.invalid'])('does not re-enter %s', path => {
    history.replaceState(null, '', location.origin + path + '?code=private#token=private')
    const target = new URL(refreshURL(next))
    expect(target.origin).toBe(location.origin)
    expect(target.pathname).toBe('/')
    expect(target.href).not.toContain('private')
  })

  it('reconfirms a stale navigation without looping or writing storage', async () => {
    history.replaceState(null, '', '/keys?__leyia_refresh=' + next + '.abc#plans')
    const storage = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('denied') })
    request.mockResolvedValueOnce(response()).mockResolvedValueOnce(response()).mockResolvedValueOnce(asset())
    stop = watchSite(old, notify, consumeRefresh())
    await vi.advanceTimersByTimeAsync(600000)
    expect(location.href).toBe(location.origin + '/keys#plans')
    expect(notify).toHaveBeenCalledOnce()
    expect(notify).toHaveBeenCalledWith(next)
    expect(request).toHaveBeenCalledTimes(3)
    expect(storage).not.toHaveBeenCalled()
  })
})
