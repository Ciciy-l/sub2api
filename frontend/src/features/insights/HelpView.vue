<template>
  <AppLayout>
    <SelfCheck />
    <div class="helpdesk">
      <nav>
        <router-link v-for="(item,i) in entries" :key="topics[i]" :to="'/help/'+topics[i]" :class="{active:i===index}">{{ item[0] }}</router-link>
      </nav>
      <article class="card">
        <h2>{{ current[0] }}</h2>
        <ul><li v-for="step in current.slice(1)" :key="step">{{ step }}</li></ul>
      </article>
    </div>
    <Stages />
  </AppLayout>
</template>
<script setup lang="ts">
import SelfCheck from './SelfCheck.vue'
import Stages from './Stages.vue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import { topics, type Topic } from './metrics'
const route = useRoute()
const { locale } = useI18n()
const zh=computed(()=>locale.value==='zh'),index=computed(()=>Math.max(0,topics.indexOf(route.params.topic as Topic)))
const entries=computed(()=>zh.value?[
 ['调用错误','401 / 403　确认密钥有效且分组已授权。','404　核对模型 ID 和地址，避免重复 /v1。','429　检查并发和额度，降低频率后重试。'],
 ['慢响应','比较同模型相近时间的首字与总耗时。','首字占比高时查看同期渠道表现，不凭一次请求判断原因。','后续时间长时比较输出量、流式设置和网络。'],
 ['计费差异','查看当次标准费用、倍率和实扣。','核对订阅或余额来源，留意媒体与按次计费。','当前价目不能还原历史价格。'],
 ['缓存未命中','检查请求是否保留相同前缀。','比较读取、创建和缓存有效期。','没有记录的字段不能当成零。'],
 ['充值与到账','核对订单状态、原币种及支付时间。','未确认到账前避免重复支付。','异常时通过站内联系方式核对订单，不发送付款凭证原图。'],
 ['客户端配置','核对目标应用和服务地址。','本机填写密钥后重启客户端。','管理器未打开时回到工具教程手动配置。']
]:[
 ['API errors','401 / 403 · Verify key and group access.','404 · Verify model ID and avoid duplicate /v1.','429 · Review limits before retrying.'],
 ['Slow responses','Compare first and total time for similar requests.','Compare channel health over the same period.','Check output length, streaming and network.'],
 ['Billing','Compare standard cost, multiplier and actual charge.','Verify wallet or subscription and media charges.','Current prices cannot explain past charges.'],
 ['Cache misses','Check for a stable prefix.','Compare cache reads, writes and TTL.','Missing values are not zero.'],
 ['Payments','Check order state, currency and time.','Avoid duplicate payments.','Contact support without sharing raw receipts.'],
 ['Clients','Check app and endpoint.','Set credentials locally and restart.','Use manual setup if the manager did not open.']])
const current=computed(()=>entries.value[index.value])
</script>
<style scoped>
.helpdesk{display:grid;grid-template-columns:180px minmax(0,1fr);gap:20px}
nav{display:flex;flex-direction:column;gap:2px}
nav a{padding:9px 12px;border-radius:8px;white-space:nowrap;font-size:14px}
.active{background:var(--leyia-wash);color:var(--leyia-accent);font-weight:600}
article{padding:clamp(18px,3vw,32px)}h2{font-weight:650;font-size:20px}
ul{list-style:disc;padding-left:1.15em;margin-top:18px}
li{margin:12px 0;line-height:1.8;font-size:14px}li::marker{color:var(--leyia-quiet)}
@media(max-width:700px){.helpdesk{grid-template-columns:1fr;gap:12px}nav{display:grid;grid-template-columns:repeat(3,1fr)}nav a{white-space:normal;text-align:center;padding:9px 2px}}
</style>
