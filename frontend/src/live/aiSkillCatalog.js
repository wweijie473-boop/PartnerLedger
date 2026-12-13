export const workspaceSkills = Object.freeze({
  match_products: '产品匹配选型',
  prepare_inquiry: '准备采购询价',
  submit_inquiry: '一键建项与厂商询价',
  sales_quote: '编制并发送对客报价',
  place_order: '代客确认正式下单',
  submit_acceptance: '提交项目实施验收',
  capture_visit_opportunity: '记拜访并转团队商机',
  assisted_order: '代关联客户直购下单',
  remind_commission: '催办待结算佣金',
  apply_invoice: '申请已收款订单开票',
  create_ticket: '提交厂商服务工单',
  query_customers: '查询客户档案',
  query_operations: '查询经营数据',
  project_status: '查询项目进展与待办',
})

const ownerSkills = new Set(['sales_quote', 'place_order', 'remind_commission', 'apply_invoice', 'query_operations'])

export function canUseDealerSkill(memberRole = 'OWNER', intent) {
  return memberRole === 'OWNER' || (memberRole === 'CONSULTANT' && !ownerSkills.has(intent))
}

export const skillShortcuts = Object.freeze([
  {
    id: 'submit_inquiry',
    label: '一键建项并询价',
    icon: 'request',
    description: '提取采购条件、匹配产品、建项并向厂商发询价',
    prompt: '根据当前项目的采购需求匹配产品并发起厂商询价',
  },
  {
    id: 'sales_quote',
    label: '发送对客报价',
    icon: 'quote',
    description: '基于渠道底价按加价比例生成对客报价并发送',
    prompt: '帮我给当前已拿到渠道报价的项目加价 25% 生成并发送对客报价',
  },
  {
    id: 'place_order',
    label: '确认正式下单',
    icon: 'order',
    description: '核对客户已确认报价与上游有效期后一键下单',
    prompt: '帮我给客户已确认报价的项目正式下单',
  },
  {
    id: 'submit_acceptance',
    label: '提交实施验收',
    icon: 'delivery',
    description: '登记部署、培训与迁移说明并发起客户验收',
    prompt: '帮我给已供货项目提交实施验收：已完成部署与关键用户培训，请验收',
  },
  {
    id: 'capture_visit_opportunity',
    label: '记拜访转商机',
    icon: 'workflow',
    description: '拆分拜访中的附加需求、预匹配伙伴并沉淀商机',
    prompt: '记拜访：刚和客户核对了主项目进度，另外客户还需要 ERP 对接 MES 接口开发服务',
  },
  {
    id: 'assisted_order',
    label: '代客直购下单',
    icon: 'catalog',
    description: '选择上架直购软件与份数，一键生成客户确认单',
    prompt: '帮我给关联客户代客下单 1 套直购产品',
  },
  {
    id: 'remind_commission',
    label: '催办待结佣金',
    icon: 'time',
    description: '筛选可催办的直购订单并向厂商登记结算催办',
    prompt: '帮我催办当前待结算的直购佣金',
  },
  {
    id: 'apply_invoice',
    label: '申请订单开票',
    icon: 'quote',
    description: '定位已收款未开票的直购订单并提交开票抬头',
    prompt: '帮我给已收款的直购订单申请开票',
  },
  {
    id: 'create_ticket',
    label: '提交服务工单',
    icon: 'delivery',
    description: '关联直购订单或合作厂商一键发起售后工单',
    prompt: '帮我向合作厂商提交服务工单：授权激活与初始化配置需要技术支持',
  },
])

