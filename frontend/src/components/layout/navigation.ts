import { computed, inject, onBeforeUnmount, reactive, ref, watch, type InjectionKey } from 'vue'
import { useAuthStore, useAppStore } from '@/stores'

export type Shortcut = { path: string; label: string }
type Preferences = { pinned: boolean; paths: string[] }
export const navigationKey: InjectionKey<ReturnType<typeof createNavigation>> = Symbol('navigation')
export function useNavigation() {
  return inject(navigationKey, createNavigation, true)
}

export function createNavigation() {
  const auth = useAuthStore()
  const app = useAppStore()
  const key = computed(() => auth.user?.id ? 'leyia.nav.v1.' + auth.user.id + '.' + auth.user.role : '')
  const wide = window.matchMedia('(min-width: 1100px)')
  const desktop = ref(wide.matches)
  const visible = ref<Shortcut[]>([])
  const preferences = ref<Preferences>({ pinned: false, paths: [] })
  function load() {
    const paths = auth.isAdmin ? ['/admin/dashboard', '/admin/usage'] : ['/dashboard', '/keys', '/usage']
    preferences.value = { pinned: false, paths: [...paths, '/model-plaza?embedded=1'] }
    if (!key.value) return
    try {
      const value = JSON.parse(localStorage.getItem(key.value) || 'null')
      if (Array.isArray(value?.paths) && value.paths.every((p: unknown) => typeof p === 'string')) {
        preferences.value = { pinned: value.pinned === true, paths: Array.from(new Set<string>(value.paths)) }
      }
    } catch { /* Private storage may be unavailable. */ }
  }
  function save() {
    if (!key.value) return
    try { localStorage.setItem(key.value, JSON.stringify(preferences.value)) } catch { /* Session only. */ }
  }
  watch(key, load, { immediate: true, flush: 'sync' })
  const resize = () => {
    desktop.value = wide.matches
    app.setMobileOpen(false)
  }
  const sync = (e: StorageEvent) => { if (e.key === key.value || e.key === null) load() }
  wide.addEventListener?.('change', resize)
  window.addEventListener('storage', sync)
  onBeforeUnmount(() => {
    wide.removeEventListener?.('change', resize)
    window.removeEventListener('storage', sync)
  })
  const pinned = computed(() => desktop.value && preferences.value.pinned)
  const shortcuts = computed(() => preferences.value.paths.flatMap(path => {
    // Never render labels or routes directly from browser storage.
    const item = visible.value.find(item => item.path === path)
    return item ? [item] : []
  }))
  function togglePin() {
    if (!desktop.value) return
    preferences.value.pinned = !preferences.value.pinned
    app.setMobileOpen(!preferences.value.pinned)
    save()
  }
  function toggleShortcut(path: string) {
    if (!visible.value.some(item => item.path === path)) return
    const paths = preferences.value.paths
    if (paths.includes(path)) paths.splice(paths.indexOf(path), 1)
    else paths.push(path)
    save()
  }
  return reactive({ desktop, pinned, visible, shortcuts, togglePin, toggleShortcut })
}
