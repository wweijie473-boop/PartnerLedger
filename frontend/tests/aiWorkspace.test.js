import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope, ref } from 'vue'
import { currentWorkspaceModel, saveSession, saveWorkspaceModel } from '../src/auth-session.js'
import { createAiSessionStore } from '../src/live/aiChatSessions.js'
import { createWorkflowJournal } from '../src/live/aiWorkflowJournal.js'
import { formatBubbleHtml } from '../src/live/aiMarkdown.js'
import { parseInternalPath } from '../src/live/aiActionHelper.js'
import { routeLocalWorkspace } from '../src/live/aiSkillCatalog.js'
import { streamWorkspaceChat } from '../src/live/aiStreamClient.js'
import { shouldSendOnEnter, useAiWorkspacePreferences } from '../src/live/aiWorkspacePreferences.js'
import { useAiComposerDrafts } from '../src/live/useAiComposerDrafts.js'
import { useAiConversation } from '../src/live/useAiConversation.js'
import { appendTranscript, computeVoiceBarLevel, encodeMonoWavBase64 } from '../src/live/useVoiceInput.js'

function memoryStorage() {
  const map = new Map()
  return {
    getItem: key => (map.has(key) ? map.get(key) : null),
    setItem: (key, value) => { map.set(key, String(value)) },
    removeItem: key => { map.delete(key) },
  }
}

test('自定义 API 只用于当前登录会话，连接失效时保留平台切换选择', async () => {
  const globals = Object.getOwnPropertyDescriptors(globalThis)
  Object.defineProperty(globalThis, 'sessionStorage', { configurable: true, value: memoryStorage() })
  Object.defineProperty(globalThis, 'isSecureContext', { configurable: true, value: true })

  const custom = { endpoint: 'https://api.example.com/v1', model: 'fixture', api_key: 'unit-test-key' }
  const messages = [{ role: 'user', content: '采购进度' }]
  const bodies = []
  const fetchImpl = async (_path, options) => {
    bodies.push(JSON.parse(options.body))
    return new Response(null, { status: 404 })
  }

  try {
    saveSession({ token: 'first-login', expiresAt: Date.now() + 60000 })
    assert.equal(currentWorkspaceModel(), null)
    assert.equal(saveWorkspaceModel(custom), true)
    const reloaded = await import('../src/auth-session.js?model-reload')
    assert.deepEqual(reloaded.currentWorkspaceModel(), custom)

    await assert.rejects(() => streamWorkspaceChat({ messages, provider: currentWorkspaceModel(), fetchImpl }),
      { status: 503, code: 'custom_ai_unavailable' })
    assert.deepEqual(bodies.at(-1), { messages, provider: custom })
    assert.deepEqual(currentWorkspaceModel(), custom)

    saveSession({ token: 'second-login', expiresAt: Date.now() + 60000 })
    assert.equal(currentWorkspaceModel(), null)
    assert.deepEqual(await streamWorkspaceChat({ messages, fetchImpl }), { unsupported: true })
    assert.deepEqual(bodies.at(-1), { messages })
  } finally {
    saveSession(null)
    for (const key of ['sessionStorage', 'isSecureContext']) {
      if (globals[key]) Object.defineProperty(globalThis, key, globals[key])
      else delete globalThis[key]
    }
  }
})

test('新对话与历史对话分别保留待发送的文字、附件和项目上下文', async () => {
  const scope = effectScope()
  const storage = memoryStorage()
  const attachment = ref(null)
  const document = { filename: '采购清单.txt', text: '采购及库存需求' }
  const conversation = scope.run(() => {
    const result = useAiConversation({
      request: async () => ({ items: [{ id: '101', title: '采购项目' }], next_cursor: null }),
      organizationId: '236',
      userId: '1',
      storage,
    })
    useAiComposerDrafts({ ...result, attachment, clearAttachment: () => { attachment.value = null } })
    return result
  })

  try {
    const { sessions, activeSessionId, input, selectedId } = conversation
    await conversation.loadProjects()
    const firstId = activeSessionId.value
    selectedId.value = '101'
    input.value = '第一份草稿'
    attachment.value = document
    conversation.startNewSession(true)
    const secondId = activeSessionId.value
    assert.notEqual(secondId, firstId)
    assert.equal(input.value, '')
    assert.equal(attachment.value, null)
    assert.equal(selectedId.value, '')
    assert.equal(sessions.value.length, 2)
    assert.doesNotMatch(storage.getItem('partnerledger-ai-sessions-v1:236:1'), /第一份草稿|采购清单/)

    input.value = '第二份草稿'
    conversation.switchSession(firstId)
    assert.equal(input.value, '第一份草稿')
    assert.deepEqual(attachment.value, document)
    assert.equal(selectedId.value, '101')

    conversation.deleteSession(firstId)
    assert.equal(activeSessionId.value, secondId)
    assert.equal(input.value, '第二份草稿')
    assert.equal(attachment.value, null)
    assert.equal(selectedId.value, '')
  } finally {
    scope.stop()
  }
})

