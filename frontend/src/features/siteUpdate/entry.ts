// Compare the executable entry, never the injected settings, CSP nonce or release feed.
const entryPath = /^\/assets\/index-([\w-]{8,64})\.js$/
const refreshParam = '__leyia_refresh'

export function entryId(root: ParentNode): string | undefined {
  const scripts = root.querySelectorAll('script[type="module"][src]')
  if (
    scripts.length !== 1 || root.querySelector('base') || !root.querySelector('#app') ||
    !root.querySelector('meta[name="leyia-frontend"][content="sub2api"]')
  ) return
  return entryPath.exec(scripts[0].getAttribute('src') ?? '')?.[1]
}

async function probe(path: string, method: 'GET' | 'HEAD') {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), 6000)
  try {
    const response = await fetch(path, {
      method, signal: controller.signal, mode: 'same-origin', cache: 'no-store',
      redirect: 'error', referrerPolicy: 'no-referrer', credentials: 'omit'
    })
    if (response.status !== 200 || response.redirected || response.url !== location.origin + path) return
    const type = response.headers.get('content-type')?.split(';')[0].trim().toLowerCase()
    if (method === 'HEAD') return type === 'application/javascript' || type === 'text/javascript'
    if (type !== 'text/html') return
    // Inert template: do not run inline scripts or load resources from the response.
    const shell = document.createElement('template')
    shell.innerHTML = await response.text()
    return entryId(shell.content)
  } catch {
    // Offline, a redirect or a transient gateway failure is not an update.
    return
  } finally {
    clearTimeout(timer)
  }
}

export async function confirmedChange(current: string): Promise<string | undefined> {
  const candidate = await probe('/', 'GET')
  if (typeof candidate !== 'string' || candidate === current) return
  await new Promise(resolve => setTimeout(resolve, 1500))
  if (document.hidden || await probe('/', 'GET') !== candidate) return
  if (await probe('/assets/index-' + candidate + '.js', 'HEAD')) return candidate
}

// Read and remove the one-use marker before Vue Router captures the initial URL.
export function consumeRefresh(): string | undefined {
  const url = new URL(location.href)
  const marker = url.searchParams.get(refreshParam)
  if (marker === null) return
  url.searchParams.delete(refreshParam)
  try {
    history.replaceState(history.state, '', url.href)
  } catch {
    // Restricted history must not block application startup.
    return
  }
  return /^([\w-]{8,64})\.[a-z0-9]+$/.exec(marker)?.[1]
}

export function refreshURL(target: string): string {
  // New GET only. Never copy callback codes, payment parameters or free-text searches.
  const from = new URL(location.href)
  const next = new URL('/', from.origin)
  if ((from.pathname === '/' || /^\/[\w-]+(?:\/[\w-]+)*\/?$/.test(from.pathname)) &&
    !/^\/(?:api|v1|auth|oauth|payment|reset-password|email-verify)(?:\/|$)/.test(from.pathname)) {
    next.pathname = from.pathname
    for (const key of ['page', 'tab', 'view']) {
      const value = from.searchParams.get(key)
      if (value && /^[\w-]{1,32}$/.test(value)) next.searchParams.set(key, value)
    }
    if (/^#[\w-]{1,64}$/.test(from.hash)) next.hash = from.hash
  }
  next.searchParams.set(refreshParam, target + '.' + Date.now().toString(36))
  return next.href
}
