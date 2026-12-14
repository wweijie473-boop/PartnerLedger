<script setup>
import { computed, ref, watch } from 'vue'
import { ElDialog } from 'element-plus'
import { UiBadge, UiButton, UiCard, UiMetricCard, UiState } from '../ui/index.js'
import CarbonPageHeader from '../ui/CarbonPageHeader.vue'
import OpportunityForm from './OpportunityForm.vue'
import PartnerRecommendation from './PartnerRecommendation.vue'
import { categoryLabels, contactFields, opportunityStages, systemLabels } from './opportunities.js'
import { statusTone } from '../ui/statusTone.js'
import { vPageFade } from '../ui/pageFade.js'

const props = defineProps({
  desk: Object,
  visitMatches: { type: Array, default: () => [] },
  repo: Object,
  projects: Array,
  selected: String,
  captureFor: String,
  refresh: Function,
  live: Boolean,
  locked: Boolean,
})
const emit = defineEmits(['select', 'capture-opened', 'project', 'navigate', 'notice'])

const tab = ref('visits')
const visitSearch = ref('')
const partnerFilterId = ref('')
const filter = ref('')
const search = ref('')
const pending = ref(false)
const error = ref('')
const form = ref(null)
const match = ref(null)
const startingRevision = ref(0)
const contextId = ref('')
const returningFor = ref('')

const current = computed(() => props.desk.items.find(item => item.id === props.selected))
const sourceProject = computed(() => props.projects.find(entry => entry.id === current.value?.projectId))
const today = () => new Date().toLocaleDateString('sv-SE')
const outstanding = item => item.stage === 'introduced' || (item.stage === 'won' && Number(item.feeAmount) > 0)
const due = item => (item.stage === 'open' || outstanding(item)) && item.followUp && item.followUp <= today()

const matchedVisitsCount = computed(() => props.visitMatches.filter(v => v.matches?.length > 0).length)
const stats = computed(() => ({
  visits: props.visitMatches.length,
  matchedVisits: matchedVisitsCount.value,
  partners: props.desk.partners.length,
  open: props.desk.items.filter(item => item.stage === 'open').length,
}))

const linksFor = id => props.desk.reverseMatches.filter(row => row.partnerId === id)
const visitHitsForPartner = id => props.visitMatches.filter(v => v.matches?.some(m => String(m.partner_id) === String(id)))

function tokensOf(q) {
  return q.trim().toLowerCase().split(/[\s,，、/]+/).filter(Boolean)
}

const filteredVisits = computed(() => {
  const kw = visitSearch.value.trim().toLowerCase()
  const tokens = tokensOf(kw)
  return props.visitMatches.filter(v => {
    if (partnerFilterId.value && !v.matches?.some(m => String(m.partner_id) === String(partnerFilterId.value))) {
      return false
    }
    if (!kw) return true
    const hay = [
      v.customer_name,
      v.project_title,
      v.visited_at,
      v.text,
      v.additional,
      ...(v.matches || []).flatMap(m => [m.name, m.owner, m.evidence, ...(m.matched_terms || [])]),
    ].join(' ').toLowerCase()
    return hay.includes(kw) || tokens.every(t => hay.includes(t))
  })
})

const quickMatchedPartners = computed(() => {
  const kw = visitSearch.value.trim().toLowerCase()
  if (!kw) return []
  const tokens = tokensOf(kw)
  return props.desk.partners.filter(p => {
    const hay = [p.name, p.owner, categoryLabels[p.category], systemLabels[p.source], systemLabels[p.target], p.evidence].join(' ').toLowerCase()
    return hay.includes(kw) || tokens.every(t => hay.includes(t))
  })
})

const rows = computed(() => props.desk.items.filter(item =>
  (!filter.value || (filter.value === 'due' ? due(item) : filter.value === 'successful' ? ['won', 'settled'].includes(item.stage) : item.stage === filter.value)) &&
  (!returningFor.value || linksFor(returningFor.value).some(link => link.opportunityId === item.id)) &&
  [item.id, item.note, item.projectTitle, categoryLabels[item.category]].join(' ').toLowerCase().includes(search.value.trim().toLowerCase())))