test('多步工作流日志传递跨步上下文，网络中断后从断点以原 requestId 幂等恢复', async () => {
  const storage = memoryStorage()
  const calls = []
  let failSaveDraftOnce = true

  const handlers = {
    async createProject({ input, requestId }) {
      calls.push(['createProject', requestId, input.title])
      return { id: '901', revision: 1 }
    },
    async saveInquiryDraft({ context, requestId }) {
      calls.push(['saveInquiryDraft', requestId, context.create_project.id])
      if (failSaveDraftOnce) {
        failSaveDraftOnce = false
        throw Object.assign(new Error('network timeout'), { status: 0 })
      }
      return { projectId: context.create_project.id, projectRevision: 1, summary: '员工人数：120；所需模块：财务' }
    },
    async submitInquiry({ context, requestId }) {
      calls.push(['submitInquiry', requestId, context.save_draft.projectId])
      return { id: context.save_draft.projectId, stage: 'inquired', stageLabel: '待厂商处理' }
    },
  }

  const journal = createWorkflowJournal('wf-test', handlers, storage)
  await assert.rejects(() => journal.run('submit_inquiry', [
    { id: 'create_project', label: '新建项目', kind: 'createProject', input: { title: '测试项目' } },
    { id: 'save_draft', label: '保存草稿', kind: 'saveInquiryDraft', input: {} },
    { id: 'submit_inquiry', label: '发送询价', kind: 'submitInquiry', input: {} },
  ]))

  assert.equal(journal.state.job.currentIndex, 1)
  const draftReqId = journal.state.job.steps[1].requestId

  const reloaded = createWorkflowJournal('wf-test', handlers, storage)
  assert.equal(reloaded.state.job.currentIndex, 1)
  const summary = await reloaded.retry()

  assert.equal(reloaded.state.job, null)
  assert.equal(summary.completed.length, 3)
  assert.equal(calls.filter(([name]) => name === 'createProject').length, 1, '已完成的第一步绝不重复执行')
  assert.equal(calls.filter(([name]) => name === 'saveInquiryDraft')[0][1], draftReqId)
  assert.equal(calls.filter(([name]) => name === 'saveInquiryDraft')[1][1], draftReqId, '断点重试沿用原 requestId')
})

test('本地意图与槽位路由覆盖全部已注册业务工作流技能', () => {
  const quoteRoute = routeLocalWorkspace('给财务共享中心生成对客报价，加价 30%，12 天内交付')
  assert.equal(quoteRoute.intent, 'sales_quote')
  assert.equal(quoteRoute.slots.markup_percent, 30)
  assert.equal(quoteRoute.slots.delivery_days, 12)

  assert.equal(routeLocalWorkspace('帮我直接发起厂商询价：120人制造企业，要财务和库存，云部署').intent, 'submit_inquiry')
  assert.equal(routeLocalWorkspace('先帮我准备询价草稿，暂时不要发送给厂商').intent, 'prepare_inquiry')
  assert.equal(routeLocalWorkspace('请帮我匹配支持财务和库存的软件产品').intent, 'match_products')
  assert.equal(routeLocalWorkspace('客户已确认报价，帮我确认正式下单').intent, 'place_order')
  assert.equal(routeLocalWorkspace('提交实施验收：已完成系统培训与数据迁移').intent, 'submit_acceptance')
  assert.equal(routeLocalWorkspace('记一条拜访：今天去核对了主项目，另外客户还需要 ERP 对接 MES 接口服务').intent, 'capture_visit_opportunity')

  const retailRoute = routeLocalWorkspace('帮我代客直购下单 3 套云财务')
  assert.equal(retailRoute.intent, 'assisted_order')
  assert.equal(retailRoute.slots.quantity, 3)

  assert.equal(routeLocalWorkspace('帮我催办待结算佣金').intent, 'remind_commission')
  const invoiceRoute = routeLocalWorkspace('给已付款订单申请开票，抬头是海川精工制造有限公司')
  assert.equal(invoiceRoute.intent, 'apply_invoice')
  assert.equal(invoiceRoute.slots.invoice_title, '海川精工制造有限公司')
  assert.equal(routeLocalWorkspace('提交一张授权激活相关的服务工单：付款后未收到授权码').intent, 'create_ticket')
})

