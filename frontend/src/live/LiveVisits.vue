<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { UiBadge, UiButton, UiCard, UiField, UiState } from '../ui/index.js'
import CarbonPageHeader from '../ui/CarbonPageHeader.vue'
import { createHttpVisitRepository } from './httpVisits.js'
import { createHttpProjectRepository } from '../channel/httpProjects.js'
import { readRetailCatalog, retailApi } from './retailRequest.js'
import { createVisitDraftStore, splitVisit } from './visitDrafts.js'
import { createWriteJournal } from './writeJournal.js'
import './visits.css'

const props = defineProps({ request: Function, scope: String })
const emit = defineEmits(['project', 'opportunity', 'navigate'])
const remote = createHttpVisitRepository(props.request)
const projectRepo = createHttpProjectRepository(props.request)
const local = createVisitDraftStore('live:' + props.scope)

const rows = ref([])
const localRows = ref([])
const projects = ref([])
const customers = ref([])
const matchByVisit = ref({})
const loading = ref(true)
const loadError = ref('')
const error = ref('')
const message = ref('')
const localSource = ref('')

function nowDateTimeInput() {
  const dt = new Date()
  const pad = n => String(n).padStart(2, '0')
  return `${dt.getFullYear()}-${pad(dt.getMonth() + 1)}-${pad(dt.getDate())}T${pad(dt.getHours())}:${pad(dt.getMinutes())}`
}

function toInputDateTime(raw) {
  if (!raw) return nowDateTimeInput()
  return String(raw).replace(' ', 'T').slice(0, 16)
}

function formatVisitedAt(raw) {
  if (!raw) return ''
  return String(raw).replace('T', ' ').slice(0, 16)
}

const form = reactive({
  id: '',
  revision: 0,
  visitedAt: nowDateTimeInput(),
  customerKey: '',
  customerName: '',
  projectId: '',
  text: '',
  opportunityId: '',
})

const journal = createWriteJournal('partnerledger-visit-write:' + props.scope, job => {
  const { input, requestId } = job
  if (job.kind === 'save') return remote.save(input.id, input.payload, input.revision, requestId)
  if (job.kind === 'confirm') return remote.confirm(input.id, input.revision, input.createOpportunity, requestId, input.criteria)
  return remote.remove(input.id, input.revision, requestId)
})
const state = journal.state
const locked = computed(() => state.busy || !!state.job)
const readonly = computed(() => locked.value || !!form.opportunityId)

function open(record) {
  if (locked.value) return
  if (record) {
    Object.assign(form, {
      id: record.id || '',
      revision: record.revision || 0,
      visitedAt: toInputDateTime(record.visitedAt || (record.updatedAt ? new Date(record.updatedAt).toLocaleString('sv-SE', { timeZone: 'Asia/Shanghai' }).slice(0, 16) : '')),
      customerKey: record.customerKey || '',
      customerName: record.customerName || '',
      projectId: record.projectId || '',
      text: record.text || '',
      opportunityId: record.opportunityId || '',
    })
  } else {
    Object.assign(form, {
      id: '',
      revision: 0,
      visitedAt: nowDateTimeInput(),
      customerKey: '',
      customerName: '',
      projectId: '',
      text: '',
      opportunityId: '',
    })
  }
  localSource.value = ''
  error.value = ''
  message.value = ''
}

function onCustomerChange() {
  const chosen = customers.value.find(c => c.id === form.customerKey)
  form.customerName = chosen ? chosen.name : ''
}

function onProjectChange() {
  if (!form.projectId) return
  const chosen = projects.value.find(p => p.id === form.projectId)
  if (chosen?.customerName && !form.customerKey) {
    const matchedCust = customers.value.find(c => c.name === chosen.customerName)
    if (matchedCust) {
      form.customerKey = matchedCust.id
      form.customerName = matchedCust.name
    } else {
      form.customerName = chosen.customerName
    }
  }
}

async function refresh() {
  try {
    const [visits, records, custList, analysis] = await Promise.all([
      remote.list(),
      projectRepo.list(),
      readRetailCatalog(path => props.request(path), retailApi + '/operations/customers').catch(() => []),
      props.request('/api/ai/insights/visit-opportunity-matches').catch(() => null),
    ])
    rows.value = visits
    projects.value = records
    customers.value = custList
    const map = {}
    for (const item of analysis?.visits || []) {
      map[item.visit_id] = item
    }
    matchByVisit.value = map
    loadError.value = ''
  } catch (cause) {
    loadError.value = cause.message
  } finally {
    loading.value = false
  }
}

