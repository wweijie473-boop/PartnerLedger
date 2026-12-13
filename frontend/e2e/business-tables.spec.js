import { readFileSync } from 'node:fs'
import { expect, test } from '@playwright/test'

const dealerOrg = { id: '236', name: '天津助飞企业咨询管理有限公司', kind: 'RESELLER' }
// 1x1 transparent PNG in base64 for stamped print preview verification.
const sampleSeal = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=='

const projectRecords = [
  { id: 'p11', number: '11', title: 'MES 产线协同', customer: '星辰制造', product: 'MES 标准版', manufacturer: '智造云', status: '待验收', due: '2026-12-20' },
  { id: 'p12', number: '12', title: '财务云迁移', customer: '海河商贸', product: 'T+Cloud', manufacturer: '畅捷通', status: '已建项', due: '2026-12-28' },
]

const ownerOrderRecords = [
  { id: 'c10', number: '10', origin: '项目采购', customer: '星辰制造', title: 'MES 产线协同', product: 'MES 标准版', manufacturer: '智造云', created: '2026-12-03', status: '已完成', amount: '449.97', cost: '390.00', receipt: '已收款', payout: '已收款' },
  { id: 'r10', number: '10', origin: '推广获客', customer: '海河商贸', title: '', product: 'T+Cloud', manufacturer: '畅捷通', created: '2026-12-10', status: '待厂商结算', amount: '152.00', commission: '15.20' },
]

const ownerOrderColumns = ['number', 'origin', 'customer', 'title', 'product', 'manufacturer', 'created', 'status', 'amount', 'cost', 'commission', 'receipt', 'payout']
const consultantOrderColumns = ['number', 'origin', 'customer', 'title', 'product', 'manufacturer', 'created', 'status', 'amount']
const projectColumns = ['number', 'title', 'customer', 'product', 'manufacturer', 'status', 'due']

async function setupBusinessTableMocks(page, { role, canStamp = false, hasSeal = true }) {
  const user = { id: '501', username: role.toLowerCase() + '_demo', member_role: role, organization: dealerOrg }
  const requests = []
  const history = []
  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'table-session', expiresAt: Date.now() + 60_000 }))
  })
  await page.route('**/api/**', async route => {
    const req = route.request()
    const url = new URL(req.url())
    const isJSON = (req.headers()['content-type'] || '').includes('application/json')
    const body = isJSON && req.postData() ? JSON.parse(req.postData()) : null
    if (url.pathname === '/api/user/profile') return route.fulfill({ json: { code: 200, message: 'success', data: user } })
    if (url.pathname === '/api/org/current') return route.fulfill({ json: { code: 200, message: 'success', data: dealerOrg } })
    if (url.pathname === '/api/tables/v1/sheets') return route.fulfill({ json: { code: 200, message: 'success', data: { items: [], nextCursor: '' } } })
    if (url.pathname === '/api/retail/v1/operations/business-tables/projects' && req.method() === 'GET') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { items: projectRecords, columns: projectColumns, next_cursor: null } } })
    }
    if (url.pathname === '/api/retail/v1/operations/business-tables/orders' && req.method() === 'GET') {
      const cols = role === 'OWNER' ? ownerOrderColumns : consultantOrderColumns
      const items = role === 'OWNER'
        ? ownerOrderRecords
        : ownerOrderRecords.map(r => Object.fromEntries(Object.entries(r).filter(([k]) => k === 'id' || cols.includes(k)).map(([k, v]) =>
            k === 'status' && v === '待厂商结算' ? [k, '厂商已确认收款'] : [k, v])))
      return route.fulfill({ json: { code: 200, message: 'success', data: { items, columns: cols, next_cursor: null } } })
    }
    if (url.pathname === '/api/retail/v1/operations/customer-print/settings' && req.method() === 'GET') {
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: {
            has_seal: hasSeal,
            can_stamp: canStamp,
            ...(hasSeal && (canStamp || role === 'OWNER') ? { seal_preview: sampleSeal } : {}),
            ...(role === 'OWNER' ? { consultant_can_stamp: false } : {}),
          },
        },
      })
    }
    if (url.pathname === '/api/retail/v1/operations/customer-print/history' && req.method() === 'GET') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { items: history } } })
    }
    if (url.pathname === '/api/retail/v1/operations/customer-print/seal' && req.method() === 'PUT') {
      requests.push({ kind: 'seal-upload', bytes: req.postDataBuffer()?.length ?? 0 })
      return route.fulfill({ json: { code: 200, message: 'success', data: { has_seal: true } } })
    }
    const xlsxMatch = url.pathname.match(/^\/api\/retail\/v1\/operations\/business-tables\/(projects|orders)\/xlsx$/)
    if (xlsxMatch && req.method() === 'POST') {
      requests.push({ kind: 'xlsx', source: xlsxMatch[1], body })
      return route.fulfill({
        status: 200,
        contentType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        body: Buffer.from('PK\x03\x04mock-xlsx'),
      })
    }
    const exportMatch = url.pathname.match(/^\/api\/retail\/v1\/operations\/business-tables\/(projects|orders)\/export$/)
    if (exportMatch && req.method() === 'POST') {
      requests.push({ kind: 'export', source: exportMatch[1], body })
      const pool = exportMatch[1] === 'projects' ? projectRecords : ownerOrderRecords
      const rows = body.ids.map(id => {
        const rec = pool.find(item => item.id === id)
        return body.columns.map(col => rec?.[col] ?? '')
      })
      return route.fulfill({ json: { code: 200, message: 'success', data: { rows } } })
    }
    const docMatch = url.pathname.match(/^\/api\/retail\/v1\/operations\/business-tables\/(projects|orders)\/documents$/)
    if (docMatch && req.method() === 'POST') {
      requests.push({ kind: 'document', source: docMatch[1], body })
      const pool = docMatch[1] === 'projects' ? projectRecords : ownerOrderRecords
      const rows = body.ids.map(id => {
        const rec = pool.find(item => item.id === id)
        return body.columns.map(col => rec?.[col] ?? '')
      })
      const ref = body.request_id
      history.unshift({
        reference: ref,
        created_at: '2026-12-13T07:30:00Z',
        username: user.username,
        stamped: body.stamp,
        selection: { source: docMatch[1], columns: body.columns, records: body.ids.map(id => ({ id, name: id })) },
      })
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: { reference: ref, organization: dealerOrg.name, created_at: '2026-12-13T07:30:00Z', columns: body.columns, rows, seal: body.stamp ? sampleSeal : '' },
        },
      })
    }
    return route.fulfill({ json: { code: 200, message: 'success', data: {} } })
  })
  return { requests }
}