test('一步到位询价、对客报价、下单、实施验收与拜访转商机均通过正式接口单次弹窗审批自动执行到底', async () => {
  const storage = memoryStorage()
  const projects = []
  const drafts = new Map()
  const visits = []

  async function mockRequest(path, options = {}) {
    const method = options.method || 'GET'
    if (path === '/api/ai/workspace/route') {
      return routeLocalWorkspace(options.body.text)
    }
    if (path === '/api/ai/parse-requirement') {
      return {
        enterprise_type: '制造业',
        employee_count: 120,
        required_modules: ['财务', '库存'],
        deployment_mode: '云部署',
        license_count: 20,
        follow_up_questions: [],
      }
    }
    if (path === '/api/ai/match-products') {
      return {
        items: [{
          product: { id: '34', name: '云序 ERP 专业版', version: 'v5.2', published: true, manufacturerName: '畅捷通' },
          status: 'matched',
          checks: [{ value: '财务', status: 'met', detail: '支持总账与报表' }],
          sources: [],
        }],
      }
    }
    if (path === '/api/channel/v1/organization-links') {
      return { items: [{ id: '239', name: '海川精密机械制造有限公司' }] }
    }
    if (path.startsWith('/api/channel/v1/projects?')) {
      return { items: [...projects], next_cursor: null }
    }
    if (path === '/api/channel/v1/projects' && method === 'POST') {
      const created = {
        id: '101',
        title: options.body.title,
        requirement: options.body.requirement,
        customerName: '海川精密机械制造有限公司',
        revision: 1,
        stage: 'requested',
        stageLabel: '待整理需求',
        isTodo: true,
        actions: ['submitInquiry'],
        channelQuotes: [],
        salesQuotes: [],
      }
      projects.push(created)
      return created
    }
    const draftMatch = path.match(/^\/api\/channel\/v1\/projects\/([^/]+)\/inquiry-draft$/)
    if (draftMatch) {
      const id = draftMatch[1]
      if (method === 'GET') {
        if (!drafts.has(id)) throw Object.assign(new Error('not_found'), { status: 404 })
        return drafts.get(id)
      }
      const saved = { projectId: id, projectRevision: options.body.revision, productId: options.body.productId, summary: '员工人数：120；授权席位：20' }
      drafts.set(id, saved)
      return saved
    }
    const actMatch = path.match(/^\/api\/channel\/v1\/projects\/([^/]+)\/actions\/([^/]+)$/)
    if (actMatch) {
      const [, id, action] = actMatch
      const proj = projects.find(p => p.id === id)
      proj.revision += 1
      if (action === 'submitInquiry') {
        proj.stage = 'inquired'
        proj.stageLabel = '待厂商报价'
        proj.actions = []
      } else if (action === 'salesQuote') {
        proj.stage = 'sales_quoted'
        proj.stageLabel = '待客户审阅'
        proj.salesQuotes.push({ id: 'SQ-1', total: 25000, validUntil: options.body.payload.validUntil, lines: options.body.payload.lines })
        proj.actions = []
      } else if (action === 'placeOrder') {
        proj.stage = 'ordered'
        proj.stageLabel = '待厂商供货'
        proj.order = { id: 'ORD-101' }
        proj.actions = []
      } else if (action === 'implement') {
        proj.stage = 'acceptance'
        proj.stageLabel = '待客户验收'
        proj.actions = []
      }
      return { ...proj }
    }
    const getMatch = path.match(/^\/api\/channel\/v1\/projects\/([^/?]+)$/)
    if (getMatch) {
      return { ...projects.find(p => p.id === getMatch[1]) }
    }
    if (path === '/api/channel/v1/opportunities/preview') {
      return { matches: [{ partnerId: 'P-1', name: '智造系统集成团队', owner: '王经理' }] }
    }
    if (path === '/api/channel/v1/visits' && method === 'POST') {
      const v = { id: 'V-1', revision: 1, ...options.body }
      visits.push(v)
      return v
    }
    if (path === '/api/channel/v1/visits/V-1/confirm' && method === 'POST') {
      return { id: 'OPP-88', opportunityId: 'OPP-88' }
    }
    return {}
  }

  const scope = effectScope()
  const conv = scope.run(() => useAiConversation({
    request: mockRequest,
    stream: async () => ({ unsupported: true }),
    organizationId: '236',
    userId: '1',
    storage,
  }, { value: null }))
  await conv.loadProjects()

  await conv.dispatch('我们是一家 120 人的制造企业，计划采购 ERP，需要财务和库存模块，希望云部署，授权席位 20 人。请直接发起厂商询价。')
  assert.equal(conv.approvalOpen.value, true)
  assert.equal(conv.approval.value.kind, 'inquiry_workflow')
  assert.equal(conv.approval.value.projectId, '__create__')
  assert.equal(conv.approval.value.autoSend, true)
  assert.equal(conv.approval.value.selectedProductId, '34')

  await conv.approve()
  assert.equal(conv.approvalOpen.value, false)
  const lastInquiryTurn = conv.turns.value.at(-1)
  assert.equal(lastInquiryTurn.stepsLog.length, 3)
  assert.equal(lastInquiryTurn.project.stage, 'inquired')

  projects[0].stage = 'channel_quoted'
  projects[0].actions = ['salesQuote']
  projects[0].channelQuotes = [{ id: 'CQ-1', total: 20000, deliveryDays: 10, validUntil: '2099-12-31', lines: [{ label: 'ERP 用户授权', quantity: 20, unitPrice: 1000 }] }]
  await conv.loadProjects()
  conv.selectedId.value = '101'

  await conv.dispatch('给当前项目按加价 25% 生成并发送对客报价')
  assert.equal(conv.approval.value.kind, 'sales_quote')
  assert.equal(conv.approval.value.lines[0].unitPrice, '1250.00')
  await conv.approve()
  assert.equal(conv.turns.value.at(-1).project.stage, 'sales_quoted')

  projects[0].stage = 'confirmed'
  projects[0].actions = ['placeOrder']
  await conv.loadProjects()

  await conv.dispatch('客户已确认报价，帮我正式下单')
  assert.equal(conv.approval.value.kind, 'place_order')
  await conv.approve()
  assert.equal(conv.turns.value.at(-1).project.stage, 'ordered')
  assert.equal(conv.turns.value.at(-1).project.order?.id, 'ORD-101')

  projects[0].stage = 'supplied'
  projects[0].actions = ['implement']
  await conv.loadProjects()

  await conv.dispatch('提交实施验收：已完成部署与财务初始化培训')
  assert.equal(conv.approval.value.kind, 'submit_acceptance')
  await conv.approve()
  assert.equal(conv.turns.value.at(-1).project.stage, 'acceptance')

  await conv.dispatch('记一条拜访：刚去客户现场复盘，另外客户还需要把 ERP 对接 MES 排程接口')
  assert.equal(conv.approval.value.kind, 'visit_opportunity')
  assert.equal(conv.approval.value.criteria.category, 'integration')
  await conv.approve()
  assert.equal(conv.turns.value.at(-1).opportunityLink?.id, 'OPP-88')
  assert.equal(visits.length, 1)

  scope.stop()
})

