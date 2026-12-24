import type { ObjectDirective } from 'vue'

// Translate a single active indicator between the real, variably sized buttons.
// Native button focus and click handling stay in the host component.
const observers = new WeakMap<HTMLElement, ResizeObserver>()
function measure(el: HTMLElement) {
  const selected = el.querySelector<HTMLElement>(':scope > button:is([aria-pressed="true"],.tab-active)')
  if (!selected) return el.classList.remove('leyia-segment')
  el.classList.add('leyia-segment')
  el.style.setProperty('--segment-x', selected.offsetLeft + 'px')
  el.style.setProperty('--segment-w', selected.offsetWidth + 'px')
}
export const vSegment: ObjectDirective<HTMLElement> = {
  mounted(el) {
    measure(el)
    if (typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(() => measure(el))
    observer.observe(el)
    observers.set(el, observer)
  },
  updated: measure,
  unmounted(el) {
    observers.get(el)?.disconnect()
    observers.delete(el)
  }
}