function extractRequirementSignals(text) {
  const count = value => {
    const number = Number(value)
    return number >= 1 && number <= 1000000 ? number : null
  }
  const employeeCount = count(text.match(/(\d+)\s*人(?:的|规模|左右|企业|公司|员工)|(?:员工人数|员工)\s*[:：]?\s*(\d+)\s*人/)?.slice(1).find(Boolean))
  const licenseCount = count(text.match(/(?:授权|账号|席位)\s*[:：]?\s*(\d+)\s*(?:席|个|位|人)?|(\d+)\s*(?:个|位|名|席)?\s*(?:授权|账号|席位)/)?.slice(1).find(Boolean))
  const modules = ['财务', '库存', '生产排程', '工序', '质检', '审批', '合同', '文档'].filter(module => text.includes(module))
  if (/采购(?:管理|模块)|[、和与及]采购|采购[、和与及]/.test(text)) modules.push('采购')
  const deployment = ['私有化部署', '私有部署', '本地部署', '云部署', 'SaaS'].find(mode => text.includes(mode)) ?? ''
  return {
    enterprise_type: text.includes('制造企业') ? '制造业' : '',
    employee_count: employeeCount,
    required_modules: modules,
    deployment_mode: deployment === '私有化部署' ? '私有部署' : deployment,
    license_count: licenseCount,
  }
}

function parseNumber(match, min, max) {
  if (!match) return undefined
  const value = Number(match)
  return Number.isFinite(value) && value >= min && value <= max ? value : undefined
}

export function extractLocalSlots(text) {
  const slots = {}
  const markup = text.match(/(?:加价|上浮|毛利|溢价)\s*(\d{1,3}(?:\.\d{1,2})?)\s*%/)
  if (markup) slots.markup_percent = parseNumber(markup[1], 0, 500)

  const delivery = text.match(/(\d{1,4})\s*(?:个工作)?(?:天|日)(?:内)?(?:交付|上线|实施|完成)/)
  if (delivery) slots.delivery_days = parseNumber(delivery[1], 1, 3650)

  const valid = text.match(/有效期?\s*(\d{1,3})\s*天/)
  if (valid) slots.valid_days = parseNumber(valid[1], 1, 365)

  const qty = text.match(/(?:下单|订购|买|购买)\s*(\d{1,4})\s*(?:套|份|个|席|年)|(\d{1,4})\s*(?:套|份)(?:直购|好会计|好生意|好业财|T\+Cloud|云财务|软件|产品)/i)
  if (qty) slots.quantity = parseNumber(qty[1] || qty[2], 1, 10000)

  const colonBody = text.match(/[：:]\s*(.{4,400})$/)?.[1]?.trim()
  if (colonBody) slots.note = colonBody.slice(0, 500)

  const titleMatch = text.match(/抬头(?:为|是|填)?\s*[「“"']?([^，,。；;”"'\n]{2,80})[」”"']?/)
  if (titleMatch) slots.invoice_title = titleMatch[1].trim()

  if (/授权|激活|交付|开通/.test(text)) slots.ticket_category = '授权与交付'
  else if (/结算|佣金|发票|账单|收款/.test(text)) slots.ticket_category = '订单与结算'
  else if (/报错|使用|登录|配置|功能/.test(text)) slots.ticket_category = '产品使用'

  return Object.keys(slots).length ? slots : undefined
}