test('owner filters orders, exports matching CSV, issues stamped print and sees audit record', async ({ page }) => {
  const { requests } = await setupBusinessTableMocks(page, { role: 'OWNER', canStamp: true })
  await page.goto('/tables?source=orders')

  await expect(page.getByRole('heading', { name: '订单信息' })).toBeVisible()
  await expect(page.getByRole('button', { name: '客户信息' })).toBeVisible()
  await expect(page.getByRole('button', { name: '项目信息' })).toBeVisible()
  await expect(page.getByRole('button', { name: '订单信息' })).toHaveAttribute('aria-current', 'page')
  await expect(page.getByText('已筛选 2 / 2 条')).toBeVisible()

  await page.getByRole('combobox', { name: '订单来源' }).selectOption('推广获客')
  await page.getByRole('button', { name: '筛选' }).click()
  await expect(page.getByText('已筛选 1 / 2 条')).toBeVisible()

  await page.getByRole('button', { name: '导出与打印' }).click()
  const dialog = page.getByRole('dialog', { name: '导出与打印' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByLabel('渠道成本（元）')).toBeVisible()
  await expect(dialog.getByLabel(/加盖公司公章/)).toBeChecked()
  await expect(dialog.getByAltText('公司公章')).toBeVisible()
  await dialog.getByLabel('应计佣金（元）').check()

  const downloadPromise = page.waitForEvent('download')
  await dialog.getByRole('button', { name: '导出 CSV' }).click()
  const download = await downloadPromise
  expect(download.suggestedFilename()).toBe('订单信息.csv')
  const csvText = readFileSync(await download.path(), 'utf8')
  expect(csvText).toContain('应计佣金（元）')
  expect(csvText).toContain('"海河商贸"')
  expect(csvText).toContain('"15.20"')
  expect(csvText).not.toContain('星辰制造')
  expect(requests[0]).toMatchObject({ kind: 'export', source: 'orders', body: { ids: ['r10'] } })
  expect(requests[0].body.columns).toContain('commission')

  const xlsxDownloadPromise = page.waitForEvent('download')
  await dialog.getByRole('button', { name: '导出 Excel' }).click()
  const xlsxDownload = await xlsxDownloadPromise
  expect(xlsxDownload.suggestedFilename()).toBe('订单信息.xlsx')
  expect(requests[1]).toMatchObject({ kind: 'xlsx', source: 'orders', body: { ids: ['r10'], stamp: true } })

  await dialog.getByRole('button', { name: '生成打印版' }).click()
  const issuedDialog = page.getByRole('dialog', { name: '订单信息打印版' })
  await expect(issuedDialog).toBeVisible()
  await expect(issuedDialog.getByAltText('公司公章')).toBeVisible()
  await expect(issuedDialog.getByRole('table', { name: '订单信息打印预览' })).toContainText('15.20')
  expect(requests[2]).toMatchObject({ kind: 'document', source: 'orders', body: { ids: ['r10'], stamp: true } })

  await issuedDialog.getByRole('button', { name: '关闭' }).click()
  await page.getByRole('button', { name: '公章设置' }).click()
  const sealDialog = page.getByRole('dialog', { name: '组织公章设置' })
  await expect(sealDialog).toContainText('订单信息 · 1 条')

  // Verify drag-and-drop seal image upload works inside the seal settings dialog.
  const dropzone = sealDialog.getByRole('button', { name: '拖动公章图片到此处或点击选择图片' })
  const dataTransfer = await page.evaluateHandle(b64 => {
    const dt = new DataTransfer()
    const raw = Uint8Array.from(atob(b64), c => c.charCodeAt(0))
    dt.items.add(new File([raw], 'company-seal.png', { type: 'image/png' }))
    return dt
  }, sampleSeal)
  await dropzone.dispatchEvent('dragenter', { dataTransfer })
  await dropzone.dispatchEvent('drop', { dataTransfer })
  await expect(sealDialog).toContainText('company-seal.png')
  await sealDialog.getByRole('button', { name: '保存公章' }).click()
  await expect(sealDialog).toContainText('公司公章已识别并保存')
  expect(requests.at(-1)).toMatchObject({ kind: 'seal-upload' })
  expect(requests.at(-1).bytes).toBeGreaterThan(0)
})

test('consultant cannot see finance columns or seal settings on orders', async ({ page }) => {
  await setupBusinessTableMocks(page, { role: 'CONSULTANT', canStamp: false })
  await page.goto('/tables?source=orders')

  await expect(page.getByRole('heading', { name: '订单信息' })).toBeVisible()
  await expect(page.getByRole('button', { name: '公章设置' })).toHaveCount(0)
  await page.getByRole('button', { name: '导出与打印' }).click()
  const dialog = page.getByRole('dialog', { name: '导出与打印' })
  await expect(dialog.getByLabel('渠道成本（元）')).toHaveCount(0)
  await expect(dialog.getByLabel('应计佣金（元）')).toHaveCount(0)
  await expect(dialog.getByLabel(/加盖公司公章/)).toHaveCount(0)
  await expect(dialog.getByText('当前账号可生成无章打印版。')).toBeVisible()
})

test('engineer only sees projects table and generates unstamped print', async ({ page }) => {
  const { requests } = await setupBusinessTableMocks(page, { role: 'ENGINEER', canStamp: false })
  await page.goto('/tables?source=projects')

  await expect(page.getByRole('heading', { name: '项目信息' })).toBeVisible()
  await expect(page.getByRole('button', { name: '项目信息' })).toBeVisible()
  await expect(page.getByRole('button', { name: '客户信息' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '订单信息' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '公章设置' })).toHaveCount(0)

  await page.getByLabel('查找项目').fill('星辰')
  await page.getByRole('button', { name: '筛选' }).click()
  await expect(page.getByText('已筛选 1 / 2 条')).toBeVisible()

  await page.getByRole('button', { name: '导出与打印' }).click()
  const dialog = page.getByRole('dialog', { name: '导出与打印' })
  await expect(dialog.getByText('实施工程师可生成无章打印版与无章表格。')).toBeVisible()
  await expect(dialog.getByLabel(/加盖公司公章/)).toHaveCount(0)
  await dialog.getByRole('button', { name: '生成打印版' }).click()
  const issuedDialog = page.getByRole('dialog', { name: '项目信息打印版' })
  await expect(issuedDialog).toBeVisible()
  await expect(issuedDialog.getByRole('table', { name: '项目信息打印预览' })).toContainText('MES 产线协同')
  expect(requests[0]).toMatchObject({ kind: 'document', source: 'projects', body: { ids: ['p11'], stamp: false } })
})

test('owner auto-stamps custom sheet Excel export and stamped print preview', async ({ page }) => {
  const user = { id: '501', username: 'owner_demo', member_role: 'OWNER', organization: dealerOrg }
  const sheet = {
    id: 'sheet-9', name: '销售台账', rowCount: 20, revision: 1, visibility: 'org_edit', canEdit: true, isOwner: true,
    columns: [{ label: '客户', kind: 'text' }, { label: '金额', kind: 'number' }],
  }
  const seen = []
  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'table-session', expiresAt: Date.now() + 60_000 }))
  })
  await page.route('**/api/**', async route => {
    const req = route.request()
    const url = new URL(req.url())
    if (url.pathname === '/api/user/profile') return route.fulfill({ json: { code: 200, message: 'success', data: user } })
    if (url.pathname === '/api/org/current') return route.fulfill({ json: { code: 200, message: 'success', data: dealerOrg } })
    if (url.pathname === '/api/tables/v1/sheets') return route.fulfill({ json: { code: 200, message: 'success', data: { items: [sheet], nextCursor: '' } } })
    if (url.pathname === '/api/tables/v1/sheets/sheet-9') return route.fulfill({ json: { code: 200, message: 'success', data: sheet } })
    if (url.pathname === '/api/tables/v1/sheets/sheet-9/window') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { revision: 1, cells: [{ row: 0, col: 0, input: '星辰制造' }, { row: 0, col: 1, input: '12800' }] } } })
    }
    if (url.pathname === '/api/retail/v1/operations/customer-print/settings') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { has_seal: true, can_stamp: true, consultant_can_stamp: false, seal_preview: sampleSeal } } })
    }
    if (url.pathname === '/api/tables/v1/sheets/sheet-9/xlsx') {
      seen.push({ kind: 'xlsx', stamp: url.searchParams.get('stamp') })
      return route.fulfill({ status: 200, contentType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', body: Buffer.from('PK\x03\x04sheet-xlsx') })
    }
    if (url.pathname === '/api/tables/v1/sheets/sheet-9/print' && req.method() === 'POST') {
      const body = JSON.parse(req.postData())
      seen.push({ kind: 'print', stamp: body.stamp })
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: {
            reference: body.request_id, organization: dealerOrg.name, created_at: '2026-12-13T08:00:00Z',
            columns: ['客户', '金额'], rows: [['星辰制造', '12800']], seal: body.stamp ? sampleSeal : '',
          },
        },
      })
    }
    return route.fulfill({ json: { code: 200, message: 'success', data: {} } })
  })

  await page.goto('/tables')
  await expect(page.getByRole('heading', { name: '销售台账' })).toBeVisible()
  await expect(page.getByRole('button', { name: '公章设置' })).toBeVisible()

  await page.getByRole('button', { name: '导出与打印' }).click()
  const dialog = page.locator('dialog.sheet-export-dialog')
  await expect(dialog).toBeVisible()
  await expect(dialog.getByLabel(/加盖公司公章/)).toBeChecked()
  await expect(dialog.getByAltText('公司公章预览')).toBeVisible()

  const dl = page.waitForEvent('download')
  await dialog.getByRole('button', { name: '导出 Excel' }).click()
  expect((await dl).suggestedFilename()).toBe('销售台账.xlsx')
  expect(seen[0]).toEqual({ kind: 'xlsx', stamp: '1' })

  await page.getByRole('button', { name: '导出与打印' }).click()
  await expect(dialog.getByLabel(/加盖公司公章/)).toBeChecked()
  await dialog.getByRole('button', { name: '生成打印版' }).click()
  await expect(dialog.getByRole('heading', { name: '销售台账打印版' })).toBeVisible()
  await expect(dialog.getByAltText('公司公章')).toBeVisible()
  await expect(dialog.getByRole('table', { name: '销售台账打印预览' })).toContainText('星辰制造')
  expect(seen[1]).toEqual({ kind: 'print', stamp: true })
})
