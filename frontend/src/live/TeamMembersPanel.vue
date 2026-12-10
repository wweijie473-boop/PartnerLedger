<script setup>
import { accountDisplayName } from '../displayNames.js'
import { computed, onMounted, reactive, ref } from 'vue'
import { UiBadge, UiButton, UiField, UiIcon } from '../ui/index.js'
import { effectiveMemberRole, memberRoleLabels } from '../workspaceNavigation.js'

const props = defineProps({
  request: { type: Function, required: true },
  currentUser: { type: Object, required: true },
  role: { type: String, default: 'dealer' },
})

const members = ref([])
const loading = ref(false)
const loadError = ref('')
const savingId = ref('')
const actionNotice = ref('')
const actionError = ref('')
const showAddForm = ref(false)
const creating = ref(false)
const form = reactive({
  username: '',
  password: '',
  memberRole: 'CONSULTANT',
})

const currentRole = computed(() => effectiveMemberRole(props.currentUser?.member_role))
const isOwner = computed(() => currentRole.value === 'OWNER')
const isDealer = computed(() => props.role === 'dealer')

const roleTone = role => {
  if (role === 'CONSULTANT') return 'info'
  if (role === 'ENGINEER') return 'warning'
  return 'success'
}

const roleMatrix = [
  {
    code: 'OWNER',
    title: '总经理 / 商务主管',
    summary: '全组织管理权限：可见畅捷通渠道底价、对客报价、资金与佣金台账，可管理团队成员。',
  },
  {
    code: 'CONSULTANT',
    title: '销售顾问',
    summary: '负责客户跟进、AI 选型询价、对客报价与代客下单；系统自动屏蔽上游渠道底价与公司资金/佣金台账。',
  },
  {
    code: 'ENGINEER',
    title: '实施工程师',
    summary: '负责项目实施交付送验与售后工单跟进；系统自动屏蔽渠道底价、对客商务报价及全部财务台账。',
  },
]

async function loadMembers() {
  loading.value = true
  loadError.value = ''
  try {
    const res = await props.request('/api/org/members')
    members.value = Array.isArray(res?.items) ? res.items : []
  } catch (cause) {
    loadError.value = cause.message || '暂时无法读取团队成员列表。'
  } finally {
    loading.value = false
  }
}

async function changeMemberRole(member, nextRole) {
  if (!isOwner.value || savingId.value || nextRole === member.member_role) return
  savingId.value = String(member.id)
  actionError.value = ''
  actionNotice.value = ''
  try {
    const updated = await props.request(`/api/org/members/${encodeURIComponent(member.id)}/role`, {
      method: 'PUT',
      body: { member_role: nextRole },
    })
    members.value = members.value.map(item => String(item.id) === String(member.id) ? updated : item)
    actionNotice.value = `已将「${accountDisplayName(member)}」的岗位权限切换为「${memberRoleLabels[nextRole] || nextRole}」。`
  } catch (cause) {
    actionError.value = cause.message || '切换角色失败，请确认组织至少保留一名负责人。'
  } finally {
    savingId.value = ''
  }
}

async function createMember() {
  if (!isOwner.value || creating.value) return
  actionError.value = ''
  actionNotice.value = ''
  const uname = form.username.trim().toLowerCase()
  if (!/^[a-z0-9][a-z0-9_.-]{2,63}$/.test(uname)) {
    actionError.value = '请填写 3–64 位字母、数字、点、下划线或连字符作为登录账号。'
    return
  }
  if (!form.password || new TextEncoder().encode(form.password).length > 72) {
    actionError.value = !form.password ? '请输入初始密码。' : '初始密码太长，请缩短后再试。'
    return
  }
  creating.value = true
  try {
    const created = await props.request('/api/org/members', {
      method: 'POST',
      body: {
        username: uname,
        password: form.password,
        member_role: form.memberRole,
      },
    })
    members.value = [...members.value, created]
    actionNotice.value = `已成功创建团队账号「${accountDisplayName(created)}」（${memberRoleLabels[created.member_role] || created.member_role}）。`
    form.username = ''
    form.password = ''
    showAddForm.value = false
  } catch (cause) {
    actionError.value = cause.message || '新增成员失败，用户名可能已被占用。'
  } finally {
    creating.value = false
  }
}

onMounted(loadMembers)
</script>

