export const roles = {
  reseller: { label: '代理商' },
  manufacturer: { label: '软件厂商' },
  customer: { label: '企业客户' },
}

export const stageLabels = {
  requested: '待整理需求', customer_info: '待客户补资料', inquired: '待厂商报价', vendor_info: '待补询价资料',
  channel_quoted: '渠道已报价', channel_revision: '渠道报价待改版', sales_quoted: '待客户审阅',
  sales_revision: '对客报价待改版', confirmed: '已确认待下单', ordered: '待厂商供货',
  supplied: '待代理商实施', acceptance: '待客户验收', rectification: '待整改', completed: '已验收',
  processing: '代理商跟进中', channel_wait: '渠道报价已发送', shipped: '已供货',
}

export const projectScopeLabels = { all: '全部项目', mine: '待我处理', partners: '协作方处理中' }

export function projectTodoRows(projects) {
  return projects.filter(project => project.isTodo || project.stage === 'completed').sort((a, b) => {
    const groupOrder = Number(a.stage === 'completed') - Number(b.stage === 'completed')
    if (groupOrder) return groupOrder
    if (!a.dueDate || !b.dueDate) return Number(!a.dueDate) - Number(!b.dueDate)
    return a.dueDate.localeCompare(b.dueDate)
  })
}

export const actionLabels = {
  requestInfo: '要求补资料', replyInfo: '回复资料', submitInquiry: '提交厂商询价', withdrawInquiry: '撤回询价',
  channelQuote: '发送渠道报价', salesQuote: '发送对客报价', reviseChannel: '请求厂商改价', reviseSales: '请求修改方案',
  confirmSales: '确认此版报价', placeOrder: '确认下单', supply: '登记供货与授权', implement: '提交实施验收',
  rectify: '退回整改', accept: '确认验收', flagGap: '标记不支持的附加需求',
}

const owners = {
  requested: 'reseller', customer_info: 'customer', inquired: 'manufacturer', vendor_info: 'reseller',
  channel_quoted: 'reseller', channel_revision: 'manufacturer', sales_quoted: 'customer', sales_revision: 'reseller',
  confirmed: 'reseller', ordered: 'manufacturer', supplied: 'reseller', acceptance: 'customer', rectification: 'reseller',
}

export function projectHandlerLabel(project, role) {
  if (project.stage === 'completed') return '协作已完成'
  const actor = { dealer: 'reseller', vendor: 'manufacturer', customer: 'customer' }[role]
  if (project.isTodo) return (roles[actor]?.label || '当前组织') + '（本方）'
  const owner = ['processing', 'channel_wait'].includes(project.stage) ? 'reseller' : owners[project.stage]
  const label = owner === actor ? '' : roles[owner]?.label
  return label || '协作方'
}
