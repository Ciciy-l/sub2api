<template>
 <div class="rates" @keydown.esc="close" @focusout="leave">
  <button ref="trigger" type="button" :aria-expanded="open" aria-haspopup="listbox" @click="open?close():expand()" @keydown.down.prevent="expand()">
    <span>{{current.name}}</span><s v-if="current.personal">×{{current.base}}</s><b>×{{current.rate}}</b><em v-if="current.personal">{{badge}}</em>⌄
  </button>
  <div v-if="open" ref="list" role="listbox" :aria-label="badge" @keydown.down.prevent="step(1)" @keydown.up.prevent="step(-1)">
    <button v-for="i in items" :key="i.id" type="button" role="option" :aria-selected="i.id===current.id" @click="emit('choose',i.id);close()"><span>{{i.name}}</span><s v-if="i.personal">×{{i.base}}</s><b>×{{i.rate}}</b><em v-if="i.personal">{{badge}}</em></button>
  </div>
 </div>
</template>
<script setup lang="ts">
import {ref,computed,nextTick,onBeforeUnmount,watch} from 'vue'
import {useI18n} from 'vue-i18n'
const props=defineProps<{items:{id:number;name:string;personal:boolean;rate:number;base:number}[];value:number}>()
const emit=defineEmits<{choose:[id:number]}>()
const {locale}=useI18n(),badge=computed(()=>locale.value==='zh'?'专属':'Personal')
const current=computed(()=>props.items.find(i=>i.id===props.value)??props.items[0])
const open=ref(false),trigger=ref<HTMLButtonElement>(),list=ref<HTMLElement>()
function outside(e:Event){if(!trigger.value?.parentElement?.contains(e.target as Node))open.value=false}
watch(open,show=>{if(show)document.addEventListener('pointerdown',outside);else document.removeEventListener('pointerdown',outside)})
onBeforeUnmount(()=>document.removeEventListener('pointerdown',outside))
function close(){open.value=false;trigger.value?.focus()}
function leave(e:FocusEvent){if(e.relatedTarget && !(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node|null))open.value=false}
async function expand(){open.value=true;await nextTick();list.value?.querySelector<HTMLButtonElement>('[aria-selected=true]')?.focus()}
function step(n:number){const all=Array.from(list.value?.querySelectorAll('button')||[]);all[(all.indexOf(document.activeElement as HTMLButtonElement)+n+all.length)%all.length]?.focus()}
</script>
<style scoped>
.rates{position:relative;min-width:0;flex:1}button{display:flex;align-items:center;gap:6px;width:100%;background:var(--leyia-wash);border-radius:8px;padding:9px;font-size:12px;white-space:nowrap}span{overflow:hidden;text-overflow:ellipsis;margin-right:auto}b,em{color:var(--leyia-accent)}em{font-size:11px;font-style:normal}s{font-size:11px;color:var(--leyia-quiet)}[role=listbox]{position:absolute;inset:calc(100% + 4px) auto auto 0;width:min(286px,75vw);padding:5px;background:var(--leyia-surface);border:1px solid var(--leyia-rule);border-radius:10px;box-shadow:0 10px 30px #18235325;z-index:15;max-height:250px;overflow:auto}[role=option]{background:none;min-height:42px}[role=option]:hover,[aria-selected=true]{background:var(--leyia-wash)}
</style>