export function routeLocalWorkspace(text) {
  const clean = text.trim()
  const slots = extractLocalSlots(clean)
  const isQuestionAboutSending = /(?:不|别|无需|先别|不用|暂不).{0,6}(?:发送|提交|发给)|(?:是否|怎么|如何).{0,6}(?:发送|提交)|[？?]$/.test(clean)

  if (/工单|报修|售后支持|技术支持/.test(clean) && !/项目待办/.test(clean)) {
    return { intent: 'create_ticket', use_project_requirement: true, slots }
  }
  if (/开票|发票/.test(clean) && !/报销/.test(clean)) {
    return { intent: 'apply_invoice', use_project_requirement: true, slots }
  }
  if (/催.{0,6}(?:佣金|结算)|(?:佣金|分佣).{0,6}催/.test(clean)) {
    return { intent: 'remind_commission', use_project_requirement: true, slots }
  }
  if (/代客.{0,6}(?:直购|下单)|直购.{0,6}下单|(?:下单|订购|购买).{0,8}(?:好会计|好生意|好业财|T\+Cloud|云财务)/i.test(clean)) {
    return { intent: 'assisted_order', use_project_requirement: true, slots }
  }
  if (/记.{0,4}拜访|拜访.{0,6}(?:记录|客户)|回访.{0,8}另外|(?:另外|额外|还需).{0,16}(?:接口|对接|MES|WMS|OA|CRM|插件)/i.test(clean) &&
      !/询价草稿|发送.{0,6}询价/.test(clean)) {
    return { intent: 'capture_visit_opportunity', use_project_requirement: false, slots }
  }
  if (/(?:提交|发起|登记).{0,6}(?:实施)?验收|实施完成.{0,8}验收/.test(clean)) {
    return { intent: 'submit_acceptance', use_project_requirement: true, slots }
  }
  if (/(?:对客|销售|给客户).{0,6}报价|加价\s*\d+\s*%|生成.{0,4}报价/.test(clean) && !/渠道报价/.test(clean)) {
    return { intent: 'sales_quote', use_project_requirement: true, slots }
  }
  const isAnalyticalOrAdvisory = /(?:为什么|哪些|那些|分析|评估|认为|建议|整理输出|怎么看|可能性|最有可能|写一[段篇封条]|话术|怎么谈|如何|区别|什么是)/.test(clean) &&
    !/帮我(?:准备|发起|发送|提交|生成.{0,4}报价|正式下单|代客)/.test(clean)

  if (isAnalyticalOrAdvisory) {
    return { intent: 'chat', use_project_requirement: false, slots }
  }

  if (/(?:确认|正式|生成).{0,4}下单|报价已确认.{0,6}下单/.test(clean) && !/代客|直购/.test(clean)) {
    return { intent: 'place_order', use_project_requirement: true, slots }
  }
  if (/(?:查看|看看|查一下|列出|有哪些|我的|所有|全部).{0,10}客户|客户(?:档案|信息|列表|名单)/.test(clean) &&
      !/报价|下单|询价/.test(clean)) {
    return { intent: 'query_customers', use_project_requirement: false, slots }
  }
  if (/(?:查看|看看|查一下|我的).{0,8}(?:经营看板|经营数据|资金总览|业绩|续费|多少佣金|直购订单)/.test(clean) &&
      !/催|开票|下单/.test(clean)) {
    return { intent: 'query_operations', use_project_requirement: false, slots }
  }
  if (/进展|进度|到哪|状态|待办|(?:查看|看看|查一下|所有|全部).{0,6}项目/.test(clean) && !/询价|报价|下单|验收/.test(clean)) {
    return { intent: 'project_status', use_project_requirement: true, slots }
  }

  const extracted = extractRequirementSignals(clean)
  const hasExplicitRequirement = Boolean(
    extracted.employee_count || extracted.license_count || extracted.enterprise_type ||
    extracted.required_modules.length || extracted.deployment_mode,
  )

  const sends = /(?:发送|提交|发给|发起|直接发).{0,12}询价|询价.{0,12}(?:发给|发送|提交)/.test(clean) && !isQuestionAboutSending
  const matchOnly = /匹配|推荐|找.{0,4}产品|选型/.test(clean) && !/草稿|询价/.test(clean)
  const prepare = /询价|草稿|采购.{0,6}(?:需求|ERP|软件)|(?:需要|计划采购).{0,12}(?:ERP|MES|OA)/i.test(clean)

  const intent = sends
    ? 'submit_inquiry'
    : matchOnly
      ? 'match_products'
      : prepare
        ? 'prepare_inquiry'
        : 'chat'

  return {
    intent,
    use_project_requirement: !hasExplicitRequirement,
    slots,
  }
}
