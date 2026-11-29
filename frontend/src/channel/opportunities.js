export const categoryLabels = Object.freeze({
  integration: '系统对接服务', connector: '成品接口 / 连接器', plugin: '开发工具插件',
  migration: '数据迁移', training: '实施培训', other: '其他能力',
})
export const systemLabels = Object.freeze({
  erp: 'ERP', mes: 'MES', oa: 'OA', ide: 'IDE', wms: 'WMS', crm: 'CRM', other: '其他系统',
})
export const opportunityStages = Object.freeze({
  open: '待跟进', introduced: '已引荐', won: '已促成', lost: '未促成', settled: '介绍费已结清',
})
export const contactFields = Object.freeze({
  version: '软件与接口版本', interfaceAccess: '接口开放条件', region: '实施地区与方式', availability: '交付档期',
})
const twoSystems = ['integration', 'connector', 'migration']
const copy = value => structuredClone(value)

function questionsFor({ category, source, target }) {
  if (!category) return ['需要购买成品接口、委托开发对接服务，还是使用开发工具插件？']
  if (category === 'other') return ['这项能力暂未归类，请先与客户澄清；不会自动推荐人选。']
  const questions = []
  if (!source || source === 'other') questions.push('涉及哪类软件或开发工具？')
  if (twoSystems.includes(category) && (!target || target === 'other')) questions.push('数据要从哪个系统连接或迁移到哪个目标系统？')
  return questions
}

export function suggestOpportunity(note = '') {
  const residual = note.split(/[；;。\n，,]/).map(part => part.trim()).filter(part => part && /另外|还需|还要|额外|另需|还想|也需要/.test(part))
  const suggestedNote = residual.join('；') || note.trim()
  const options = [
    ['plugin', /插件/], ['migration', /迁移/], ['training', /培训/],
    ['integration', /系统对接|对接服务|定制开发/], ['connector', /成品接口|连接器/],
  ]
  const found = options.filter(([, rule]) => rule.test(suggestedNote))
  const pair = suggestedNote.match(/\b(ERP|MES|OA|IDE|WMS|CRM)\b\s*[\u4e00-\u9fff]{0,12}?(对接|连接|同步|→|至|到)\s*[\u4e00-\u9fff]{0,8}?\s*\b(ERP|MES|OA|IDE|WMS|CRM)\b/i)
  const category = found.length === 1 ? found[0][0] :
    !found.length && pair && /对接|连接|同步/.test(pair[2]) ? 'integration' : ''
  const single = suggestedNote.match(/\b(ERP|MES|OA|IDE|WMS|CRM)\b\s*(?:插件|培训)/i)
  const result = { category, source: pair?.[1].toLowerCase() || single?.[1].toLowerCase() || '', target: pair?.[3].toLowerCase() || '' }
  return { ...result, suggestedNote, questions: questionsFor(result) }
}

function safeBrief(item) {
  const systems = [systemLabels[item.source], systemLabels[item.target]].filter(Boolean)
  return ['有一项企业软件配套需求。', '能力：' + (categoryLabels[item.category] || '待澄清') + '。',
    ...(systems.length ? ['涉及系统：' + systems.join(' → ') + '。'] : []),
    '请确认支持的版本、交付方式和是否可承接。'].join('')
}

function matchesFor(item, partners) {
  if (questionsFor(item).length) return []
  return partners.filter(partner => {
    if (item.rejections?.some(entry => entry.partnerId === partner.id)) return false
    if (partner.category !== item.category) return false
    return ['source', 'target'].every(key => !item[key] || !partner[key] || item[key] === partner[key])
  }).map(partner => {
    const aligned = ['source', 'target'].filter(key => item[key] && item[key] === partner[key])
    const missing = ['source', 'target'].filter(key => item[key] && !partner[key])
    return { partnerId: partner.id, name: partner.name, owner: partner.owner, evidence: partner.evidence,
      checks: copy(item.contactReviews?.[partner.id]?.checks || {}),
      reviewNote: item.contactReviews?.[partner.id]?.note || '',
      reason: [categoryLabels[item.category], ...aligned.map(key => systemLabels[item[key]])].join(' · '),
      caveat: [!partner.evidence ? '仅有团队登记的能力，尚无案例佐证。' : '',
        missing.length ? '未记录对 ' + missing.map(key => systemLabels[item[key]]).join('、') + ' 的支持。' : '',
        '确切版本、档期和报价仍需向伙伴核实。'].join(''), specificity: aligned.length }
  }).sort((left, right) => Number(!!right.evidence) - Number(!!left.evidence) ||
    right.specificity - left.specificity || left.partnerId.localeCompare(right.partnerId))
}

export function previewPartnerMatches(capability, partners) {
  return { questions: questionsFor(capability), matches: matchesFor(capability, partners), brief: safeBrief(capability) }
}
