import { todayBeijingDate } from './businessTables.js'

const statusMark = {
  met: '✓ 满足',
  unknown: '? 待核实',
  missing: '✗ 不满足',
}

const overallLabel = {
  matched: '✓ 完全匹配',
  needs_confirmation: '? 需人工核对',
  mismatch: '✗ 存在缺口',
}

function findCheck(match, field, value = '') {
  const checks = Array.isArray(match?.checks) ? match.checks : []
  return checks.find(item => item.field === field && (!value || item.value === value))
}

function formatCheckCell(check) {
  if (!check) return '—'
  const mark = statusMark[check.status] || check.status
  return check.detail ? `${mark}（${check.detail}）` : mark
}

export function buildSelectionMatrixSheet(requirementText, parsed = {}, matches = []) {
  const top = (Array.isArray(matches) ? matches : []).slice(0, 4)
  const columns = [
    { label: '需求维度', kind: 'text' },
    { label: '客户具体要求', kind: 'text' },
    ...top.map(item => ({
      label: [item.product?.name, item.product?.version].filter(Boolean).join(' ') || '候选产品',
      kind: 'text',
    })),
    { label: '偏离说明与跟进建议', kind: 'text' },
  ]

  const records = []
  const bgParts = []
  if (parsed.enterprise_type) bgParts.push(parsed.enterprise_type)
  if (parsed.employee_count) bgParts.push(`员工约 ${parsed.employee_count} 人`)
  if (bgParts.length) {
    records.push(['企业背景', bgParts.join(' · '), ...top.map(item => item.category || '标准方案'), '按实际业务流程复核'])
  }

  const modules = Array.isArray(parsed.required_modules) ? parsed.required_modules : []
  for (const mod of modules) {
    records.push([
      '功能模块',
      mod,
      ...top.map(item => formatCheckCell(findCheck(item, 'module', mod))),
      top.some(item => findCheck(item, 'module', mod)?.status === 'missing') ? '缺口项可考虑生态伙伴对接' : '标准模块覆盖',
    ])
  }

  if (parsed.deployment_mode) {
    records.push([
      '部署方式',
      parsed.deployment_mode,
      ...top.map(item => formatCheckCell(findCheck(item, 'deployment'))),
      '确认客户机房/云账号资源',
    ])
  }

  if (parsed.license_count != null) {
    records.push([
      '授权席位',
      `${parsed.license_count} 席`,
      ...top.map(item => formatCheckCell(findCheck(item, 'license'))),
      '以最终并发/命名用户数为准',
    ])
  }

  if (parsed.version) {
    records.push([
      '指定版本',
      parsed.version,
      ...top.map(item => formatCheckCell(findCheck(item, 'version'))),
      '',
    ])
  }

  records.push([
    '综合匹配结论',
    '基于厂商知识库逐项核验',
    ...top.map(item => overallLabel[item.status] || item.status || '待核对'),
    parsed.missing_fields?.length ? `待确认：${parsed.missing_fields.join('、')}` : '关键选型条件已齐备',
  ])

  records.push([
    '满足 / 缺口项统计',
    '自动统计',
    ...top.map(item => {
      const checks = Array.isArray(item.checks) ? item.checks : []
      const met = checks.filter(c => c.status === 'met').length
      const miss = checks.filter(c => c.status === 'missing').length
      return `满足 ${met} 项 / 缺口 ${miss} 项`
    }),
    '数据来自确定性规则引擎，无模型编造',
  ])

  records.push([
    '厂商资料出处',
    '知识库溯源',
    ...top.map(item => {
      const sources = Array.isArray(item.sources) ? item.sources : []
      if (!sources.length) return '厂商尚未录入资料出处'
      return sources.slice(0, 2).map(s => [s.title, s.reference].filter(Boolean).join(' ')).join('；')
    }),
    '可在方案汇报中直接引用',
  ])

  if (requirementText && !records.length) {
    records.push(['原始需求', requirementText.slice(0, 200), ...top.map(() => '待核对'), ''])
  }

  const today = todayBeijingDate()
  return {
    name: `软件选型比选与偏离应答表-${today}`,
    description: `已对照 ${top.length} 款已发布软件产品知识库生成逐项偏离应答表，可直接微调后盖章导出 Excel / PDF。`,
    columns,
    records,
  }
}

const slashDateRe = /^(\d{4})[/.年](\d{1,2})[/.月](\d{1,2})日?$/

export function normalizeDateCell(raw) {
  const clean = String(raw ?? '').trim()
  const match = clean.match(slashDateRe)
  if (!match) return clean
  const year = Number(match[1]), month = Number(match[2]), day = Number(match[3])
  if (month < 1 || month > 12 || day < 1 || day > 31) return clean
  const check = new Date(Date.UTC(year, month - 1, day))
  if (check.getUTCFullYear() !== year || check.getUTCMonth() !== month - 1 || check.getUTCDate() !== day) return clean
  return `${year}-${String(month).padStart(2, '0')}-${String(day).padStart(2, '0')}`
}

export function cleanCSVRecords(columns, records) {
  let trimmedCells = 0
  let normalizedDates = 0
  let removedBlankRows = 0
  let removedDuplicates = 0
  let missingKeyRows = 0
  const seen = new Set()
  const cleaned = []

  for (const row of records) {
    const nextRow = columns.map((col, idx) => {
      const raw = String(row[idx] ?? '')
      let val = raw.trim().replace(/[ \t]{2,}/g, ' ')
      if (val !== raw) trimmedCells++
      const maybeDate = normalizeDateCell(val)
      if (maybeDate !== val) {
        val = maybeDate
        normalizedDates++
      }
      return val
    })
    if (nextRow.every(cell => cell === '')) {
      removedBlankRows++
      continue
    }
    const sig = JSON.stringify(nextRow)
    if (seen.has(sig)) {
      removedDuplicates++
      continue
    }
    seen.add(sig)
    if (!nextRow[0]) missingKeyRows++
    cleaned.push(nextRow)
  }

  return {
    records: cleaned,
    stats: { trimmedCells, normalizedDates, removedBlankRows, removedDuplicates, missingKeyRows },
  }
}