function readLocal() {
  try { localRows.value = local.list() } catch (cause) { error.value = cause.message }
}

async function openLocal(record) {
  if (locked.value) return
  if (record.serverVisitId) {
    try { open(await remote.get(record.serverVisitId)) } catch (cause) { error.value = cause.message }
    return
  }
  open({ projectId: record.projectId || '', text: record.text || '' })
  localSource.value = record.id
  message.value = '已载入本机旧草稿，点击保存即可同步到云端。'
}

async function afterSuccess(job, record) {
  if (job.kind === 'remove') {
    open()
    message.value = '拜访记录已删除。'
  } else {
    open(record)
    if (job.input.localSource) {
      try {
        const original = local.list().find(item => item.id === job.input.localSource)
        if (original) local.save({ ...original, serverVisitId: record.id }, original.revision)
        readLocal()
      } catch {}
    }
    if (job.kind === 'save' && job.input.confirmAfter) {
      await perform('confirm', {
        id: record.id,
        revision: record.revision,
        createOpportunity: true,
      })
      return
    }
    message.value = record.opportunityId
      ? '已保存并转为正式商机，可前往「商机拾遗」查看匹配伙伴。'
      : '拜访记录已保存！可前往「商机拾遗」自动分析匹配伙伴，或直接问 AI 副驾。'
  }
  await refresh()
}

async function failed(job, cause) {
  error.value = cause.message
  await refresh()
  if (cause.status === 409 && job.input.id) {
    try {
      open(await remote.get(job.input.id))
      error.value = '记录已在别处更新，已重载最新版本，请再次保存。'
    } catch (failure) { error.value = failure.message }
  }
}

async function perform(kind, input) {
  if (locked.value) return
  error.value = ''
  const job = { kind, input }
  try {
    const result = await journal.run(kind, input)
    await afterSuccess(job, result)
  } catch (cause) {
    await failed(job, cause)
  }
}

async function retry() {
  const job = state.job
  if (!job || state.busy) return
  try { await afterSuccess(job, await journal.retry()) } catch (cause) { await failed(job, cause) }
}

async function save(confirmAfter = false) {
  const text = form.text.trim()
  if (!text) {
    error.value = '请先输入客户现场提到的需求或问题。'
    return
  }
  if (confirmAfter && !form.projectId) {
    error.value = '转为项目正式商机需先选择一个关联项目；如果暂未建项目，请直接点击「保存拜访记录」，同样会在「商机拾遗」中自动分析匹配！'
    return
  }
  const split = splitVisit(text)
  const additional = (split.additional || text).trim()
  const main = (split.main || '').trim()
  await perform('save', {
    id: form.id,
    revision: form.revision,
    localSource: localSource.value,
    confirmAfter,
    payload: {
      projectId: form.projectId,
      visitedAt: formatVisitedAt(form.visitedAt),
      customerKey: form.customerKey,
      customerName: form.customerName.trim(),
      text,
      main,
      additional,
      reviewed: true,
    },
  })
}

function projectTitleOf(id) {
  return projects.value.find(p => p.id === id)?.title || (id ? `项目 #${id}` : '')
}

onMounted(async () => {
  readLocal()
  await refresh()
})
</script>

