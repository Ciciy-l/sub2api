<template>
  <article :class="list ? 'model-row' : 'model-tile card'">
    <div v-if="list" class="row-name">
      <PlatformIcon :platform="brand as GroupPlatform" size="md" />
      <div class="min-w-0">
        <button type="button" class="copy-model" :title="model.name" @click="copyToClipboard(model.name)">
          <span>{{ model.name }}</span><Icon name="copy" size="xs" aria-hidden="true" />
        </button>
        <div class="row-meta">{{ platformLabel(brand) }} · {{ label(mode) }} · {{ unit }}</div>
      </div>
    </div>
    <div v-else class="tile-heading"><PlatformIcon :platform="brand as GroupPlatform" size="sm" />
      <button type="button" :title="model.name" @click="copyToClipboard(model.name)">{{ model.name }}</button>
      <small class="shrink-0">{{ label(mode) }}</small>
    </div>
    <div class="tile-choices" :class="{ tiered: tiers.length }">
      <RatePicker :items="choices" :value="offer.group.id" @choose="chosen=$event;tier=0;period=-1;write='cache_write_price'" />
      <select v-if="tiers.length" v-model="tier" aria-label="Price tier">
        <option v-for="(iv,i) in tiers" :key="i" :value="i">{{ iv.tier_label || (iv.max_tokens == null ? '>'+iv.min_tokens.toLocaleString() : '≤'+iv.max_tokens.toLocaleString()) }}</option>
      </select>
    </div>
    <small class="base-only" v-if="baseOnly">{{zh?'渠道基础单价，未提供媒体独立倍率':'Base price only · media multiplier unavailable'}}</small>
    <div class="price-grid" aria-live="polite" :aria-label="zh ? '站内价格与官方参考价' : 'Site and official prices'">
      <template v-if="mode==='token'">
        <div v-for="cell in prices" :key="cell.key===write ? 'write' : cell.key">
          <span v-if="cell.key===write" class="write-label">{{ zh?'缓存写':'Write' }}
            <select v-if="durations.length>1" v-model="write" :aria-label="zh?'缓存写时长':'Cache write duration'">
              <option v-for="d in durations" :key="d" :value="d">{{ durationLabel[d] }}</option>
            </select>
            <template v-else-if="durations.length">{{ durationLabel[write] }}</template>
          </span>
          <span v-else>{{ labels[cell.key as keyof typeof labels] }}</span><b>{{ cell.paid }}</b>
          <small v-if="cell.reference" class="reference-price">
            <template v-if="cell.lower">{{ zh ? '官方' : 'Official' }} <s>{{ cell.reference }}</s></template>
            <template v-else>{{ zh ? '官方' : 'Official' }} {{ cell.reference }}</template>
          </small>
        </div>
      </template>
      <div v-else class="col-span-4"><span>{{ mode === 'unknown' ? (zh ? '暂未定价' : 'Not priced') : label(mode) }}</span><b>{{ price(pricing?.per_request_price) }}</b></div>
    </div>
    <div v-if="periods.length" class="price-extra">
      <select v-if="periods.length" v-model="period" aria-label="Pricing period">
        <option :value="-1">{{ zh?'标准时段':'Standard' }}</option>
        <option v-for="(p,i) in periods" :key="i" :value="i">{{ p.start_time }}–{{ p.end_time }} ×{{ p.multiplier }}</option>
      </select>
      <small v-if="period>=0">{{ model.time_pricing?.timezone }} {{ model.time_pricing?.weekdays_only ? (zh?'工作日':'Weekdays'):'' }}</small>
    </div>
    <footer><span v-if="!list">{{ unit }}</span>
      <router-link to="/connect" class="use-model" @click="choose">{{ zh ? '使用此模型' : 'Use model' }} <Icon name="arrowRight" size="xs" aria-hidden="true" /></router-link>
    </footer>
  </article>
