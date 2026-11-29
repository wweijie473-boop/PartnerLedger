export function resolveDealerProjectPrompt(projects = []) {
  const todo = projects.find(item => item?.isTodo)
  const actions = todo?.actions ?? []
  if (actions.includes('submitInquiry')) return '请根据当前项目的采购需求整理字段并准备询价草稿'
  if (actions.includes('salesQuote')) return '帮我根据厂商刚给的渠道底价加价 25% 生成对客报价单'
  if (actions.includes('placeOrder')) return '客户已经确认对客报价了，帮我直接锁定正式采购订单'
  if (actions.includes('implement')) return '实施部署和关键用户培训已完成，帮我提交客户验收'
  return '帮我查一下当前项目进展'
}

export function buildMorningBriefing(role, badgeState, projects = []) {
  const items = Array.isArray(badgeState?.items) ? badgeState.items : []
  if (!items.length) return []

  return items.map(alert => {
    let prompt = '帮我盘点当前待办事项并给出下一步建议'
    let actionLabel = '一键推进'

    if (role === 'dealer') {
      if (alert.view === 'projects') {
        prompt = resolveDealerProjectPrompt(projects)
        actionLabel = 'AI 办理项目'
      } else if (alert.view === 'commission') {
        prompt = '帮我筛选待结算佣金的直购订单并一键发送催办提醒'
        actionLabel = '一键催办佣金'
      } else if (alert.view === 'renewals') {
        prompt = '帮我梳理 30 天内即将到期的年度授权客户，并给出续费跟进建议'
        actionLabel = '分析续费跟进'
      } else if (alert.view === 'service-tickets') {
        prompt = '帮我查看厂商已回复的服务工单处理方案，并指导下一步跟进'
        actionLabel = '查看工单方案'
      }
    } else if (role === 'vendor') {
      if (alert.view === 'projects') {
        prompt = '帮我给当前待报价的渠道询价项目发送渠道底价'
        actionLabel = '生成渠道底价'
      } else if (alert.view === 'manufacturer-receipts') {
        prompt = '帮我登记当前待收款直购订单的厂商收款凭证'
        actionLabel = '登记收款入账'
      } else if (alert.view === 'manufacturer-settlements') {
        prompt = '帮我为待结算的直购订单办理代理商佣金结算登记'
        actionLabel = '办理分佣结算'
      } else if (alert.view === 'vendor-finance') {
        prompt = '帮我盘点当前待办理的代理商预存、开票和报销申请明细'
        actionLabel = '盘点财务申请'
      } else if (alert.view === 'vendor-tickets') {
        prompt = '帮我查看待处理的渠道售后工单并准备回复方案'
        actionLabel = '草拟工单回复'
      }
    } else if (role === 'customer') {
      if (alert.view === 'projects') {
        prompt = '帮我核对当前待确认的对客报价单并准备确认审批'
        actionLabel = '审阅报价/验收'
      } else if (alert.view === 'retail-orders') {
        prompt = '帮我核对并确认当前待我确认的厂商软件直购订单'
        actionLabel = '确认直购订单'
      }
    }

    return {
      id: alert.view,
      description: alert.description,
      count: Number(alert.count) || 0,
      actionLabel,
      prompt,
    }
  })
}