test('直购下单、催办佣金、申请开票与提交工单技能均通过正式接口打包审批并自动提交', async () => {
  const storage = memoryStorage()
  const submitted = []

  async function mockRequest(path, options = {}) {
    if (path === '/api/ai/workspace/route') {
      return routeLocalWorkspace(options.body.text)
    }
    if (options.method === 'POST') {
      submitted.push([path, options.body])
      if (path.endsWith('/orders')) return { id: '501' }
      return {}
    }
    if (path.startsWith('/api/channel/v1/projects?')) {
      return { items: [], next_cursor: null }
    }
    if (path.startsWith('/api/retail/v1/offers')) {
      return { items: [{ product_id: '11', manufacturer: '畅捷通', name: '云财务', unit_cents: 199800, annual: true }], next_cursor: null }
    }
    if (path === '/api/channel/v1/organization-links') {
      return { items: [{ id: '31', name: '海川精密机械制造有限公司' }] }
    }
    if (path.includes('view=commission')) {
      return { items: [{ id: '401', status: 'settlement', product_name: '云财务', customer: '海川精密机械制造有限公司', manufacturer: '畅捷通', commission: { cents: 99900 } }] }
    }
    if (path.startsWith('/api/retail/v1/orders')) {
      return { items: [{ id: '401', product_name: '云财务', customer: '海川精密机械制造有限公司', total_cents: 199800, paid_at: '2026-11-20T08:00:00Z' }], next_cursor: null }
    }
    if (path.startsWith('/api/retail/v1/operations/finance')) {
      return { items: [], next_cursor: null }
    }
    if (path.startsWith('/api/retail/v1/operations/partners')) {
      return { items: [{ id: '237', name: '畅捷通' }], next_cursor: null }
    }
    return { items: [], next_cursor: null }
  }

  const scope = effectScope()
  const conv = scope.run(() => useAiConversation({
    request: mockRequest,
    stream: async () => ({ unsupported: true }),
    organizationId: '236',
    userId: '1',
    storage,
  }, { value: null }))
  await conv.loadProjects()

  await conv.dispatch('帮我代客直购下单 2 套云财务')
  assert.equal(conv.approval.value.kind, 'assisted_order')
  assert.equal(conv.approval.value.quantity, 2)
  await conv.approve()
  assert.equal(submitted.at(-1)[0], '/api/retail/v1/orders')
  assert.equal(submitted.at(-1)[1].quantity, 2)

  await conv.dispatch('帮我催办待结算佣金')
  assert.equal(conv.approval.value.kind, 'remind_commission')
  await conv.approve()
  assert.equal(submitted.at(-1)[0], '/api/retail/v1/orders/401/remind')

  await conv.dispatch('帮我为已收款的直购订单申请开票，抬头海川精密机械制造有限公司')
  assert.equal(conv.approval.value.kind, 'apply_invoice')
  assert.equal(conv.approval.value.invoiceTitle, '海川精密机械制造有限公司')
  await conv.approve()
  assert.equal(submitted.at(-1)[0], '/api/retail/v1/operations/finance/invoices')

  await conv.dispatch('帮我提交一张授权激活服务工单：付款后尚未开通云财务账号')
  assert.equal(conv.approval.value.kind, 'create_ticket')
  await conv.approve()
  assert.equal(submitted.at(-1)[0], '/api/retail/v1/operations/tickets')

  scope.stop()
})

