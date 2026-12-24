<template>
<section class="card self-check">
  <header><div><h2>{{tr('检查我的调用环境','Check my setup')}}</h2><p>{{tr('只读检查地址、密钥状态、余额和最近 5 条用量。不发送模型请求。','Read-only check of endpoint, key status, balance and five recent usage records. No model calls.')}}</p></div>
  <button data-testid="check-run" class="btn btn-primary" :disabled="busy" @click="run">{{busy?t('common.loading'):done?tr('重新检查','Check again'):tr('开始自检','Run checks')}}</button></header>
  <div aria-live="polite" v-if="done">
    <section v-for="item in results" :key="item.id" class="check-row">
      <b>{{item.label}}</b><span :class="[item.state, 'outcome']">
        <svg width="16" height="16" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" aria-hidden="true">
          <circle cx="10" cy="10" r="8.5" opacity=".45" />
          <path v-if="item.state === 'ok'" d="m6 10 3 3 5-6" pathLength="1" class="check-path" />
          <path v-else-if="item.state === 'review'" d="M10 6v4m0 3v.2" />
          <path v-else d="M7 10h6" />
        </svg>{{states[item.state]}}</span><p>{{item.message}}</p><router-link :to="item.path">{{item.action}} →</router-link>
    </section>
    <footer><small>{{done}} · {{tr('有记录不代表当前配置一定可用','Past activity does not prove connectivity.')}}</small><button class="btn btn-secondary" @click="copyToClipboard(summary)">{{tr('复制脱敏结果','Copy safe results')}}</button></footer>
  </div>
</section>
</template>
<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {useAuthStore,useAppStore} from '@/stores'
import {keysAPI} from '@/api/keys'
import {usageAPI} from '@/api/usage'
import {endpoint} from '../connect/clients'
import {useClipboard} from '@/composables/useClipboard'
import {hitRate} from './metrics'
const auth=useAuthStore(),app=useAppStore(),{locale,t}=useI18n(),{copyToClipboard}=useClipboard()
const tr=(a:string,b:string)=>locale.value==='zh'?a:b
const states=computed(()=>({ok:tr('已核对','Checked'),review:tr('需留意','Review'),unknown:tr('无法确认','Unknown')}))
type State='ok'|'review'|'unknown'
type Result={id:string;label:string;state:State;message:string;path:string;action:string}
const busy=ref(false),done=ref(''),results=ref<Result[]>([])
const summary=computed(()=>JSON.stringify(Object.fromEntries(results.value.map(r=>[r.id,r.state])),null,2))
let seq=0
watch(()=>[auth.user?.id,locale.value],([id,lang],[prev,old])=>{if(id!==prev||lang!==old){seq++;done.value='';results.value=[];busy.value=false}})
async function run(){
 if(busy.value||!auth.isAuthenticated)return
 busy.value=true;done.value='';const current=++seq
 const simple=auth.isSimpleMode
 const [keys,profile,logs]=await Promise.allSettled([keysAPI.list(1,100,{status:'active'}),simple?null:auth.refreshUser(),simple?null:usageAPI.list(1,5)])
 if(current!==seq)return
 const rows:Result[]=[]
 const add=(id:string,label:string,state:State,message:string,path:string,action:string)=>rows.push({id,label,state,message,path,action})
 const root=endpoint(app.apiBaseUrl||location.origin)
 add('address',tr('接入地址','Endpoint'),root?'ok':'review',root?tr('地址格式有效，未测试网络连通性。','Valid URL format. Network not tested.'):tr('地址格式异常，请核对站点配置。','Check the configured address.'),'/connect',t('nav.connect'))
 const items=keys.status==='fulfilled'?keys.value?.items:null
 const valid=items?.some(k=>k.status==='active'&&(!k.expires_at||Date.parse(k.expires_at)>Date.now())&&(!k.quota||k.quota_used<k.quota))
 add('keys',t('nav.apiKeys'),!items?'unknown':valid?'ok':'review',!items?tr('密钥状态读取失败。','Key status unavailable.'):valid?tr('发现活跃密钥，仍需核对分组与模型权限。','Active key found. Verify group access.'):tr('前 100 条活跃密钥中未找到可用项，请核对有效期和额度。','Check expiry and quota. No eligible key among the first 100.'),'/keys',t('nav.apiKeys'))
 if(!simple){
 const balance=profile.status==='fulfilled'?auth.user?.balance:null
 const low=balance!=null && balance<=(auth.user?.balance_notify_threshold??0)
 add('wallet',t('dashboard.balance'),balance==null?'unknown':low?'review':'ok',balance==null?tr('余额读取失败。','Balance unavailable.'):low?tr('余额已到提醒线。订阅额度需另行核对。','Check balance and any subscription allowance.'):tr('高于提醒线，不代表足够支付下一次请求。','Above threshold. Next request cost may vary.'),'/dashboard',t('nav.dashboard'))
 const usage=logs.status==='fulfilled'?logs.value?.items:null
 add('usage',t('nav.usage'),!usage||!usage.length?'unknown':'ok',!usage?tr('用量读取失败。','Usage unavailable.'):usage.length?tr('已找到近期记录，可逐条核对费用和耗时。','Recent records available. Inspect charges and latency.'):tr('尚无用量记录，先核对客户端设置。','No records yet. Check your client setup.'),usage?.length?'/usage':'/connect',usage?.length?t('nav.usage'):t('nav.connect'))
 const ratios=usage?.map(hitRate).filter(n=>n!=null)??[]
 add('cache',tr('缓存读取','Cache reads'),!ratios.length?'unknown':ratios.some(n=>n>0)?'ok':'review',!ratios.length?tr('缺少有效输入数据。','Insufficient input data.'):ratios.some(n=>n>0)?tr('最近样本中有缓存读取。','Cache reads present in the sample.'):tr('样本中未命中；新前缀也可能导致此情况。','No hits in sample. A new prefix can explain this.'),'/help/cache',tr('检查缓存','Review cache'))
 }
 results.value=rows;done.value=new Date().toLocaleTimeString();busy.value=false
}
</script>
<style scoped>
.outcome {display:inline-flex;align-items:center;gap:6px}
@media(prefers-reduced-motion:no-preference){.check-path{stroke-dasharray:1;animation:trace-result .28s ease-out}}
@keyframes trace-result{from{stroke-dashoffset:1}to{stroke-dashoffset:0}}
.self-check{padding:20px;margin-bottom:24px}header,footer{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}h2{font-size:20px;font-weight:650}p,small{color:var(--leyia-quiet);font-size:13px;line-height:1.7}.check-row{display:grid;grid-template-columns:110px 100px 1fr auto;align-items:center;gap:10px;border-top:1px solid var(--leyia-rule);padding:14px 0;font-size:14px}header{padding-bottom:10px}footer{margin-top:10px}a,.unknown{color:var(--leyia-accent)}.ok{color:#15966c}.review{color:#c47c15}@media(max-width:700px){.check-row{grid-template-columns:1fr auto}.check-row p{grid-column:1/-1}}
</style>