</template>
<script setup lang="ts">
import {selection} from '@/features/connect/clients'
import {useAuthStore} from '@/stores/auth'
function choose(){selection.value={model:model.value.name,group:offer.value.group.name,platform:offer.value.group.platform,owner:useAuthStore().user?.id}}
import {computed, ref, watch} from 'vue'
import {useI18n} from 'vue-i18n'
import type {ModelPlazaGroup, PlazaModel} from '@/api/modelPlaza'
import type {GroupPlatform} from '@/types'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import {useClipboard} from '@/composables/useClipboard'
import {formatScaled,resolveIntervalPrices} from '@/utils/pricing'
import RatePicker from './RatePicker.vue'
import Icon from '@/components/icons/Icon.vue'
import { platformLabel } from '@/utils/platformColors'
import type { CatalogView } from './catalogView'
type Offer = {group: ModelPlazaGroup; model: PlazaModel}
const props=defineProps<{offers: Offer[]; channelOnly?:boolean; view?: CatalogView}>()
const {locale}=useI18n(), zh=computed(()=>locale.value==='zh')
const {copyToClipboard}=useClipboard()
const chosen=ref(props.offers[0].group.id), tier=ref(0), period=ref(-1)
const offer=computed(()=>props.offers.find(o=>o.group.id===chosen.value)??props.offers[0])
const list = computed(() => props.view === 'list')
const model=computed(()=>offer.value.model)
const brand = computed(() => model.value.platform || offer.value.group.platform)
const unit = computed(() => {
  if (!model.value.pricing) return zh.value ? '暂未定价' : 'Not priced'
  if (mode.value === 'token') return zh.value ? 'USD / 百万 Tokens' : 'USD / 1M tokens'
  if (mode.value === 'image') return zh.value ? 'USD / 张' : 'USD / image'
  return zh.value ? 'USD / 次' : 'USD / request'
})
const mode=computed(()=>model.value.pricing?.billing_mode??'unknown')
function label(key:string){return ({token:'Token',image:zh.value?'图片':'Image',video:zh.value?'视频':'Video',per_request:zh.value?'按次':'Request'} as Record<string,string>)[key]??'—'}
function rateFor({group:g,model:m}:Offer){
  if(m.pricing?.billing_mode==='video'&&g.video_rate_independent)return Math.max(0,g.video_rate_multiplier??1)
  if(m.pricing?.billing_mode==='image'&&g.image_rate_independent)return g.image_rate_multiplier??1
  return g.user_rate_multiplier??g.rate_multiplier
}
const choices=computed(()=>props.offers.map(o=>{
  const g=o.group, rate=rateFor(o)
  return { id:g.id,name:g.name,base:g.rate_multiplier,rate,personal:g.user_rate_multiplier!=null && rate!==g.rate_multiplier && !(o.model.pricing?.billing_mode==='image'&&g.image_rate_independent) && !(o.model.pricing?.billing_mode==='video'&&g.video_rate_independent) }
}))
const baseOnly=computed(()=>props.channelOnly && ['image','video'].includes(mode.value))
const tiers=computed(()=>[...(model.value.pricing?.intervals??[])].sort((a,b)=>a.min_tokens-b.min_tokens))
const pricing=computed(()=>{
  const base=model.value.pricing, iv=tiers.value[tier.value]
  return base && iv ? resolveIntervalPrices(iv,base) : base
})
const periods=computed(()=>mode.value==='token'?model.value.time_pricing?.periods??[]:[])
const effectiveRate = computed(() => {
  const r=baseOnly.value?1:rateFor(offer.value), p=periods.value[period.value]
  return p ? Math.round(r * p.multiplier * 1000) / 1000 : r
})
function price(value?:number|null){
  return value==null?'—':formatScaled(value*effectiveRate.value,mode.value==='token'?1e6:1,2)
}
const writes=['cache_write_price','cache_write_1h_price','cache_write_12h_price'] as const
const write=ref<typeof writes[number]>(writes[0])
const durations=computed(()=>writes.filter(k=>pricing.value?.[k]!=null))
watch(durations,ds=>{if(!ds.includes(write.value))write.value=ds[0]??writes[0]},{immediate:true})
const fields=computed(()=>['input_price','output_price',write.value,'cache_read_price'] as const)
const labels=computed(()=>({input_price:zh.value?'输入':'Input',output_price:zh.value?'输出':'Output',cache_read_price:zh.value?'缓存读':'Read',}))
const durationLabel = {cache_write_price:'5m',cache_write_1h_price:'1h',cache_write_12h_price:'12h'}
// A reference tier must cover the entire selected channel interval. Never
// extrapolate across a breakpoint or substitute another cache duration.
const prices = computed(() => fields.value.map(key => {
  const paid = price(pricing.value?.[key])
  const official = model.value.official_pricing
  const intervals = official?.intervals ?? []
  const selected = tiers.value[tier.value]
  const matches = intervals.filter(iv =>
    iv.min_tokens <= (selected?.min_tokens ?? 0) &&
    (iv.max_tokens ?? Infinity) >= (selected?.max_tokens ?? Infinity)
  )
  const tiered = intervals.length && (!key.startsWith('cache_') || intervals.some(iv => iv[key] != null))
  const raw = tiered ? (matches.length === 1 ? matches[0][key] : null) : official?.[key]
  const reference = raw == null || paid === '—' ? null : formatScaled(raw, 1e6, 2)
  // Compare at display precision so identical formatted amounts never imply a discount.
  const lower = reference != null && Number(paid.slice(1)) < Number(reference.slice(1))
  return { key, paid, reference, lower }
}))
</script>
<style scoped>
.reference-price {
  display: block;
  margin-top: 4px;
  color: var(--leyia-quiet);
  font-size: 11px;
  line-height: 1.5;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}