<template>
  <section class="visit-page">
    <CarbonPageHeader
      title="记拜访"
      description="见完客户随手记下现场提到的额外需求（比如咱们没有的接口或软件），选好时间与客户/项目，保存后在「商机拾遗」和 AI 副驾里自动匹配伙伴。"
    >
      <template #actions>
        <UiButton variant="secondary" @click="$emit('navigate', 'opportunities')">前往商机拾遗分析 →</UiButton>
        <UiButton :disabled="locked" @click="refresh">刷新</UiButton>
      </template>
    </CarbonPageHeader>

    <UiCard v-if="state.job" title="核对尚未确认的提交">
      <p>{{ state.error || '已保留本次请求，请先检查服务端记录。' }}</p>
      <div class="modal-actions">
        <UiButton :disabled="state.busy" @click="refresh">检查最新记录</UiButton>
        <UiButton :loading="state.busy" @click="retry">重试保存</UiButton>
      </div>
    </UiCard>

    <UiState v-if="loading" state="loading" title="正在读取拜访记录" />
    <UiState v-else-if="loadError" state="error" title="无法读取拜访记录" :description="loadError">
      <UiButton @click="refresh">重试</UiButton>
    </UiState>

    <div v-else class="visit-layout">
      <UiCard :title="form.id ? '编辑拜访记录' : '新增一条拜访记录'">
        <template v-if="form.id" #actions>
          <UiButton compact :disabled="locked" @click="open()">+ 新记一条</UiButton>
        </template>

        <form class="form-grid" @submit.prevent="save(false)">
          <fieldset class="visit-inputs" :disabled="readonly">
            <div class="visit-meta-grid">
              <UiField label="拜访日期与时间" required v-slot="{ control }">
                <input v-bind="control" v-model="form.visitedAt" type="datetime-local" required />
              </UiField>

              <UiField label="关联客户（可选）" v-slot="{ control }">
                <select v-bind="control" v-model="form.customerKey" @change="onCustomerChange">
                  <option value="">不选 / 暂未建档</option>
                  <option v-for="cust in customers" :key="cust.id" :value="cust.id">
                    {{ cust.name }}{{ cust.prospect ? '（潜在客户）' : '' }}
                  </option>
                </select>
              </UiField>

              <UiField label="关联项目（可选）" v-slot="{ control }">
                <select v-bind="control" v-model="form.projectId" @change="onProjectChange">
                  <option value="">不关联项目</option>
                  <option v-for="project in projects" :key="project.id" :value="project.id">
                    {{ project.customerName ? project.customerName + ' · ' : '' }}{{ project.title }}
                  </option>
                </select>
              </UiField>
            </div>

            <UiField
              label="拜访记录"
              hint="直接用大白话记下来，例如：客户想做一个 ID 接口对接老系统，或需要车间扫码报工小程序。保存后系统会自动和团队伙伴资源库做匹配。"
              required
              v-slot="{ control }"
            >
              <textarea
                v-autogrow
                v-bind="control"
                v-model="form.text"
                rows="4"
                maxlength="2000"
                placeholder="例如：今天拜访海川精密，客户说除了畅捷通 ERP 外，还需要开发一个 ID 接口对接现有系统，咱们目前没有这个产品。"
                required
              />
            </UiField>

            <div class="visit-actions">
              <UiButton type="submit" variant="primary" :loading="state.busy">
                {{ form.id ? '保存修改' : '保存拜访记录' }}
              </UiButton>
              <UiButton
                v-if="form.projectId && !form.opportunityId"
                type="button"
                variant="secondary"
                :disabled="!form.text.trim() || state.busy"
                @click="save(true)"
              >
                保存并转正式商机
              </UiButton>
            </div>
          </fieldset>
        </form>

        <div v-if="form.id && matchByVisit[form.id]?.matches?.length" class="visit-match-box">
          <strong>已匹配到可承接的团队伙伴：</strong>
          <div class="visit-match-tags">
            <span v-for="hit in matchByVisit[form.id].matches" :key="hit.partner_id" class="visit-match-pill">
              {{ hit.name }}（引荐人：{{ hit.owner }} · 命中：{{ hit.matched_terms.join(' / ') }}）
            </span>
          </div>
        </div>

        <div v-if="form.opportunityId || form.projectId" class="modal-actions" style="margin-top: 12px;">
          <UiButton v-if="form.projectId" compact :disabled="locked" @click="$emit('project', form.projectId)">打开关联项目</UiButton>
          <UiButton v-if="form.opportunityId" compact :disabled="locked" @click="$emit('opportunity', form.opportunityId)">查看关联商机</UiButton>
        </div>
        <p v-if="error" class="form-error" role="alert">{{ error }}</p>
        <p v-if="message" class="visit-ok" role="status">{{ message }}</p>
      </UiCard>

      <div class="visit-lists">
        <UiCard title="我的拜访记录" :description="`共 ${rows.length} 条 · 保存后自动进入「商机拾遗」做伙伴匹配`">
          <template #actions>
            <UiButton compact :disabled="locked" @click="open()">新记一条</UiButton>
          </template>
          <p v-if="!rows.length" class="muted">还没有拜访记录，在左侧记下客户当场提出的需求即可。</p>
          <article
            v-for="draft in rows"
            :key="draft.id"
            class="visit-item-card"
            :class="{ 'is-active': form.id === draft.id }"
          >
            <div class="visit-item-meta">
              <span class="visit-time">{{ formatVisitedAt(draft.visitedAt) || new Date(draft.updatedAt).toLocaleString('zh-CN', { hour12: false }).slice(0, 16) }}</span>
              <UiBadge v-if="draft.customerName" tone="info">{{ draft.customerName }}</UiBadge>
              <UiBadge v-if="draft.projectId" tone="neutral">{{ projectTitleOf(draft.projectId) }}</UiBadge>
              <UiBadge v-if="draft.opportunityId" tone="success">已转商机</UiBadge>
            </div>
            <button type="button" class="visit-item-text" :disabled="locked" @click="open(draft)">
              {{ draft.text }}
            </button>
            <div v-if="matchByVisit[draft.id]?.matches?.length" class="visit-item-hits">
              <span v-for="hit in matchByVisit[draft.id].matches" :key="hit.partner_id" class="visit-hit-chip">
                可找：{{ hit.name }}（{{ hit.matched_terms.join('/') }}）
              </span>
            </div>
            <div class="visit-item-foot">
              <UiButton compact variant="text" :disabled="locked" @click="open(draft)">{{ draft.opportunityId ? '查看' : '编辑' }}</UiButton>
              <UiButton compact variant="text" :disabled="locked" @click="perform('remove', { id: draft.id, revision: draft.revision })">删除</UiButton>
            </div>
          </article>
        </UiCard>

        <UiCard v-if="localRows.length" title="旧版未同步本机草稿">
          <article v-for="draft in localRows" :key="draft.id" class="visit-draft">
            <p>{{ draft.text }}</p>
            <UiButton compact :disabled="locked" @click="openLocal(draft)">
              {{ draft.serverVisitId ? '打开已同步记录' : '载入并保存' }}
            </UiButton>
          </article>
        </UiCard>
      </div>
    </div>
  </section>
