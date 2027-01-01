<template>
  <dialog
    ref="dialog"
    role="alertdialog"
    aria-modal="true"
    aria-labelledby="site-update-title"
    class="site-update"
    @cancel.prevent
    @pointerdown.stop
    @click.stop="button?.focus()"
  >
    <div class="update-icon" aria-hidden="true">
      <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
        <path d="M20 11a8 8 0 1 0-1.6 6M20 5v6h-6" />
      </svg>
    </div>
    <h2 id="site-update-title">{{ zh ? '站点已更新，点击刷新' : 'Site updated. Click to refresh.' }}</h2>
    <button ref="button" class="btn btn-primary" type="button" autofocus :aria-busy="busy" @click="refresh">
      {{ zh ? '立即刷新' : 'Refresh now' }}
    </button>
  </dialog>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { getLocale } from '@/i18n'
import { refreshURL } from './entry'

const props = defineProps<{ target: string }>()
// Bundle the two labels with the entry. Even a failed locale import must be recoverable.
const zh = getLocale() === 'zh'
const dialog = ref<HTMLDialogElement>()
const button = ref<HTMLButtonElement>()
const busy = ref(false)
let unlock: ReturnType<typeof setTimeout>

function refresh() {
  if (busy.value) return
  busy.value = true
  // A cancelled or stalled navigation must leave the single action usable.
  unlock = setTimeout(() => { busy.value = false }, 10000)
  try {
    location.replace(refreshURL(props.target))
  } catch {
    clearTimeout(unlock)
    busy.value = false
  }
}

function captureKey(event: KeyboardEvent) {
  // Existing editors can have their own document-level Escape and focus traps.
  event.stopImmediatePropagation()
  if (event.key === 'Escape' || event.key === 'Tab') {
    event.preventDefault()
    button.value?.focus()
  }
}

onMounted(() => {
  window.addEventListener('keydown', captureKey, true)
  dialog.value?.showModal()
  button.value?.focus()
})
onUnmounted(() => {
  clearTimeout(unlock)
  window.removeEventListener('keydown', captureKey, true)
})
</script>

<style scoped>
.site-update {
  margin: auto;
  width: min(22rem, calc(100vw - 2rem));
  max-height: calc(100dvh - 2rem);
  padding: 1.65rem 1.5rem 1.5rem;
  border: 1px solid var(--leyia-rule);
  border-radius: 16px;
  background: var(--leyia-surface);
  color: var(--leyia-ink);
  box-shadow: 0 20px 64px #090f2833;
  text-align: center;
  overscroll-behavior: contain;
}
/* The page tour disables pointer events on every descendant, including modals. */
.site-update[open], .site-update[open] button { pointer-events: auto }
.site-update::backdrop { background: #070e266b; backdrop-filter: blur(4px) }
:global(html:has(.site-update[open])) { overflow: hidden }
.update-icon {
  display: grid;
  place-items: center;
  width: 3rem;
  height: 3rem;
  margin: auto;
  color: var(--leyia-accent);
  background: var(--leyia-wash);
  border-radius: 14px;
}
h2 { margin: 1rem 0 1.4rem; font-size: 1.125rem; font-weight: 600; text-wrap: balance }
button { width: 100%; min-height: 44px }
button[aria-busy="true"] { opacity: .7; cursor: progress }
</style>