const titles = {
  capture: '记录项目附加商机',
  partner: '录入团队伙伴 / 合作公司资源',
  clarify: '澄清附加需求',
  introduce: '登记引荐',
  win: '登记合作结果',
  lose: '登记未促成',
  settle: '登记介绍费结清',
  follow: '调整跟进日期',
  contactReview: '联系前核对',
  rejectPartner: '记录未匹配原因',
}

async function acknowledge() {
  if (pending.value || props.locked) return
  pending.value = true
  try {
    await props.repo.actOpportunity(current.value.id, 'acknowledge', {}, current.value.revision)
    await props.refresh()
  } catch (cause) {
    emit('notice', cause.message)
    if (cause.status === 409) await props.refresh()
  } finally {
    pending.value = false
  }
}

const activePartner = computed(() => props.desk.partners.find(entry => entry.id === current.value?.partnerId))

function open(mode, candidate = null, projectId = '') {
  if (pending.value || props.locked) return
  startingRevision.value = current.value?.revision
  error.value = ''
  match.value = candidate
  contextId.value = projectId
  form.value = mode
}

watch(() => props.captureFor, id => {
  if (id) {
    open('capture', null, id)
    emit('capture-opened')
  }
}, { immediate: true })
watch(() => props.selected, () => { form.value = null })
watch(() => props.locked, locked => { if (locked) form.value = null })

function inspectPartnerMatches(id) {
  partnerFilterId.value = id
  visitSearch.value = ''
  tab.value = 'visits'
}

function revisit(id) {
  returningFor.value = id
  tab.value = 'ledger'
  filter.value = ''
  search.value = ''
}

function choose(section, stage = '') {
  tab.value = section
  filter.value = stage
  search.value = ''
  returningFor.value = ''
  if (section !== 'visits') partnerFilterId.value = ''
}

