<template>
 <div class="rates" @keydown.esc="close" @focusout="leave">
  <button ref="trigger" type="button" :aria-expanded="open" aria-haspopup="listbox" @click="open?close():expand()" @keydown.down.prevent="expand()">
    <span :title="current.name">{{current.name}}</span><s v-if="current.personal">×{{current.base}}</s><b>×{{current.rate}}</b><em v-if="current.personal">{{badge}}</em>⌄
  </button>
  <div v-if="open" ref="list" role="listbox" :aria-label="locale === 'zh' ? '分组倍率' : 'Group rates'" @keydown.down.prevent="step(1)" @keydown.up.prevent="step(-1)">
    <button v-for="i in items" :key="i.id" type="button" role="option" :aria-selected="i.id===current.id" @click="emit('choose',i.id);close()"><span :title="i.name">{{i.name}}</span><s v-if="i.personal">×{{i.base}}</s><b>×{{i.rate}}</b><em v-if="i.personal">{{badge}}</em></button>
  </div>
 </div>
</template>
<script setup lang="ts">
import {ref,computed,nextTick,watch} from 'vue'
import {useI18n} from 'vue-i18n'
const props=defineProps<{items:{id:number;name:string;personal:boolean;rate:number;base:number}[];value:number}>()
const emit=defineEmits<{choose:[id:number]}>()
const {locale}=useI18n(),badge=computed(()=>locale.value==='zh'?'专属':'Personal')
const current=computed(()=>props.items.find(i=>i.id===props.value)??props.items[0])
const open=ref(false),trigger=ref<HTMLButtonElement>(),list=ref<HTMLElement>()
function outside(e:Event){if(!trigger.value?.parentElement?.contains(e.target as Node))open.value=false}
// Only observe the open picker. A short viewport may have more room above
// the button, and the final grid column may be narrower than the menu.
function place() {
  const menu = list.value
  const button = trigger.value
  if (!menu || !button) return
  const rect = button.getBoundingClientRect()
  const header = document.querySelector('header.sticky')?.getBoundingClientRect().bottom ?? 0
  const above = rect.top - Math.max(header, 0) - 12
  const below = document.documentElement.clientHeight - rect.bottom - 12
  const up = below < Math.min(250, menu.scrollHeight + 2) && above > below
  menu.style.top = up ? 'auto' : 'calc(100% + 4px)'
  menu.style.bottom = up ? 'calc(100% + 4px)' : 'auto'
  menu.style.maxHeight = Math.max(50, Math.min(250, up ? above : below)) + 'px'
  const left = Math.min(rect.left, document.documentElement.clientWidth - menu.offsetWidth - 8)
  menu.style.left = Math.max(8, left) - rect.left + 'px'
}
watch(open, (show, _, cleanup) => {
  if (!show) return
  document.addEventListener('pointerdown', outside)
  window.addEventListener('resize', place)
  window.addEventListener('scroll', place)
  cleanup(() => {
    document.removeEventListener('pointerdown', outside)
    window.removeEventListener('resize', place)
    window.removeEventListener('scroll', place)
  })
})
function close(){open.value=false;trigger.value?.focus()}
function leave(e:FocusEvent){if(e.relatedTarget && !(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node|null))open.value=false}
async function expand() {
  open.value = true
  await nextTick()
  place()
  const selected = list.value?.querySelector<HTMLButtonElement>('[aria-selected=true]')
  selected?.focus({ preventScroll: true })
  if (list.value && selected) list.value.scrollTop = selected.offsetTop - 5
}
function step(n:number){const all=Array.from(list.value?.querySelectorAll('button')||[]);all[(all.indexOf(document.activeElement as HTMLButtonElement)+n+all.length)%all.length]?.focus()}
</script>
<style scoped>
.rates{position:relative;min-width:0;flex:1}button{display:flex;align-items:center;gap:6px;width:100%;background:var(--leyia-wash);border-radius:8px;padding:9px;font-size:12px;white-space:nowrap}span{overflow:hidden;text-overflow:ellipsis;margin-right:auto}b,em{color:var(--leyia-accent)}em{font-size:11px;font-style:normal}s{font-size:11px;color:var(--leyia-quiet)}[role=listbox]{position:absolute;inset:calc(100% + 4px) auto auto 0;width:min(286px,75vw);padding:5px;background:var(--leyia-surface);border:1px solid var(--leyia-rule);border-radius:10px;box-shadow:0 10px 30px #18235325;z-index:15;max-height:250px;overflow:auto}[role=option]{background:none;min-height:42px;text-align:left}[role=option] span{white-space:normal;overflow-wrap:anywhere}[role=option]:hover,[aria-selected=true]{background:var(--leyia-wash)}
</style>