.reference-price s { text-decoration-thickness: 1px; }
.model-tile { container-type:inline-size }
.write-label { display:inline-flex; align-items:baseline; gap:3px; white-space:nowrap }
.write-label select { font:inherit; color:inherit; background:transparent; border:0; padding:0; cursor:pointer; border-radius:3px }
.write-label select:focus-visible { outline:2px solid var(--leyia-accent) }
@container (max-width:410px) {
  .model-tile .price-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
}
.use-model { display:inline-flex; align-items:center; gap:5px; font-size:13px; font-weight:550; color:var(--leyia-accent); min-height:32px }
.use-model:hover { text-decoration:underline; text-underline-offset:3px }
.model-tile .tile-choices.tiered { flex-wrap:wrap }
.tiered :deep(.rates) { flex:1 1 152px }
.tile-choices select, .price-extra select { max-width:100%; min-width:0 }
.model-tile:focus-within, .model-row:focus-within { position:relative; z-index:5 }
.model-row {
  display:grid;
  grid-template-columns:minmax(0, 1fr) minmax(190px, .87fr) minmax(410px, 1.8fr) 100px;
  grid-template-areas:'name rates prices action' 'options rates prices action' 'note note note note';
  align-items:center; column-gap:20px; padding:13px 18px;
  color:var(--leyia-ink); font-size:13px; font-variant-numeric:tabular-nums;
}
.model-row + .model-row { border-top:1px solid var(--leyia-rule) }
.model-row:first-child { border-radius:12px 12px 0 0 }
.model-row:last-child { border-radius:0 0 12px 12px }
.model-row:only-child { border-radius:12px }
.model-row:focus-within { background:var(--leyia-wash) }
@media (hover:hover) { .model-row:hover { background:color-mix(in srgb,var(--leyia-wash) 65%,var(--leyia-surface)) } }
@media (prefers-reduced-motion:no-preference) { .model-row { transition:background-color .13s ease } }
.row-name { display:flex; gap:10px; align-items:center; grid-area:name; min-width:0 }
.row-name > :first-child { flex:none }
.copy-model { display:flex; align-items:center; gap:6px; min-height:25px; max-width:100%; text-align:start; font-weight:600; font-size:14px; line-height:1.35 }
.copy-model span { overflow-wrap:anywhere }
.copy-model svg { flex:none; color:var(--leyia-quiet) }
.copy-model:hover, .copy-model:focus-visible { color:var(--leyia-accent) }
.row-meta,.model-row .base-only { color:var(--leyia-quiet); font-size:12px; line-height:1.5 }
.model-row .tile-choices { grid-area:rates; display:grid; grid-template-columns:minmax(0,1fr); margin:0; gap:5px }
.model-row .price-grid { grid-area:prices; border:0; padding:0; gap:10px }
.model-row .price-grid > div { min-width:0; overflow-wrap:anywhere }
.model-row .price-grid b { font-size:14px; font-weight:600; line-height:1.4; margin-top:2px }
.model-row .reference-price { margin-top:1px; font-size:11px }
.model-row .price-extra { grid-area:options; margin:4px 0 0 30px; gap:4px }
.model-row .base-only { grid-area:note; margin-top:6px }
.model-row :is(.tile-choices, .price-extra) select { background:var(--leyia-paper); border:1px solid var(--leyia-rule); color:var(--leyia-ink); font-size:12px; border-radius:7px; padding:4px 6px }
.model-row footer { grid-area:action; justify-content:flex-end }
@container catalog (max-width: 1010px) {
  .model-row { grid-template-columns:minmax(0,1fr) minmax(0,1fr) auto; grid-template-areas:'name rates action' 'options rates action' 'prices prices prices' 'note note note'; column-gap:14px }
  .model-row .price-grid { margin-top:10px }
}
@container catalog (max-width: 650px) {
  .model-row { padding:14px; grid-template-columns:minmax(0,1fr) auto; grid-template-areas:'name action' 'options options' 'rates rates' 'prices prices' 'note note'; column-gap:8px }
  .model-row .tile-choices { margin-top:9px; display:flex; flex-wrap:wrap }
  .model-row .price-extra { margin-left:0 }
  .model-row .price-grid { gap:8px; grid-template-columns:repeat(2,minmax(0,1fr)) }
  .model-row .price-grid .col-span-4 { grid-column:1/-1 }
  .model-row .reference-price { display:block }
  .row-name { align-items:flex-start; gap:6px }
  .row-name > :first-child { margin-top:2px }
  .model-row .use-model { font-size:12px; min-height:38px }
}
</style>
