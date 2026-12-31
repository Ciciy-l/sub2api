import { ref, watch } from 'vue'

export type CatalogView = 'cards' | 'list'

export function useCatalogView(page: 'plaza' | 'channels') {
  const key = 'leyia.catalog.' + page + '.view'
  const view = ref<CatalogView>('cards')
  try {
    if (localStorage.getItem(key) === 'list') view.value = 'list'
  } catch { /* Storage is optional in private windows. */ }
  watch(view, value => {
    try { localStorage.setItem(key, value) } catch { /* Keep this tab usable. */ }
  })
  return view
}
