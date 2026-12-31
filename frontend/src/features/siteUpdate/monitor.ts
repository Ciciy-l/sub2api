import { confirmedChange } from './entry'

export function isChunkError(error: unknown): boolean {
  return error instanceof Error && (error.name === 'ChunkLoadError' ||
    /Failed to fetch dynamically imported module|Importing a module script failed|error loading dynamically imported module|Loading (CSS )?chunk|Unable to preload CSS/i.test(error.message))
}

let requestCheck: ((reason: 'restart' | 'resource') => void) | undefined

export function checkSiteUpdate(reason: 'restart' | 'resource') {
  requestCheck?.(reason)
}

// One page lifetime, including routes that fail before the root app is mounted.
export function watchSite(current: string, notify: (target: string) => void, expected?: string) {
  let checking = false
  let stopped = false
  let retry: ReturnType<typeof setTimeout> | undefined
  let lastCheck = -Infinity
  let lastResource = -Infinity
  const listeners = new AbortController()
  const options = { signal: listeners.signal }
  const foreground = () => { void check('foreground') }
  const timer = setInterval(foreground, 5 * 60_000)

  function stop() {
    stopped = true
    clearInterval(timer)
    clearTimeout(retry)
    listeners.abort()
    requestCheck = undefined
  }

  async function check(reason: 'foreground' | 'restart' | 'resource') {
    if (stopped || document.hidden) return
    const now = performance.now()
    // Vite and Router can report the same import. A first failure or a new
    // worker should still get a probe just after an ordinary foreground check.
    if (reason === 'foreground' && now - lastCheck < 10000) return
    if (reason === 'resource') {
      if (now - lastResource < 10000) return
      lastResource = now
    }
    // Do one trailing check if deployment or an import failure coincides with
    // an old response in flight. Never start overlapping probes.
    if (checking && reason !== 'foreground' && !retry) {
      retry = setTimeout(() => {
        retry = undefined
        foreground()
      }, 10500)
    }
    if (checking) return
    clearTimeout(retry)
    retry = undefined
    checking = true
    lastCheck = now
    try {
      const target = await confirmedChange(current)
      if (target && !stopped && !document.hidden) {
        stop()
        notify(target)
      }
    } finally {
      checking = false
    }
  }

  requestCheck = check
  document.addEventListener('visibilitychange', foreground, options)
  window.addEventListener('focus', foreground, options)
  window.addEventListener('pageshow', event => { if (event.persisted) foreground() }, options)
  window.addEventListener('vite:preloadError', () => checkSiteUpdate('resource'), options)
  // A stale navigation gets another independent check, never an automatic retry.
  if (expected !== current) foreground()
  return stop
}
