<template>
  <section class="guides" :aria-label="locale === 'zh' ? '常见问题' : 'Frequently asked questions'">
    <article v-for="([title, questions], i) in sections" :key="title">
      <h3><span aria-hidden="true">0{{ i + 1 }}</span>{{ title }}</h3>
      <dl>
        <div v-for="[question, answer] in questions" :key="question">
          <dt>{{ question }}</dt>
          <dd>{{ answer }}</dd>
        </div>
      </dl>
    </article>
  </section>
</template>
<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
const {locale}=useI18n()
const sections=computed<[string,string[][]][]>(()=>locale.value==='zh'?[
 ['开通',[['余额、套餐和赠送额度怎么选？','按次使用先查看余额；稳定使用比较订阅窗口与重置时间。赠送规则以本站结算页为准。'],['付款后未到账','先查订单状态与支付币种，处理中不要重复支付。'],['发票与对公付款','通过本站公开联系方式咨询，支持范围以运营方为准。']]],
 ['配置',[['接入地址填什么？','复制接入中心对应工具的地址。不要重复追加版本路径。'],['Codex 和 Claude Code 怎么配置？','在接入中心选工具，导入后本机填密钥，或按手动说明合并配置。'],['多设备共用密钥？','建议分设备管理密钥，检查 IP 限制和并发上限。'],['快速档位如何开启？','先确认分组与模型是否支持，再核对客户端档位与价格。']]],
 ['调用',[['401 认证失败','检查占位符是否替换、密钥是否过期、客户端是否重启。'],['429 频率受限','降低并发，按服务端提示退避后再试。'],['504 网关超时','核对发生时间及渠道状态。先查记录再决定是否重试。'],['输出被截断','检查输出上限、上下文长度、连接中断和客户端超时。'],['402 付款或额度限制','按响应提示检查余额、套餐窗口、密钥额度。']]],
 ['计费',[['实扣与预期不同','在记录详情核对扣费来源、媒体项目和历史标准费用。'],['价格和倍率','模型广场区分分组默认、专属、时段及阶梯；不使用现价重算旧账。'],['为什么没有命中缓存？','检查前缀是否变化、有效期、模型和路由是否一致。'],['如何申请退款？','先确认订单和退款资格。有退款入口时从订单发起，否则咨询运营方。']]]
]:[
 ['Getting started',[['Balance or plan?','Compare pay-as-you-go with recurring quotas and reset times. Check bonus terms at checkout.'],['Payment not credited','Verify status and currency before paying again.'],['Invoicing','Ask site support about invoice and business transfer options.']]],
 ['Setup',[['Base URL','Use the client-specific URL. Avoid duplicate version paths.'],['Codex and Claude Code','Choose the app in Connect. Enter credentials locally or merge the manual template.'],['Multiple devices','Use separate keys. Check IP rules and concurrency.'],['Fast tiers','Verify model and group eligibility and pricing first.']]],
 ['Requests',[['401','Check placeholders, expiry and restart the client.'],['429','Reduce concurrency and follow retry guidance.'],['504','Check channel health and usage before retrying.'],['Truncated output','Review limits, context and connection timeouts.'],['402','Check balance, plan window and key quota.']]],
 ['Billing',[['Unexpected costs','Check historical line items and billing source.'],['Multipliers','Separate group, personal, time and tier rates. Do not reprice history.'],['Cache misses','Check shared prefix, expiry, model and route.'],['Refunds','Check eligibility in orders or contact the operator.']]]
])
</script>
<style scoped>
.guides {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  margin-top: 24px;
  column-gap: clamp(24px, 4vw, 50px);
  row-gap: 32px;
}
h3 {
  display: flex;
  align-items: baseline;
  gap: 12px;
  border-bottom: 1px solid var(--leyia-rule);
  padding: 0 0 12px;
  font-size: 18px;
  font-weight: 650;
}
h3 span {
  font: 600 13px ui-monospace, monospace;
  color: var(--leyia-accent);
}
dl { margin: 0 }
dl > div {
  display: grid;
  grid-template-columns: minmax(0, 34%) minmax(0, 1fr);
  align-items: baseline;
  gap: 16px;
  padding: 14px 0;
  font-size: 14px;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
dl > div + div { border-top: 1px solid color-mix(in srgb, var(--leyia-rule) 70%, transparent) }
dt { font-weight: 600; text-wrap: pretty }
dd { color: var(--leyia-quiet) }
@media(max-width: 970px) {
  .guides { grid-template-columns: 1fr; row-gap: 20px }
}
@media(max-width: 560px) {
  dl > div { grid-template-columns: 1fr; gap: 4px; padding: 12px 0 }
}
</style>