test('语音输入编码标准 16kHz 单声道 RIFF WAVE 并无损拼接到输入框', () => {
  const chunk = new Float32Array(4800)
  for (let i = 0; i < chunk.length; i++) chunk[i] = Math.sin(i / 10) * 0.5
  const base64 = encodeMonoWavBase64([chunk], 48000, 16000)
  const raw = Buffer.from(base64, 'base64')

  assert.equal(raw.subarray(0, 4).toString('ascii'), 'RIFF')
  assert.equal(raw.subarray(8, 12).toString('ascii'), 'WAVE')
  assert.equal(raw.readUInt16LE(22), 1, '单声道')
  assert.equal(raw.readUInt32LE(24), 16000, '降采样至 16kHz')
  assert.equal(raw.length, 44 + 1600 * 2)

  assert.equal(appendTranscript('', ' 帮我发对客报价 '), '帮我发对客报价')
  assert.equal(appendTranscript('给财务共享中心', '加价25%发报价'), '给财务共享中心加价25%发报价')
  assert.equal(appendTranscript('ERP', 'MES对接'), 'ERP MES对接')

  assert.equal(computeVoiceBarLevel(new Float32Array(256)), 0, '静音帧保持圆点基线')
  assert.ok(computeVoiceBarLevel(chunk) > 0.35 && computeVoiceBarLevel(chunk) <= 1, '说话帧映射为动态竖条高度')
})

