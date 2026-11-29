<script setup>
import { computed, ref } from 'vue'
import { ElDialog } from 'element-plus'
import { UiButton } from '../ui/index.js'
import { centsToChineseRMB } from './chineseMoney.js'
import { formatCents, lineCents, quoteCents } from './quoteMoney.js'

const props = defineProps({
  open: { type: Boolean, default: false },
  mode: { type: String, default: 'quote' }, // 'quote' | 'acceptance'
  project: { type: Object, default: null },
  quote: { type: Object, default: null },
})
const emit = defineEmits(['close'])

const sheetRef = ref(null)

const supplierName = computed(() => props.project?.resellerName || '天津助飞企业咨询管理有限公司')
const customerName = computed(() => props.project?.customerName || '合作采购企业')
const manufacturerName = computed(() => props.project?.manufacturerName || '畅捷通')
const showZhufeiLogo = computed(() => supplierName.value.includes('助飞'))
const todayDate = computed(() => new Date().toLocaleDateString('sv-SE', { timeZone: 'Asia/Shanghai' }))

const totalCents = computed(() => props.quote ? quoteCents(props.quote.total) : 0n)
const totalFormatted = computed(() => formatCents(totalCents.value))
const totalChinese = computed(() => centsToChineseRMB(totalCents.value))

const docTitle = computed(() =>
  props.mode === 'acceptance' ? '软件项目实施交付验收单' : '软件采购与实施方案报价单',
)

const docCode = computed(() => {
  if (props.mode === 'acceptance') {
    return `ACC-${props.project?.order?.id || props.project?.id || '001'}`
  }
  return props.quote?.id || `QT-${props.project?.id || '001'}`
})