async function save(payload) {
  if (pending.value || props.locked) return
  const mode = form.value
  pending.value = true
  error.value = ''
  try {
    let record
    if (mode === 'capture') {
      const { projectId, ...input } = payload
      record = await props.repo.captureOpportunity(projectId, input)
    } else if (mode === 'partner') {
      record = await props.repo.addPartner(payload)
    } else {
      record = await props.repo.actOpportunity(current.value.id, mode, payload, startingRevision.value)
    }
    await props.refresh()
    form.value = null
    if (mode === 'partner') {
      tab.value = 'partners'
      emit('notice', '已录入团队伙伴资源！系统已自动重新匹配您的拜访记录，您也可以直接在 AI 副驾里提问查找。')
    } else {
      emit('select', record.id)
      emit('notice', '商机记录已更新')
    }
  } catch (cause) {
    error.value = mode === 'introduce' && cause.code === 'invalid_request' && Object.values(match.value?.checks || {}).includes('blocked')
      ? '联系前核对仍有未解决的问题，请先更新核对结果再引荐。'
      : cause.message
    if (cause.code === 'CONFLICT' || cause.status === 409) {
      await props.refresh()
      form.value = null
      emit('notice', cause.message + ' 请重新打开操作核对最新记录。')
    }
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <div v-page-fade.changes="selected || tab" class="op-desk">
    <template v-if="!selected">
      <CarbonPageHeader
        title="商机拾遗"
        eyebrow="拜访分析 · 团队伙伴资源 · 商机匹配"
        description="把您手头的合作公司/同事能力录入「团队伙伴」，系统自动分析「记拜访」里的客户需求并匹配能承接的伙伴，也可直接问右下角 AI 副驾。"
      >
        <template #actions>
          <UiButton variant="primary" icon="add" @click="open('partner')">录入团队伙伴</UiButton>
          <UiButton variant="secondary" @click="$emit('navigate', 'visits')">去记一条拜访</UiButton>
        </template>
      </CarbonPageHeader>

      <section class="metric-grid" aria-label="商机概况">
        <UiMetricCard label="我的拜访记录" :value="stats.visits" description="自动参与能力匹配" icon="request" interactive @click="choose('visits')" />
        <UiMetricCard label="已匹配伙伴的拜访" :value="stats.matchedVisits" description="有团队资源可承接" icon="check" interactive @click="choose('visits')" />
        <UiMetricCard label="团队伙伴资源" :value="stats.partners" description="可开发/对接的合作公司" icon="vendor" interactive @click="choose('partners')" />
        <UiMetricCard label="项目正式商机" :value="stats.open" description="待跟进的项目附加需求" icon="time" interactive @click="choose('ledger', 'open')" />
      </section>

      <nav class="op-tabs" aria-label="商机视图">
        <button
          v-for="[key, label] in [['visits', '拜访分析与匹配'], ['partners', '团队伙伴资源'], ['ledger', '项目商机台账']]"
          :key="key"
          :aria-pressed="tab === key"
          @click="choose(key)"
        >
          {{ label }}
        </button>
      </nav>

      <!-- Tab 1: Visit analysis & instant partner matching -->
      <UiCard
        v-if="tab === 'visits'"
        title="拜访内容自动分析与伙伴匹配"
        description="输入需求关键词（例如 ID接口、MES、小程序、条码），立刻查出哪些合作公司能做、哪些客户在拜访时提过。"
      >
        <div class="op-tools">
          <input
            v-model="visitSearch"
            aria-label="按需求或客户搜索拜访与伙伴"
            placeholder="例如：ID接口、MES、条码、海川精密…"
          />
          <UiButton v-if="partnerFilterId" compact @click="partnerFilterId = ''">清除伙伴筛选</UiButton>
          <UiButton v-if="visitSearch" compact @click="visitSearch = ''">清空搜索</UiButton>
        </div>

        <p v-if="partnerFilterId" class="op-inset">
          当前仅查看匹配给「{{ desk.partners.find(p => p.id === partnerFilterId)?.name }}」的客户拜访（{{ filteredVisits.length }} 条）
        </p>

        <!-- Instant partner hit strip when searching a capability keyword -->
        <div v-if="visitSearch.trim()" class="op-quick-partners">
          <div class="op-quick-head">
            <strong>手头能做「{{ visitSearch.trim() }}」的团队伙伴（{{ quickMatchedPartners.length }} 家）</strong>
            <UiButton compact variant="text" @click="open('partner')">+ 补充新伙伴</UiButton>
          </div>
          <div v-if="quickMatchedPartners.length" class="op-partner-chips">
            <article v-for="p in quickMatchedPartners" :key="p.id" class="op-partner-mini">
              <div>
                <strong>{{ p.name }}</strong>
                <small>{{ categoryLabels[p.category] }} · 内部引荐人：{{ p.owner }}</small>
              </div>
              <p>{{ p.evidence || '未填写详细能力说明' }}</p>
            </article>
          </div>
          <p v-else class="op-muted">团队伙伴库暂未查到包含「{{ visitSearch.trim() }}」的公司，可点右上角「录入团队伙伴」先录进来。</p>
        </div>

        <div v-if="filteredVisits.length" class="op-visit-list">
          <article v-for="item in filteredVisits" :key="item.visit_id" class="op-visit-card">
            <div class="op-visit-head">
              <div class="op-visit-tags">
                <strong class="op-visit-customer">{{ item.customer_name || '未指定客户' }}</strong>
                <span class="op-visit-time">{{ item.visited_at }}</span>
                <UiBadge v-if="item.project_title" tone="neutral">{{ item.project_title }}</UiBadge>
              </div>
              <UiBadge :tone="item.matches?.length ? 'success' : 'warning'">
                {{ item.matches?.length ? `匹配 ${item.matches.length} 家伙伴` : '待录入匹配伙伴' }}
              </UiBadge>
            </div>
            <p class="op-visit-body">{{ item.text }}</p>
            <div v-if="item.matches?.length" class="op-visit-hits">
              <div v-for="hit in item.matches" :key="hit.partner_id" class="op-hit-row">
                <div class="op-hit-main">
                  <strong>{{ hit.name }}</strong>
                  <span>内部引荐人：{{ hit.owner }}</span>
                  <span class="op-hit-terms">命中：{{ hit.matched_terms.join(' / ') }}</span>
                </div>
                <p v-if="hit.evidence" class="op-hit-evidence">{{ hit.evidence }}</p>
              </div>
            </div>
            <div v-else class="op-visit-empty-hit">
              <span>团队伙伴库暂无匹配能力</span>
              <UiButton compact variant="text" @click="open('partner')">+ 录入能接这项需求的伙伴</UiButton>
            </div>
          </article>
        </div>
        <div v-else class="op-empty-box">
          <p class="op-muted">{{ visitSearch.trim() ? '未找到包含该关键词的拜访记录。' : '您还没有记录客户拜访。去「记拜访」随手记一条，这里就会自动为您分析并匹配伙伴！' }}</p>
          <UiButton compact variant="primary" @click="$emit('navigate', 'visits')">去记拜访 →</UiButton>
        </div>
      </UiCard>

      <!-- Tab 2: Team partner resources -->
      <UiCard
        v-else-if="tab === 'partners'"
        title="团队伙伴资源库（手头能干活的合作公司与同事）"
        description="先把您手头认识的软件开发公司、实施伙伴录进来，写清楚他们擅长做什么（如 ID 接口、MES 对接、小程序开发），系统与 AI 就会自动帮你配对客户。"
      >
        <template #actions>
          <UiButton compact variant="primary" icon="add" @click="open('partner')">录入伙伴</UiButton>
        </template>
        <div v-if="!desk.partners.length" class="op-empty-box">
          <p class="op-muted">还没有录入任何团队伙伴资源。先录入一家您熟悉的合作公司，写明他们能开发的接口或产品！</p>
          <UiButton compact variant="primary" @click="open('partner')">+ 立即录入第一家伙伴</UiButton>
        </div>
        <article v-for="partner in desk.partners" :key="partner.id" class="op-line">
          <div class="op-partner-head">
            <h3>{{ partner.name }}</h3>
            <UiBadge tone="info">{{ categoryLabels[partner.category] }}</UiBadge>
            <UiBadge v-if="partner.source || partner.target" tone="neutral">
              {{ [systemLabels[partner.source], systemLabels[partner.target]].filter(Boolean).join(' → ') }}
            </UiBadge>
          </div>
          <p>内部引荐人：<strong>{{ partner.owner }}</strong></p>
          <p class="op-muted">{{ partner.evidence || '暂未填写详细能力说明' }}</p>
          <div class="op-tools">
            <UiButton compact @click="inspectPartnerMatches(partner.id)">
              匹配的客户拜访（{{ visitHitsForPartner(partner.id).length }}）
            </UiButton>
            <UiButton compact variant="text" @click="revisit(partner.id)">
              匹配的项目商机（{{ linksFor(partner.id).length }}）
            </UiButton>
          </div>
        </article>
      </UiCard>

      <!-- Tab 3: Formal project-linked opportunities -->
      <UiCard v-else title="项目商机台账" description="已挂载到具体协作项目的正式附加商机，支持登记引荐和介绍费结清。">
        <template #actions>
          <UiButton compact icon="add" @click="open('capture')">记录项目商机</UiButton>
        </template>
        <div class="op-tools">
          <input v-model="search" aria-label="搜索商机" placeholder="搜索需求、项目或编号" />
          <select v-model="filter" aria-label="商机阶段">
            <option value="">全部阶段</option>
            <option v-for="(label, key) in opportunityStages" :key="key" :value="key">{{ label }}</option>
            <option value="due">今天需跟进</option>
            <option value="successful">全部已促成</option>
          </select>
          <UiButton v-if="returningFor" compact @click="returningFor = ''">清除伙伴回访筛选</UiButton>
        </div>
        <p v-if="returningFor" class="op-inset">
          可请「{{ desk.partners.find(p => p.id === returningFor)?.name }}」协助的待承接需求（{{ rows.length }}）
        </p>
        <div v-if="rows.length" class="op-records">
          <button v-for="item in rows" :key="item.id" @click="$emit('select', item.id)">
            <span>
              <small>{{ item.projectTitle }} · {{ item.id }}</small>
              <b>{{ item.note }}</b>
              <small>
                {{ categoryLabels[item.category] || '需澄清承接类型' }}
                <template v-if="item.followUp"> · 下次跟进 {{ item.followUp }}</template>
              </small>
            </span>
            <UiBadge :tone="statusTone(item.stage)" dot>{{ opportunityStages[item.stage] }}</UiBadge>
          </button>
        </div>
        <p v-else class="op-muted">暂无符合条件的项目商机。</p>
      </UiCard>
    </template>

    <!-- Opportunity detail view (unfolded actions for clarity) -->
    <template v-else-if="current">
      <UiButton compact variant="text" icon="back" @click="$emit('select', '')">返回商机拾遗</UiButton>
      <header class="ch-project-head">
        <p class="ch-kicker">附加需求 · {{ current.id }}</p>
        <h1>商机跟进</h1>
        <div class="ch-project-meta">
          <UiBadge :tone="statusTone(current.stage)" dot>{{ opportunityStages[current.stage] }}</UiBadge>
          <button v-if="sourceProject" class="op-link" @click="$emit('project', sourceProject)">
            {{ current.projectTitle }} · 查看主单
          </button>
        </div>
      </header>
      <div class="op-columns">
        <div class="ch-stack">
          <UiCard title="客户还需要什么">
            <p class="op-note">{{ current.note }}</p>
            <p>{{ categoryLabels[current.category] || '承接类型待澄清' }} · {{ [systemLabels[current.source], systemLabels[current.target]].filter(Boolean).join(' → ') || '系统待确认' }}</p>
            <ul v-if="current.questions.length"><li v-for="q in current.questions" :key="q">{{ q }}</li></ul>
            <template v-if="current.stage === 'open'" #footer>
              <UiButton compact @click="open('clarify')">澄清需求</UiButton>
            </template>
          </UiCard>
          <UiCard v-if="current.stage === 'open'" title="推荐团队伙伴">
            <p v-if="!current.matches.length" class="op-muted">{{ current.questions.length ? '补全需求信息后即可查找伙伴。' : '团队暂未登记匹配的伙伴。' }}</p>
            <PartnerRecommendation v-for="candidate in current.matches" :key="candidate.partnerId" :candidate="candidate" :brief="current.brief">
              <div class="op-tools" style="margin-top: 8px;">
                <UiButton compact @click="open('contactReview', candidate)">联系前核对</UiButton>
                <UiButton compact variant="primary" @click="open('introduce', candidate)">登记引荐</UiButton>
                <UiButton compact variant="text" @click="open('rejectPartner', candidate)">不匹配</UiButton>
              </div>
              <dl v-if="Object.values(candidate.checks || {}).some(v => v && v !== 'unknown')" class="ch-facts" style="margin-top: 8px;">
                <template v-for="(label, key) in contactFields" :key="key">
                  <dt>{{ label }}</dt>
                  <dd>
                    <UiBadge :tone="candidate.checks?.[key] === 'blocked' ? 'danger' : candidate.checks?.[key] === 'confirmed' ? 'success' : 'warning'">
                      {{ { confirmed: '已确认可行', blocked: '存在问题' }[candidate.checks?.[key]] || '待确认' }}
                    </UiBadge>
                  </dd>
                </template>
              </dl>
              <p v-if="candidate.reviewNote">{{ candidate.reviewNote }}</p>
            </PartnerRecommendation>
          </UiCard>
          <UiCard v-if="current.rejections?.length" title="已排除的伙伴">
            <article v-for="entry in current.rejections" :key="entry.partnerId" class="op-line">
              <h3>{{ entry.name }}</h3>
              <p>{{ entry.reason }}</p>
            </article>
          </UiCard>
          <UiCard v-if="activePartner" title="引荐与介绍费">
            <dl class="ch-facts">
              <dt>伙伴 / 引荐人</dt><dd>{{ activePartner.name }} / {{ activePartner.owner }}</dd>
              <dt>跟进日期</dt><dd>{{ current.followUp }}</dd>
              <dt>约定金额</dt><dd>{{ current.feeAmount ? '¥' + current.feeAmount : '未约定' }}</dd>
              <dt>条件</dt><dd>{{ current.feeTerms || '未约定' }}</dd>
            </dl>
          </UiCard>
          <UiCard v-if="current.outcome" title="跟进结果"><p>{{ current.outcome }}</p></UiCard>
        </div>
        <div class="ch-stack">
          <UiCard title="推进操作与时间线">
            <div class="op-tools">
              <UiButton v-if="current.stage === 'open' && current.matches.length" compact :disabled="pending" @click="acknowledge">已查看这批人选</UiButton>
              <UiButton v-if="current.stage === 'introduced'" variant="primary" @click="open('win')">登记已促成</UiButton>
              <UiButton v-if="current.stage === 'open' || outstanding(current)" @click="open('follow')">约定跟进日期</UiButton>
              <UiButton v-if="['open', 'introduced'].includes(current.stage)" @click="open('lose')">登记未促成</UiButton>
              <UiButton v-if="current.stage === 'won' && Number(current.feeAmount) > 0" variant="primary" @click="open('settle')">登记介绍费结清</UiButton>
            </div>
            <ol class="ch-timeline" style="margin-top: 12px;">
              <li v-for="(event, index) in [...current.history].reverse()" :key="index">
                <time>{{ new Date(event.at).toLocaleDateString('zh-CN') }}</time>
                <strong>{{ event.label }}</strong>
              </li>
            </ol>
          </UiCard>
        </div>
      </div>
    </template>
    <UiState v-else title="这条商机不存在或不可见"><UiButton @click="$emit('select', '')">返回商机台账</UiButton></UiState>

    <ElDialog :model-value="!!form" :title="titles[form]" width="min(94vw, 600px)" :close-on-click-modal="false" :show-close="!pending" @update:model-value="value => { if (!value && !pending) form = null }">
      <OpportunityForm v-if="form" :key="form" :mode="form" :item="current" :partner="match" :project-id="contextId" :projects="projects" :busy="pending" :error="error" @save="save" @cancel="form = null" />
    </ElDialog>
  </div>
</template>

<style scoped>
.op-quick-partners {
  margin: 12px 0 16px;
  padding: 12px 14px;
  border-radius: 10px;
  border: 1px solid #bfdbfe;
  background: #eff6ff;
}
.op-quick-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 8px;
  font-size: 13.5px;
  color: #1e3a8a;
}
.op-partner-chips {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 8px;
}
.op-partner-mini {
  padding: 10px 12px;
  border-radius: 8px;
  background: #ffffff;
  border: 1px solid #dbeafe;
  font-size: 12.5px;
}
.op-partner-mini strong { display: block; font-size: 13.5px; color: #0f172a; }
.op-partner-mini small { color: #475569; }
.op-partner-mini p { margin: 6px 0 0; color: #334155; line-height: 1.45; }

.op-visit-list {
  display: grid;
  gap: 12px;
  margin-top: 12px;
}
.op-visit-card {
  padding: 14px;
  border-radius: 10px;
  border: 1px solid var(--ui-border);
  background: var(--ui-surface);
  display: grid;
  gap: 10px;
}
.op-visit-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.op-visit-tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.op-visit-customer { font-size: 14.5px; color: var(--ui-ink); }
.op-visit-time { font-size: 12px; color: var(--ui-ink-muted); font-variant-numeric: tabular-nums; }
.op-visit-body { margin: 0; font-size: 13.5px; line-height: 1.6; color: var(--ui-ink); white-space: pre-wrap; }
.op-visit-hits {
  display: grid;
  gap: 8px;
  padding-top: 8px;
  border-top: 1px dashed var(--ui-border);
}
.op-hit-row {
  padding: 9px 12px;
  border-radius: 8px;
  background: #f0fdf4;
  border: 1px solid #bbf7d0;
}
.op-hit-main {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  font-size: 13px;
  color: #166534;
}
.op-hit-terms {
  padding: 1px 7px;
  border-radius: 999px;
  background: #dcfce7;
  font-size: 11.5px;
  font-weight: 600;
}
.op-hit-evidence { margin: 5px 0 0; font-size: 12.5px; color: #15803d; line-height: 1.45; }
.op-visit-empty-hit {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-top: 8px;
  border-top: 1px dashed var(--ui-border);
  font-size: 12.5px;
  color: var(--ui-ink-muted);
}
.op-empty-box {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
  padding: 12px 0;
}
.op-partner-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
}
.op-partner-head h3 { margin: 0; }
</style>