test('客户信息查询、经营汇总查询与多轮自由对话直接返回真实回答与数据卡片，不答非所问', async () => {
  const storage = memoryStorage()
  let chatHistorySent = null

  async function mockLiveRequest(path, options = {}) {
    if (path.startsWith('/api/channel/v1/projects?')) {
      return {
        items: [{ id: '1', title: '海川 ERP 采购', stage: 'requested', stageLabel: '待整理需求', nextStep: '提交厂商询价', isTodo: true, actions: ['submitInquiry'] }],
        next_cursor: null,
      }
    }
    if (path === '/api/ai/workspace/route') {
      const text = options.body.text
      if (text.includes('所有客户信息')) return { intent: 'query_customers', use_project_requirement: false }
      return { intent: 'chat', use_project_requirement: false }
    }
    if (path.startsWith('/api/retail/v1/operations/customers')) {
      return {
        items: [
          { id: 'o239', name: '海川精密机械制造有限公司', contact: '陈志远 · 生产副总', note: '120人离散制造企业', linked: true, prospect: false },
          { id: 'p32', name: '星河光电仪器有限公司', contact: '郑浩 · 总经理助理', note: '明年一季度升级云ERP', linked: false, prospect: true },
        ],
        next_cursor: null,
      }
    }
    if (path === '/api/ai/workspace/chat') {
      chatHistorySent = options.body.messages
      return {
        reply: '陈志远是海川精密机械制造有限公司的生产副总，建议重点切入云端业财与车间排程协同。',
        links: ['customers', 'renewals'],
      }
    }
    return {}
  }

  const scope = effectScope()
  const conv = scope.run(() => useAiConversation({
    request: mockLiveRequest,
    stream: async () => ({ unsupported: true }),
    organizationId: '236',
    userId: '1',
    storage,
  }, { value: null }))
  await conv.loadProjects()

  await conv.dispatch('帮我查看一下我的所有客户信息')
  const custTurn = conv.turns.value.at(-1)
  assert.equal(custTurn.customersCard.items.length, 2)
  assert.equal(custTurn.customersCard.linkedCount, 1)
  assert.equal(custTurn.customersCard.prospectCount, 1)

  await conv.dispatch('陈志远是哪家公司的？给我一点跟进建议')
  const chatTurn = conv.turns.value.at(-1)
  assert.match(chatTurn.text, /陈志远是海川精密机械制造有限公司/)
  assert.equal(chatTurn.chatLinks.length, 2)
  assert.equal(chatHistorySent.length, 3, '携带前序对话上下文发给大模型')

  const firstSessionId = conv.activeSessionId.value
  conv.startNewSession()
  assert.equal(conv.turns.value.length, 0)
  assert.equal(conv.sessions.value.length, 2)

  conv.switchSession(firstSessionId)
  assert.equal(conv.turns.value.length, 4, '切回历史会话后完整恢复记录')
  scope.stop()

  const scopeReload = effectScope()
  const reloaded = scopeReload.run(() => useAiConversation({
    request: mockLiveRequest,
    organizationId: '236',
    userId: '1',
    storage,
  }, { value: null }))
  assert.equal(reloaded.turns.value.length, 4, '刷新重进后自动恢复上次活跃对话')
  scopeReload.stop()

  const restricted = effectScope()
  const consultant = restricted.run(() => useAiConversation({
    request: mockLiveRequest, organizationId: '236', userId: '1', memberRole: 'CONSULTANT', storage,
  }, { value: null }))
  assert.equal(consultant.turns.value.length, 0, '降权后不恢复主管会话')
  restricted.stop()

  const scopeOtherUser = effectScope()
  const otherUser = scopeOtherUser.run(() => useAiConversation({
    request: mockLiveRequest,
    organizationId: '236',
    userId: '99',
    storage,
  }, { value: null }))
  assert.equal(otherUser.turns.value.length, 0, '同组织其他成员账号不会读取他人对话记录')
  scopeOtherUser.stop()
})

