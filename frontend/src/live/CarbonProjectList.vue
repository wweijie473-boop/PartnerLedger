<script setup>
import { onMounted } from 'vue'
import { UiButton } from '../ui/index.js'
import { statusTone } from '../ui/statusTone.js'

defineProps({ projects: { type: Array, required: true }, showCustomer: Boolean })
defineEmits(['open'])

const tagTypes = { success: 'green', warning: 'warm-gray', info: 'blue', neutral: 'gray' }

onMounted(() => {
  if (!customElements.get('cds-tag')) {
    import('@carbon/web-components/es/components/tag/tag.js').catch(error => {
      console.error('Carbon 状态标签加载失败', error)
    })
  }
})
</script>

<template>
  <div class="carbon-project-table-wrap">
    <table class="carbon-project-table" :class="{ 'has-customer': showCustomer }" role="table" aria-label="项目列表">
      <thead role="rowgroup">
        <tr role="row">
          <th scope="col" role="columnheader">项目</th>
          <th v-if="showCustomer" scope="col" role="columnheader">客户</th>
          <th scope="col" role="columnheader">当前状态</th>
          <th scope="col" role="columnheader">下一步</th>
          <th scope="col" role="columnheader">目标日期</th>
          <th scope="col" role="columnheader">操作</th>
        </tr>
      </thead>
      <tbody role="rowgroup">
        <tr v-for="item in projects" :key="item.id" role="row">
          <th class="carbon-project-name" scope="row" role="rowheader">
            {{ item.title }}
            <small>编号 {{ item.id }}</small>
          </th>
          <td v-if="showCustomer" class="carbon-project-customer" role="cell">{{ item.customerName || '—' }}</td>
          <td class="carbon-project-status" role="cell">
            <cds-tag :type="tagTypes[statusTone(item.stage)]" size="sm"><span>{{ item.stageLabel }}</span></cds-tag>
          </td>
          <td class="carbon-project-next" role="cell"><span aria-hidden="true">下一步 </span>{{ item.nextStep || '—' }}</td>
          <td class="carbon-project-date" role="cell">
            <span aria-hidden="true">目标日期 </span><time v-if="item.dueDate" :datetime="item.dueDate">{{ item.dueDate }}</time><template v-else>—</template>
          </td>
          <td class="carbon-project-operation" role="cell">
            <UiButton variant="text" end-icon="chevron-right" :data-project-id="item.id"
              :aria-label="`${item.title}，${item.isTodo ? '去处理' : '查看'}`" @click="$emit('open', item)">
              {{ item.isTodo ? '去处理' : '查看' }}
            </UiButton>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<style scoped>
.carbon-project-table-wrap { container: project-list / inline-size; }
.carbon-project-table { width: 100%; border-collapse: collapse; text-align: left; line-height: 1.4; }
.carbon-project-table thead { background: var(--carbon-header); }
.carbon-project-table :is(td, th) { border-bottom: 1px solid var(--carbon-divider); vertical-align: middle; overflow-wrap: anywhere; }
.carbon-project-table tbody > tr { background: var(--carbon-layer); }
.carbon-project-table tbody > tr:focus-within { background: var(--carbon-hover); }
.carbon-project-table th { font-weight: 600; }
.carbon-project-name { width: 26%; }
.carbon-project-name small { display: block; margin-top: 4px; color: var(--ui-ink-secondary); font-weight: 400; }
.carbon-project-table .carbon-project-status { width: 15%; }
cds-tag { margin: 0; max-width: 100%; }
cds-tag > span { white-space: normal; overflow-wrap: anywhere; }
cds-tag:not(:defined) { display: inline-block; padding: 2px 8px; background: var(--carbon-header); border-radius: 999px; font-size: 12px; }
:is(.carbon-project-date, .carbon-project-operation) { white-space: nowrap; }
:is(.carbon-project-next, .carbon-project-date) > span { display: none; }
@media (hover: hover) {
  .carbon-project-table tbody > tr:hover { background: var(--carbon-hover); }
}
@container project-list (max-width: 700px) {
  .carbon-project-table, .carbon-project-table tbody { display: block; min-width: 0; }
  .carbon-project-table thead { position: absolute; width: 1px; height: 1px; clip-path: inset(50%); overflow: hidden; }
  .carbon-project-table tr { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: start; padding: 12px 16px; gap: 8px 12px; border-bottom: 1px solid var(--carbon-divider); }
  .carbon-project-table :is(td, th) { width: auto; padding: 0; border: 0; }
  .carbon-project-table .carbon-project-status { width: auto; grid-area: 1 / 2 / 3; justify-self: end; max-width: min(125px, 33vw); }
  :is(.carbon-project-customer, .carbon-project-next, .carbon-project-date) { grid-column: 1; }
  :is(.carbon-project-next, .carbon-project-date) > span { display: inline; color: var(--ui-ink-secondary); margin-right: 4px; }
  .carbon-project-operation { grid-area: 2 / 2 / 4; align-self: end; justify-self: end; }
  .has-customer .carbon-project-operation { grid-area: 3 / 2 / 5; }
  .carbon-project-table:not(.has-customer) .carbon-project-status { grid-row: 1; }
  .carbon-project-operation .ui-button { min-height: 44px; }
}
</style>