</template>

<style scoped>
.visit-inputs { display: grid; gap: 16px; border: 0; padding: 0; margin: 0; min-width: 0; }
.visit-meta-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(190px, 1fr)); gap: 12px; }
.visit-lists { display: grid; gap: 16px; }
.visit-ok { margin: 10px 0 0; color: #15803d; font-size: 13px; font-weight: 500; }
.visit-match-box {
  margin-top: 14px;
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid #bbf7d0;
  background: #f0fdf4;
  font-size: 13px;
  color: #166534;
}
.visit-match-tags { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 6px; }
.visit-match-pill {
  display: inline-flex;
  padding: 3px 9px;
  border-radius: 999px;
  background: #dcfce7;
  color: #166534;
  font-size: 12px;
  font-weight: 600;
}
.visit-item-card {
  display: grid;
  gap: 8px;
  padding: 12px;
  border: 1px solid var(--ui-border);
  border-radius: 10px;
  background: var(--ui-surface);
  margin-bottom: 10px;
}
.visit-item-card.is-active {
  border-color: #0f62fe;
  box-shadow: 0 0 0 2px rgba(15, 98, 254, 0.12);
}
.visit-item-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; font-size: 12px; }
.visit-time { color: var(--ui-ink-muted); font-variant-numeric: tabular-nums; font-weight: 600; }
.visit-item-text {
  border: 0;
  background: transparent;
  padding: 0;
  text-align: left;
  font-size: 13.5px;
  line-height: 1.55;
  color: var(--ui-ink);
  cursor: pointer;
}
.visit-item-text:hover { color: #0f62fe; }
.visit-item-hits { display: flex; flex-wrap: wrap; gap: 6px; }
.visit-hit-chip {
  font-size: 11.5px;
  padding: 2px 8px;
  border-radius: 999px;
  background: #ecfdf5;
  border: 1px solid #a7f3d0;
  color: #047857;
  font-weight: 600;
}
.visit-item-foot { display: flex; justify-content: flex-end; gap: 6px; }
</style>