test('SSE 单跳流式打字机逐字渲染、实时工具状态更新与 propose_workflow_skill 直开审批弹窗', async () => {
  const storage = memoryStorage()
  const observedStatuses = []

  async function mockLiveRequest(path) {
    if (path.startsWith('/api/channel/v1/projects?')) {
      return {
        items: [{
          id: '45',
          title: '财务共享中心 ERP 采购',
          revision: 3,
          stage: 'quoted',
          stageLabel: '已拿渠道底价',
          nextStep: '编制并发送对客报价',
          isTodo: true,
          actions: ['salesQuote'],
        }],
        next_cursor: null,
      }
    }
    if (path === '/api/channel/v1/projects/45') {
      return {
        id: '45',
        title: '财务共享中心 ERP 采购',
        revision: 3,
        stage: 'quoted',
        stageLabel: '已拿渠道底价',
        nextStep: '编制并发送对客报价',
        isTodo: true,
        actions: ['salesQuote'],
        channelQuotes: [{
          id: 'CQ-1',
          total: '48000.00',
          deliveryDays: 14,
          validUntil: '2026-12-25',
          lines: [{ label: '云序 ERP 专业版 25席', quantity: 1, unitPrice: '48000.00' }],
        }],
      }
    }
    return {}
  }

  async function mockStream({ messages, onStatus, onRoute, onDelta, onDone }) {
    const latest = messages.at(-1).content
    if (latest.includes('加价 25%')) {
      onRoute({ intent: 'sales_quote', use_project_requirement: true, slots: { markup_percent: 25 } })
      return { unsupported: false, routed: { intent: 'sales_quote' }, streamedAny: false }
    }
    onStatus('正在查询商机拾遗与团队合作人脉')
    observedStatuses.push('status_emitted')
    onDelta('团队已登记 ')
    onDelta('**海岱智造集成伙伴**，可协助对接 MES。')
    onDone({ links: ['opportunities', 'catalog'], model: 'deepseek-v4-1-flash-261017' })
    return { unsupported: false, routed: null, streamedAny: true }
  }

  const scope = effectScope()
  const conv = scope.run(() => useAiConversation({
    request: mockLiveRequest,
    stream: mockStream,
    organizationId: '236',
    userId: '1',
    storage,
  }, { value: null }))
  await conv.loadProjects()

  await conv.dispatch('我们团队有能对接 MES 的合作人脉吗？')
  const streamedTurn = conv.turns.value.at(-1)
  assert.equal(observedStatuses.length, 1)
  assert.equal(streamedTurn.text, '团队已登记 **海岱智造集成伙伴**，可协助对接 MES。')
  assert.equal(streamedTurn.streaming, false)
  assert.deepEqual(streamedTurn.chatLinks.map(item => item.view), ['opportunities', 'catalog'])

  await conv.dispatch('给财务共享中心 ERP 采购项目加价 25% 发对客报价')
  assert.equal(conv.approvalOpen.value, true)
  assert.equal(conv.approval.value.kind, 'sales_quote')
  assert.equal(conv.approval.value.lines[0].unitPrice, '60000.00')
  conv.declineApproval()

  const s1 = conv.activeSessionId.value
  conv.startNewSession()
  assert.equal(conv.sessions.value.length, 2)
  conv.deleteSession(s1)
  assert.equal(conv.sessions.value.length, 1)
  scope.stop()
})

test('工作台保存外观与回车键偏好，并保护输入法选词', () => {
  const storage = memoryStorage()
  const prefs = useAiWorkspacePreferences(storage)
  assert.equal(prefs.theme.value, 'light')
  assert.equal(prefs.enterSends.value, true)
  prefs.setTheme('dark')
  prefs.setEnterSends(false)
  const restored = useAiWorkspacePreferences(storage)
  assert.equal(restored.theme.value, 'dark')
  assert.equal(restored.enterSends.value, false)

  assert.equal(shouldSendOnEnter({}, true), true)
  assert.equal(shouldSendOnEnter({}, false), false)
  assert.equal(shouldSendOnEnter({ ctrlKey: true }, false), true)
  assert.equal(shouldSendOnEnter({ metaKey: true }, false), true)
  assert.equal(shouldSendOnEnter({ shiftKey: true }, true), false)
  assert.equal(shouldSendOnEnter({ isComposing: true }, true), false)
  assert.equal(shouldSendOnEnter({ keyCode: 229 }, true), false)
})