<template>
  <section class="workspace-section live-account team-rbac-section" aria-labelledby="team-rbac-heading">
    <header class="workspace-section-heading">
      <div class="team-heading-title">
        <UiIcon name="team" :size="18" />
        <h2 id="team-rbac-heading">团队成员与岗位权限分级（RBAC）</h2>
      </div>
      <UiButton v-if="isOwner" compact :variant="showAddForm ? 'secondary' : 'primary'" icon="add" @click="showAddForm = !showAddForm">
        {{ showAddForm ? '收起新建表单' : '新增团队账号' }}
      </UiButton>
    </header>

    <div v-if="isDealer" class="team-role-matrix" aria-label="代理商岗位权限隔离说明">
      <article v-for="item in roleMatrix" :key="item.code" class="team-role-card" :class="{ 'is-current': currentRole === item.code }">
        <div class="team-role-card-head">
          <strong>{{ item.title }}</strong>
          <UiBadge v-if="currentRole === item.code" tone="success">当前身份</UiBadge>
        </div>
        <p>{{ item.summary }}</p>
      </article>
    </div>

    <form v-if="showAddForm && isOwner" class="team-add-form" @submit.prevent="createMember">
      <div class="team-add-grid">
        <UiField label="成员登录账号" hint="3–64 位字母数字或下划线" required v-slot="{ control }">
          <input v-bind="control" v-model.trim="form.username" placeholder="例如 tjzf_advisor" maxlength="64" required />
        </UiField>
        <UiField label="初始登录密码" required v-slot="{ control }">
          <input v-bind="control" v-model="form.password" type="password" autocomplete="new-password" placeholder="设置初始密码" required />
        </UiField>
        <UiField label="岗位角色权限" required v-slot="{ control }">
          <select v-bind="control" v-model="form.memberRole">
            <option value="CONSULTANT">{{ memberRoleLabels.CONSULTANT }}</option>
            <option value="ENGINEER">{{ memberRoleLabels.ENGINEER }}</option>
            <option value="OWNER">{{ memberRoleLabels.OWNER }}</option>
          </select>
        </UiField>
      </div>
      <div class="team-add-actions">
        <UiButton type="submit" variant="primary" compact :loading="creating">确认创建成员</UiButton>
      </div>
    </form>

    <p v-if="actionNotice" class="access-notice" role="status">{{ actionNotice }}</p>
    <p v-if="actionError" class="form-error" role="alert">{{ actionError }}</p>
    <p v-if="loadError" class="form-error" role="alert">{{ loadError }}</p>

    <ul v-if="members.length" class="team-member-list" aria-label="本组织成员列表">
      <li v-for="member in members" :key="member.id" class="team-member-row">
        <div class="team-member-meta">
          <div class="team-member-name">
            <strong>{{ accountDisplayName(member) }}</strong>
            <span v-if="String(member.id) === String(currentUser.id)" class="team-self-tag">本人</span>
          </div>
          <small class="muted">成员编号 #{{ member.id }}</small>
        </div>

        <div class="team-member-role">
          <UiBadge :tone="roleTone(effectiveMemberRole(member.member_role))">
            {{ memberRoleLabels[effectiveMemberRole(member.member_role)] }}
          </UiBadge>
          <select
            v-if="isOwner && String(member.id) !== String(currentUser.id)"
            :value="effectiveMemberRole(member.member_role)"
            :disabled="savingId === String(member.id)"
            :aria-label="`调整 ${accountDisplayName(member)} 的岗位角色`"
            class="team-role-select"
            @change="changeMemberRole(member, $event.target.value)"
          >
            <option value="OWNER">{{ memberRoleLabels.OWNER }}</option>
            <option value="CONSULTANT">{{ memberRoleLabels.CONSULTANT }}</option>
            <option value="ENGINEER">{{ memberRoleLabels.ENGINEER }}</option>
          </select>
        </div>
      </li>
    </ul>
    <p v-else-if="loading" class="muted">正在读取团队成员…</p>
  </section>
</template>

<style scoped>
.team-rbac-section {
  margin-top: 20px;
}
.team-heading-title {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.team-role-matrix {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: 10px;
  margin-top: 12px;
}
.team-role-card {
  display: grid;
  gap: 6px;
  padding: 11px 12px;
  border: 1px solid var(--ui-border);
  border-radius: var(--ui-radius-sm);
  background: var(--ui-surface-subtle, #f8fafc);
}
.team-role-card.is-current {
  border-color: #93c5fd;
  background: #f0f7ff;
}
.team-role-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  font-size: 13.5px;
}
.team-role-card p {
  margin: 0;
  color: var(--ui-ink-secondary);
  font-size: 12.5px;
  line-height: 1.5;
}
.team-add-form {
  display: grid;
  gap: 12px;
  margin-top: 14px;
  padding: 14px;
  border: 1px solid var(--ui-accent-border, #bfdbfe);
  border-radius: var(--ui-radius-sm);
  background: var(--ui-accent-bg, #f5f9ff);
}
.team-add-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 10px;
}
.team-add-actions {
  display: flex;
  justify-content: flex-end;
}
.team-member-list {
  display: grid;
  gap: 8px;
  margin: 14px 0 0;
  padding: 0;
  list-style: none;
}
.team-member-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid var(--ui-border);
  border-radius: var(--ui-radius-sm);
}
.team-member-meta {
  display: grid;
  gap: 2px;
}
.team-member-name {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.team-self-tag {
  padding: 1px 6px;
  border-radius: 999px;
  background: #e0ecff;
  color: #1d4ed8;
  font-size: 11px;
  font-weight: 600;
}
.team-member-role {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.team-role-select {
  padding: 4px 8px;
  border: 1px solid var(--ui-border-strong);
  border-radius: var(--ui-radius-sm);
  background: #ffffff;
  font-size: 12.5px;
}
</style>
