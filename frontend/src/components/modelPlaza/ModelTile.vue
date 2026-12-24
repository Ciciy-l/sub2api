<template>
  <article class="model-tile card">
    <div class="tile-heading"><PlatformIcon :platform="model.platform as GroupPlatform" size="sm" />
      <button :title="model.name" @click="copyToClipboard(model.name)">{{ model.name }}</button>
      <small>{{ label(mode) }}</small>
    </div>
    <div class="tile-choices">
      <RatePicker :items="choices" :value="offer.group.id" @choose="chosen=$event;tier=0;period=-1;write='cache_write_price'" />
      <select v-if="tiers.length" v-model="tier" aria-label="Price tier">
        <option v-for="(iv,i) in tiers" :key="i" :value="i">{{ iv.tier_label || (iv.max_tokens == null ? '>'+iv.min_tokens.toLocaleString() : '≤'+iv.max_tokens.toLocaleString()) }}</option>
      </select>
    </div>
    <small v-if="baseOnly">{{zh?'渠道基础单价，未提供媒体独立倍率':'Base price only · media multiplier unavailable'}}</small>
    <div class="price-grid" aria-live="polite">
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
            <template v-if="cell.lower">{{ zh ? '原价' : 'List' }} <s>{{ cell.reference }}</s></template>
            <template v-else>{{ zh ? '官方' : 'Official' }} {{ cell.reference }}</template>
          </small>
        </div>
      </template>
      <div v-else class="col-span-4"><span>{{ label(mode) }}</span><b>{{ price(pricing?.per_request_price) }}</b></div>
    </div>
    <div v-if="periods.length" class="price-extra">
      <select v-if="periods.length" v-model="period" aria-label="Pricing period">
        <option :value="-1">{{ zh?'标准时段':'Standard' }}</option>
        <option v-for="(p,i) in periods" :key="i" :value="i">{{ p.start_time }}–{{ p.end_time }} ×{{ p.multiplier }}</option>
      </select>
      <small v-if="period>=0">{{ model.time_pricing?.timezone }} {{ model.time_pricing?.weekdays_only ? (zh?'工作日':'Weekdays'):'' }}</small>
    </div>
    <footer><span>USD / {{ mode==='token' ? (zh?'百万 Tokens':'1M tokens') : mode==='image' ? (zh?'张':'image') : (zh?'次':'request') }}</span>
      <router-link to="/connect" class="text-primary-600 dark:text-primary-300" @click="choose">{{ zh?'使用此模型':'Use model' }} →</router-link>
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
type Offer = {group: ModelPlazaGroup; model: PlazaModel}
const props=defineProps<{offers: Offer[]; channelOnly?:boolean}>()
const {locale}=useI18n(), zh=computed(()=>locale.value==='zh')
const {copyToClipboard}=useClipboard()
const chosen=ref(props.offers[0].group.id), tier=ref(0), period=ref(-1)
const offer=computed(()=>props.offers.find(o=>o.group.id===chosen.value)??props.offers[0])
const model=computed(()=>offer.value.model)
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
  .price-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
}
</style>