test('重命名的会话在刷新与继续发送消息后保留自定义标题', () => {
  const store = createAiSessionStore('workspace', memoryStorage())
  const { activeId, sessions } = store.loadInitial()
  store.renameSession(activeId, sessions, activeId, '  财务采购讨论  ')
  const [restored] = store.loadInitial().sessions
  assert.equal(restored.title, '财务采购讨论')
  const continued = store.buildUpdatedSession(restored, [{ id: 1, role: 'user', text: '新的消息' }], '')
  assert.equal(continued.title, '财务采购讨论')
})

test('富文本渲染安全转义并支持标题、列表与表格', () => {
  const html = formatBubbleHtml('## 客户盘点\n- **海川精工** `<script>`\n1. 首期续签\n\n| 客户 | 状态 |\n| --- | --- |\n| 海川 | 正常 |')
  assert.match(html, /class="ai-md-h">客户盘点/)
  assert.match(html, /<strong>海川精工<\/strong>/)
  assert.match(html, /&lt;script&gt;/)
  assert.match(html, /class="ai-md-list"/)
  assert.match(html, /class="ai-md-table"/)
})

test('站内 Markdown 链接安全白名单渲染并拦截外链与脚本注入', () => {
  const html = formatBubbleHtml('前往 [客户档案管理](/login/dealer?view=customers&order_id=12) 或 [表格工作台](/tables)，屏蔽 [坏链](javascript:alert(1))、[外链](https://evil.example/x)、[协议相对](//evil.example/x)。')
  assert.match(html, /<a href="\/login\/dealer\?view=customers&amp;order_id=12" class="ai-md-link" data-ai-nav="\/login\/dealer\?view=customers&amp;order_id=12">客户档案管理<\/a>/)
  assert.match(html, /<a href="\/tables" class="ai-md-link" data-ai-nav="\/tables">表格工作台<\/a>/)
  assert.doesNotMatch(html, /href="javascript:/i)
  assert.doesNotMatch(html, /href="https:\/\/evil/)
  assert.doesNotMatch(html, /href="\/\/evil/)
  assert.match(html, /\[坏链\]\(javascript:alert\(1\)\)/)

  assert.deepEqual(parseInternalPath('/login/customer?view=retail-orders&order_id=901'), {
    href: '/login/customer?view=retail-orders&order_id=901',
    pathname: '/login/customer',
    portal: 'customer',
    view: 'retail-orders',
    params: { order_id: '901' },
  })
  assert.equal(parseInternalPath('https://evil.example/phish'), null)
  assert.equal(parseInternalPath('//evil.example/phish'), null)
})

test('流式客户端透传 page_context 并解析 event: action 站点控制指令', async () => {
  const globals = Object.getOwnPropertyDescriptors(globalThis)
  Object.defineProperty(globalThis, 'sessionStorage', { configurable: true, value: memoryStorage() })
  const receivedBodies = []
  const actions = []
  let text = ''
  const sseBody = [
    'event: action\ndata: {"type":"navigate","path":"/tables","label":"表格工作台","auto_open":false}\n\n',
    'event: delta\ndata: {"text":"已调出 [表格工作台](/tables)。"}\n\n',
    'event: done\ndata: {"links":[],"model":"test-model"}\n\n',
  ].join('')

  const fetchImpl = async (_path, options) => {
    receivedBodies.push(JSON.parse(options.body))
    return new Response(new ReadableStream({
      start(controller) {
        controller.enqueue(new TextEncoder().encode(sseBody))
        controller.close()
      },
    }), { status: 200, headers: { 'Content-Type': 'text/event-stream' } })
  }

  try {
    saveSession({ token: 'stream-action-test', expiresAt: Date.now() + 60000 })
    const pageContext = { path: '/login/dealer?view=customers', view: 'customers', title: '客户档案' }
    await streamWorkspaceChat({
      messages: [{ role: 'user', content: '把表格链接调出来' }],
      pageContext,
      fetchImpl,
      onAction: act => actions.push(act),
      onDelta: chunk => { text += chunk },
    })
    assert.deepEqual(receivedBodies[0].page_context, pageContext)
    assert.equal(actions.length, 1)
    assert.equal(actions[0].type, 'navigate')
    assert.equal(actions[0].path, '/tables')
    assert.equal(text, '已调出 [表格工作台](/tables)。')
  } finally {
    saveSession(null)
    if (globals.sessionStorage) Object.defineProperty(globalThis, 'sessionStorage', globals.sessionStorage)
    else delete globalThis.sessionStorage
  }
})
