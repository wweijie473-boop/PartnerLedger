import { safeSpreadsheetText } from './cells.js'

export const customerColumns = [
  { key: 'name', label: '企业名称' },
  { key: 'status', label: '客户关系' },
  { key: 'contact', label: '联系人' },
  { key: 'note', label: '服务备注' },
]

function customerStatus(row) {
  return row.linked ? '已关联' : row.prospect ? '潜在客户' : '直购客户'
}

export function filterCustomers(records, keyword, status) {
  const term = keyword.trim().toLowerCase()
  return records.map(row => ({ ...row, status: customerStatus(row) })).filter(row =>
    (!status || row.status === status) &&
    [row.name, row.contact, row.note].some(value => String(value ?? '').toLowerCase().includes(term)))
}

export function customerGrid(records) {
  const columns = customerColumns.map(({ label }) => ({ label, kind: 'text' }))
  return {
    getSheet: async () => ({ id: 'dealer-customers', name: '客户信息', rowCount: records.length, columns, revision: 1, canEdit: false }),
    getWindow: async ({ row, col, height, width }) => {
      const cells = []
      for (let y = row; y < Math.min(row + height, records.length); y++) {
        for (let x = col; x < Math.min(col + width, columns.length); x++) {
          const input = records[y][customerColumns[x].key]
          if (input) cells.push({ row: y, col: x, input })
        }
      }
      return { revision: 1, cells }
    },
  }
}

export function customerPrintCSV(columns, rows) {
  const header = columns.map(key => customerColumns.find(column => column.key === key).label)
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
`

export async function printCustomerDocument(element, name) {
  const frame = document.createElement('iframe')
  frame.setAttribute('title', '客户信息打印预览')
  frame.setAttribute('aria-hidden', 'true')
  frame.tabIndex = -1
  frame.style.cssText = 'position:fixed;left:0;top:0;width:1px;height:1px;border:0;opacity:0;pointer-events:none'
  document.body.append(frame)
  try {
    const page = frame.contentDocument
    page.documentElement.lang = 'zh-CN'
    page.title = name
    const style = page.createElement('style')
    style.textContent = printCSS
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