function printDocument() {
  const node = sheetRef.value
  if (!node || typeof document === 'undefined') return

  const iframe = document.createElement('iframe')
  iframe.style.position = 'fixed'
  iframe.style.right = '0'
  iframe.style.bottom = '0'
  iframe.style.width = '0'
  iframe.style.height = '0'
  iframe.style.border = '0'
  iframe.setAttribute('aria-hidden', 'true')
  document.body.appendChild(iframe)

  const doc = iframe.contentWindow?.document
  if (!doc) {
    iframe.remove()
    return
  }

  doc.open()
  doc.write(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <title>${docTitle.value} - ${docCode.value}</title>
  <style>
    @page { size: A4 portrait; margin: 14mm 16mm; }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      font-family: "PingFang SC", "Microsoft YaHei", "Noto Sans SC", sans-serif;
      color: #0f172a;
      background: #ffffff;
      -webkit-print-color-adjust: exact;
      print-color-adjust: exact;
    }
    .print-sheet { padding: 4px; }
    .print-letterhead {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 16px;
      padding-bottom: 14px;
      border-bottom: 2px solid #1e3a8a;
    }
    .print-brand { display: flex; align-items: center; gap: 12px; }
    .print-brand img { width: 46px; height: 46px; object-fit: contain; }
    .print-brand-text strong { display: block; font-size: 18px; color: #0f172a; }
    .print-brand-text span { font-size: 12px; color: #475569; }
    .print-doc-badge { text-align: right; font-size: 12px; color: #475569; line-height: 1.6; }
    .print-title { text-align: center; margin: 18px 0 14px; font-size: 21px; letter-spacing: 2px; color: #0f172a; }
    .print-meta-grid {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 8px 20px;
      padding: 12px 14px;
      border: 1px solid #cbd5e1;
      border-radius: 6px;
      background: #f8fafc;
      font-size: 13px;
      margin-bottom: 16px;
    }
    .print-meta-grid div { display: flex; gap: 6px; }
    .print-meta-grid dt { color: #64748b; min-width: 78px; }
    .print-meta-grid dd { margin: 0; font-weight: 600; color: #0f172a; }
    .print-table {
      width: 100%;
      border-collapse: collapse;
      font-size: 13px;
      margin-bottom: 14px;
    }
    .print-table th, .print-table td {
      padding: 9px 10px;
      border: 1px solid #cbd5e1;
      text-align: left;
    }
    .print-table th { background: #f1f5f9; font-weight: 600; color: #1e293b; }
    .print-table .num { text-align: right; font-variant-numeric: tabular-nums; }
    .print-total-row td { background: #f8fafc; font-weight: 700; }
    .print-notes {
      padding: 11px 14px;
      border: 1px solid #cbd5e1;
      border-radius: 6px;
      font-size: 12.5px;
      line-height: 1.65;
      color: #334155;
      margin-bottom: 20px;
    }
    .print-notes h4 { margin: 0 0 6px; font-size: 13px; color: #0f172a; }
    .print-notes p { margin: 3px 0; white-space: pre-wrap; }
    .print-seals {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 24px;
      margin-top: 24px;
    }
    .print-seal-box {
      padding: 14px 16px;
      min-height: 128px;
      border: 1px dashed #94a3b8;
      border-radius: 6px;
      font-size: 13px;
      line-height: 1.9;
    }
    .print-seal-box strong { display: block; margin-bottom: 8px; color: #0f172a; }
  </style>
</head>
<body>${node.outerHTML}</body>
</html>`)
  doc.close()

  setTimeout(() => {
    iframe.contentWindow?.focus()
    iframe.contentWindow?.print()
    setTimeout(() => iframe.remove(), 1200)
  }, 180)
}
</script>

<template>
  <ElDialog
    :model-value="open"
    :title="`${docTitle}预览`"
    width="min(820px, calc(100vw - 24px))"
    align-center
    @close="emit('close')"
  >
    <div v-if="project" class="print-dialog-wrap">
      <article ref="sheetRef" class="print-sheet" :aria-label="docTitle">
        <header class="print-letterhead">
          <div class="print-brand">
            <img v-if="showZhufeiLogo" src="/brand/zhufei-logo.png" alt="" width="46" height="46" />
            <div class="print-brand-text">
              <strong>{{ supplierName }}</strong>
              <span>{{ manufacturerName }}授权数字化服务商 · 商务与交付凭证</span>
            </div>
          </div>
          <div class="print-doc-badge">
            <div>单据编号：<strong>{{ docCode }}</strong></div>
            <div>出具日期：{{ todayDate }}</div>
          </div>
        </header>

        <h2 class="print-title">{{ docTitle }}</h2>

        <dl class="print-meta-grid">
          <div><dt>采购单位：</dt><dd>{{ customerName }}</dd></div>
          <div><dt>服务供方：</dt><dd>{{ supplierName }}</dd></div>
          <div><dt>项目名称：</dt><dd>{{ project.title }}（#{{ project.id }}）</dd></div>
          <div><dt>选用产品：</dt><dd>{{ project.productName || '畅捷通企业云服务' }}</dd></div>
          <template v-if="mode === 'quote' && quote">
            <div><dt>报价版本：</dt><dd>V{{ quote.version }}（有效至 {{ quote.validUntil }}）</dd></div>
            <div><dt>预计交付：</dt><dd>合同确认后 {{ quote.deliveryDays }} 个自然日</dd></div>
          </template>
          <template v-else>
            <div><dt>正式订单：</dt><dd>{{ project.order?.id || '已立项履约' }}</dd></div>
            <div><dt>当前状态：</dt><dd>{{ project.stageLabel || '实施验收阶段' }}</dd></div>
          </template>
        </dl>

        <template v-if="mode === 'quote' && quote">
          <table class="print-table">
            <thead>
              <tr>
                <th style="width: 52px;">序号</th>
                <th>软件授权与实施交付明细</th>
                <th class="num" style="width: 76px;">数量</th>
                <th class="num" style="width: 120px;">含税单价</th>
                <th class="num" style="width: 130px;">小计金额</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(line, idx) in quote.lines" :key="idx">
                <td>{{ idx + 1 }}</td>
                <td>{{ line.label }}</td>
                <td class="num">{{ line.quantity }}</td>
                <td class="num">{{ formatCents(quoteCents(line.unitPrice)) }}</td>
                <td class="num">{{ formatCents(lineCents(line)) }}</td>
              </tr>
              <tr class="print-total-row">
                <td colspan="2">价税合计（大写）：{{ totalChinese }}</td>
                <td colspan="3" class="num">合计：{{ totalFormatted }}</td>
              </tr>
            </tbody>
          </table>

          <section class="print-notes">
            <h4>商务与交付说明</h4>
            <p v-if="quote.note">{{ quote.note }}</p>
            <p>1. 本报价单包含所列软件正式授权许可及代理商本地化建账、初始化配置与关键岗位操作培训。</p>
            <p>2. 本报价单自出具之日起至 {{ quote.validUntil }} 内有效，双方盖章或在线审批确认后即作为正式采购订单锁价依据。</p>
          </section>
        </template>

        <template v-else>
          <table class="print-table">
            <thead>
              <tr>
                <th style="width: 150px;">核验阶段</th>
                <th>交付核验内容与执行记录</th>
                <th style="width: 100px;">核验状态</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td>采购需求范围</td>
                <td>{{ project.requirement || '按项目立项约定范围执行' }}</td>
                <td>已核对</td>
              </tr>
              <tr>
                <td>原厂授权供货</td>
                <td>{{ project.supplyNote || '软件云端租户与正式授权许可已开通交接' }}</td>
                <td>已开通</td>
              </tr>
              <tr>
                <td>本地化实施与培训</td>
                <td>{{ project.implementationNote || '已完成核心业务流程配置、期初数据导入及关键岗位实操培训' }}</td>
                <td>已交付</td>
              </tr>
            </tbody>
          </table>

          <section class="print-notes">
            <h4>项目验收确认结论</h4>
            <p>经供需双方共同核验，上述软件产品授权数量、核心业务模块配置、期初账套初始化及关键用户培训均已按约定标准完成交付，系统运行正常，具备正式上线运行条件。</p>
          </section>
        </template>

        <section class="print-seals">
          <div class="print-seal-box">
            <strong>供方 / 实施服务方（签字盖章）</strong>
            <div>单位名称：{{ supplierName }}</div>
            <div>经办代表：____________________</div>
            <div>签署日期：{{ todayDate }}</div>
          </div>
          <div class="print-seal-box">
            <strong>需方 / 采购验收方（签字盖章）</strong>
            <div>单位名称：{{ customerName }}</div>
            <div>授权代表：____________________</div>
            <div>签署日期：____ 年 __ 月 __ 日</div>
          </div>
        </section>
      </article>

      <footer class="print-dialog-actions">
        <UiButton @click="emit('close')">关闭预览</UiButton>
        <UiButton variant="primary" icon="print" @click="printDocument">打印 / 导出 PDF</UiButton>
      </footer>
    </div>
  </ElDialog>
</template>

<style scoped>
.print-dialog-wrap {
  display: grid;
  gap: 16px;
}
.print-sheet {
  padding: 20px 22px;
  border: 1px solid #dbe3ef;
  border-radius: 10px;
  background: #ffffff;
  color: #0f172a;
}
.print-letterhead {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-bottom: 12px;
  border-bottom: 2px solid #1e3a8a;
}
.print-brand {
  display: flex;
  align-items: center;
  gap: 12px;
}
.print-brand img {
  width: 44px;
  height: 44px;
  object-fit: contain;
}
.print-brand-text strong {
  display: block;
  font-size: 17px;
  color: #0f172a;
}
.print-brand-text span {
  font-size: 12px;
  color: #475569;
}
.print-doc-badge {
  text-align: right;
  font-size: 12px;
  color: #475569;
  line-height: 1.55;
}
.print-title {
  margin: 16px 0 12px;
  text-align: center;
  font-size: 20px;
  letter-spacing: 1.5px;
  color: #0f172a;
}
.print-meta-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 7px 18px;
  margin: 0 0 14px;
  padding: 11px 14px;
  border: 1px solid #cbd5e1;
  border-radius: 8px;
  background: #f8fafc;
  font-size: 13px;
}
.print-meta-grid div {
  display: flex;
  gap: 6px;
}
.print-meta-grid dt {
  color: #64748b;
  min-width: 74px;
}
.print-meta-grid dd {
  margin: 0;
  font-weight: 600;
  color: #0f172a;
}
.print-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
  margin-bottom: 14px;
}
.print-table th,
.print-table td {
  padding: 8px 10px;
  border: 1px solid #cbd5e1;
  text-align: left;
}
.print-table th {
  background: #f1f5f9;
  font-weight: 600;
  color: #1e293b;
}
.print-table .num {
  text-align: right;
  font-variant-numeric: tabular-nums;
}
.print-total-row td {
  background: #f8fafc;
  font-weight: 700;
}
.print-notes {
  padding: 10px 13px;
  border: 1px solid #cbd5e1;
  border-radius: 8px;
  font-size: 12.5px;
  line-height: 1.6;
  color: #334155;
}
.print-notes h4 {
  margin: 0 0 5px;
  font-size: 13px;
  color: #0f172a;
}
.print-notes p {
  margin: 3px 0;
  white-space: pre-wrap;
}
.print-seals {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 16px;
  margin-top: 16px;
}
.print-seal-box {
  padding: 12px 14px;
  border: 1px dashed #94a3b8;
  border-radius: 8px;
  font-size: 12.5px;
  line-height: 1.85;
}
.print-seal-box strong {
  display: block;
  margin-bottom: 6px;
  color: #0f172a;
}
.print-dialog-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}
</style>
