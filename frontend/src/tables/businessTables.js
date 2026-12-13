import { safeSpreadsheetText } from './cells.js'

export const reports = {
  customers: {
    title: '客户信息', description: '代理商客户档案', placeholder: '企业、联系人或备注',
    status: '客户关系', defaults: ['name', 'status'],
    labels: { name: '企业名称', status: '客户关系', contact: '联系人', note: '服务备注' },
  },
  projects: {
    title: '项目信息', description: '客户项目', placeholder: '编号、项目、客户或产品',
    status: '项目阶段', date: 'due', defaults: ['number', 'title', 'customer', 'status', 'due'],
    labels: { number: '项目编号', title: '项目名称', customer: '客户名称', product: '软件产品', manufacturer: '厂商', status: '项目阶段', due: '目标日期' },
  },
  orders: {
    title: '订单信息', description: '项目采购与厂商直收订单', placeholder: '订单号、客户、项目或产品',
    status: '订单状态', date: 'created', defaults: ['number', 'origin', 'customer', 'product', 'status', 'amount'],
    labels: {
      number: '订单号', origin: '订单来源', customer: '客户名称', title: '关联项目', product: '软件产品', manufacturer: '厂商',
      created: '下单日期', status: '订单状态', amount: '订单金额（元）', cost: '渠道成本（元）', commission: '应计佣金（元）',
      receipt: '客户付代理商', payout: '代理商付厂商',
    },
  },
}

export function historyReportTitle(source) {
  if (source === 'sheet') return '自定义表格'
  return reports[source || 'customers']?.title ?? '客户信息'
}

export function historyColumnLabel(source, key) {
  if (source === 'sheet') return key
  return reports[source || 'customers']?.labels?.[key] ?? key
}

export function todayBeijingDate(date = new Date()) {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(date)
  const map = Object.fromEntries(parts.map(p => [p.type, p.value]))
  return `${map.year}-${map.month}-${map.day}`
}

export function downloadBlob(blob, filename) {
  const uri = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = uri
  link.download = filename
  link.click()
  setTimeout(() => URL.revokeObjectURL(uri), 1000)
}

export function visibleReports(user) {
  if (user?.organization.kind !== 'RESELLER') return []
  if (user.member_role === 'ENGINEER') return ['projects']
  return ['OWNER', 'CONSULTANT'].includes(user.member_role) ? Object.keys(reports) : []
}

export function filterRecords(records, source, filters) {
  const term = filters.search.trim().toLowerCase()
  const { date } = reports[source]
  return records.filter(row => {
    if (filters.status && row.status !== filters.status || filters.origin && row.origin !== filters.origin) return false
    if (filters.from && (!row[date] || row[date] < filters.from)) return false
    if (filters.to && (!row[date] || row[date] > filters.to)) return false
    return !term || Object.keys(reports[source].labels).some(key => String(row[key] ?? '').toLowerCase().includes(term))
  })
}

export function businessGrid(source, fields, records) {
  const columns = fields.map(({ label }) => ({ label, kind: 'text' }))
  return {
    getSheet: async () => ({ id: 'dealer-' + source, name: reports[source].title, rowCount: records.length, columns, revision: 1, canEdit: false }),
    getWindow: async ({ row, col, height, width }) => {
      const cells = []
      for (let y = row; y < Math.min(row + height, records.length); y++) {
        for (let x = col; x < Math.min(col + width, columns.length); x++) {
          const input = records[y][fields[x].key]
          if (input) cells.push({ row: y, col: x, input })
        }
      }
      return { revision: 1, cells }
    },
  }
}

export function businessCSV(columns, rows) {
  const header = columns.map(column => column.label)
  return '\uFEFF' + [header, ...rows].map(row => row.map(value =>
    '"' + safeSpreadsheetText(String(value ?? '')).replaceAll('"', '""') + '"').join(',')).join('\r\n') + '\r\n'
}

const printCSS = `
@page { size: A4; margin: 15mm; }
* { box-sizing: border-box; }
body { margin: 0; color: #1b2635; font: 10.5pt/1.45 "Microsoft YaHei", "PingFang SC", sans-serif; }
h2, p { margin: 0; }
h2 { font-size: 19pt; }
.print-heading { margin: 0 0 6mm; }
.print-heading p { margin-top: 2mm; }
.print-meta { color: #455467; overflow-wrap: anywhere; }
table { width: 100%; table-layout: fixed; border-collapse: collapse; }
thead { display: table-header-group; }
th, td { border: .2mm solid #9daab9; padding: 1.8mm 2.3mm; text-align: left; vertical-align: top; overflow-wrap: anywhere; white-space: pre-wrap; }
th { background: #edf2f8; print-color-adjust: exact; -webkit-print-color-adjust: exact; }
tr { break-inside: avoid; }
.print-seal { margin-top: 5mm; break-inside: avoid; display: flex; justify-content: flex-end; align-items: center; gap: 3mm; }
.print-seal img { width: 33mm; height: 33mm; object-fit: contain; }
.print-signature { margin-top: 9mm; break-inside: avoid; display: flex; justify-content: flex-end; }
.print-signature-block { position: relative; min-width: 58mm; min-height: 36mm; padding: 5mm 6mm; display: flex; flex-direction: column; justify-content: center; align-items: flex-end; gap: 1.8mm; text-align: right; }
.print-signature-org { font-weight: 600; color: #1b2635; }
.print-signature-date { color: #455467; font-size: 9.5pt; }
.print-seal-overlay { position: absolute; right: 7mm; top: 50%; transform: translateY(-50%); width: 38mm; height: 38mm; object-fit: contain; mix-blend-mode: multiply; pointer-events: none; }
`

export async function printDocument(element, name) {
  const frame = document.createElement('iframe')
  frame.setAttribute('title', name + '打印预览')
  frame.setAttribute('aria-hidden', 'true')
  frame.tabIndex = -1
  frame.style.cssText = 'position:fixed;left:0;top:0;width:1px;height:1px;border:0;opacity:0;pointer-events:none'
  document.body.append(frame)
  try {
    const page = frame.contentDocument
    page.documentElement.lang = 'zh-CN'
    page.title = name
    const style = page.createElement('style')
    const wide = element.querySelectorAll('thead th').length > 6
    style.textContent = printCSS + (wide ? '@page { size: A4 landscape; margin: 10mm; } body { font-size: 9pt; } th, td { padding: 1.4mm; }' : '')
    page.head.append(style)
    page.body.append(page.importNode(element, true))
    await Promise.all(Array.from(page.images, image => image.decode()))
    const view = frame.contentWindow
    view.addEventListener('afterprint', () => frame.remove(), { once: true })
    view.focus()
    view.print()
    // Some browsers omit afterprint when their print dialog is dismissed.
    setTimeout(() => frame.remove(), 5 * 60_000)
  } catch (error) {
    frame.remove()
    throw error
  }
}
