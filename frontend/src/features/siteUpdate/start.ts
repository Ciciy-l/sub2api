import { createApp } from 'vue'
import { getLocale } from '@/i18n'
import { consumeRefresh, entryId, refreshURL } from './entry'
import { checkSiteUpdate, isChunkError, watchSite } from './monitor'
import UpdateDialog from './UpdateDialog.vue'

const expected = consumeRefresh()
const current = entryId(document)
let retry: HTMLAnchorElement | undefined
let notified = false
if (current) {
  watchSite(current, target => {
    notified = true
    retry?.remove()
    const host = document.createElement('div')
    document.body.appendChild(host)
    createApp(UpdateDialog, { target }).mount(host)
  }, expected)
}

// A missing initial route or locale can leave #app empty even on the same
// build. Offer a manual GET without claiming that the site has changed.
export function recoverStartup(error: unknown) {
  if (!current || !isChunkError(error)) throw error
  console.error('Startup resource unavailable', error)
  checkSiteUpdate('resource')
  const root = document.getElementById('app')
  if (notified || retry || !root || root.childElementCount) return
  retry = document.createElement('a')
  retry.href = refreshURL(current)
  retry.rel = 'noreferrer'
  retry.className = 'btn btn-primary mx-auto mt-24 flex w-fit'
  retry.textContent = getLocale() === 'zh' ? '页面加载失败，点击重试' : 'Page failed to load. Retry'
  root.appendChild(retry)
}
