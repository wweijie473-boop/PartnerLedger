import { expect, test } from '@playwright/test'

const dealerOrg = { id: '236', name: '天津助飞企业咨询管理有限公司', kind: 'RESELLER' }
const customerOrg = { id: '308', name: '星辰精密制造有限公司', kind: 'CUSTOMER' }

function sse(frames) {
  return frames.map(({ event, data }) => `event: ${event}\ndata: ${JSON.stringify(data)}\n\n`).join('')
}

test('dealer floating AI copilot reads page context, edits customer directly, and auto-refreshes the active page', async ({ page }) => {
  const user = { id: '501', username: 'owner_demo', member_role: 'OWNER', organization: dealerOrg }
  let customerLoadCount = 0
  let contactValue = '李经理'
  let capturedPageContext = null

  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'dealer-copilot-tok', expiresAt: Date.now() + 60_000 }))
  })

  await page.route('**/api/**', async route => {
    const req = route.request()
    const url = new URL(req.url())
    if (url.pathname === '/api/user/profile') return route.fulfill({ json: { code: 200, message: 'success', data: user } })
    if (url.pathname === '/api/org/current') return route.fulfill({ json: { code: 200, message: 'success', data: dealerOrg } })
    if (url.pathname === '/api/workspace/badges') return route.fulfill({ json: { code: 200, message: 'success', data: { total: 0, pages: {}, items: [] } } })
    if (url.pathname === '/api/retail/v1/operations/customers') {
      customerLoadCount += 1
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: {
            items: [{
              id: 'o-308', name: '海川精密机械', linked: true, prospect: false,
              contact: contactValue, note: '年底计划扩充 10 席', orders: 1,
            }],
            next_cursor: '',
          },
        },
      })
    }
    if (url.pathname === '/api/ai/workspace/stream' && req.method() === 'POST') {
      const payload = JSON.parse(req.postData() || '{}')
      capturedPageContext = payload.page_context
      contactValue = '陈志远 13800138000'
      return route.fulfill({
        status: 200,
        headers: { 'Content-Type': 'text/event-stream; charset=utf-8' },
        body: sse([
          { event: 'status', data: { label: '正在直接更新客户档案并同步刷新页面' } },
          { event: 'action', data: { type: 'refresh', entity: 'customers', path: '/login/dealer?view=customers', summary: '已实时更新客户「海川精密机械」档案' } },
          { event: 'delta', data: { text: '已直接将 **海川精密机械** 的联系人修改为 `陈志远 13800138000`，可在 [客户档案管理](/login/dealer?view=customers) 核对。' } },
          { event: 'done', data: { links: ['customers'], model: 'test-copilot' } },
        ]),
      })
    }
    return route.fulfill({ json: { code: 200, message: 'success', data: { items: [] } } })
  })

  await page.goto('/login/dealer?view=customers')
  await expect(page.getByText('李经理')).toBeVisible()
  expect(customerLoadCount).toBeGreaterThanOrEqual(1)

  await page.getByTestId('global-ai-fab').click()
  const drawer = page.getByTestId('global-ai-drawer')
  await expect(drawer).toBeVisible()
  await expect(drawer.getByTestId('global-ai-context-bar')).toContainText('/login/dealer?view=customers')

  await drawer.locator('textarea').fill('帮我把海川精密的联系人改成陈志远 13800138000')
  await drawer.getByRole('button', { name: '发送' }).click()

  await expect(drawer.getByTestId('ai-refresh-card')).toContainText('已实时更新客户「海川精密机械」档案')
  expect(capturedPageContext?.view).toBe('customers')
  // Background page auto-refreshed without manual reload!
  await expect(page.getByText('陈志远 13800138000').first()).toBeVisible()
})

test('customer floating AI copilot prepares one-click purchase card and jumps to payment page after confirmation', async ({ page }) => {
  const user = { id: '601', username: 'client_demo', member_role: 'OWNER', organization: customerOrg }
  let createdOrderPayload = null

  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'cust-copilot-tok', expiresAt: Date.now() + 60_000 }))
  })

  await page.route('**/api/**', async route => {
    const req = route.request()
    const url = new URL(req.url())
    if (url.pathname === '/api/user/profile') return route.fulfill({ json: { code: 200, message: 'success', data: user } })
    if (url.pathname === '/api/org/current') return route.fulfill({ json: { code: 200, message: 'success', data: customerOrg } })
    if (url.pathname === '/api/workspace/badges') return route.fulfill({ json: { code: 200, message: 'success', data: { total: 0, pages: {}, items: [] } } })
    if (url.pathname === '/api/channel/v1/projects') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { items: [], counts: { all: 0, mine: 0, waiting: 0 } } } })
    }
    if (url.pathname === '/api/retail/v1/orders' && req.method() === 'POST') {
      createdOrderPayload = JSON.parse(req.postData() || '{}')
      return route.fulfill({
        status: 201,
        json: {
          code: 201, message: 'success',
          data: {
            id: '901', product_id: createdOrderPayload.product_id, product_name: 'T+Cloud 标准版',
            product_version: '2026', quantity: createdOrderPayload.quantity, unit_cents: 398000, status: 'payment',
          },
        },
      })
    }
    if (url.pathname === '/api/retail/v1/orders' && req.method() === 'GET') {
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: {
            items: [{
              id: '901', product_id: '31', product_name: 'T+Cloud 标准版', product_version: '2026',
              manufacturer: '畅捷通', quantity: 3, unit_cents: 398000, annual: true, status: 'payment',
            }],
            next_cursor: '',
          },
        },
      })
    }
    if (url.pathname === '/api/ai/workspace/stream' && req.method() === 'POST') {
      return route.fulfill({
        status: 200,
        headers: { 'Content-Type': 'text/event-stream; charset=utf-8' },
        body: sse([
          {
            event: 'action',
            data: {
              type: 'quick_purchase',
              mode: 'customer_direct',
              product_id: '31',
              product_name: 'T+Cloud 标准版',
              product_version: '2026',
              manufacturer: '畅捷通',
              unit_cents: 398000,
              unit_yuan: '3980.00',
              annual: true,
              quantity: 2,
              total_yuan: '7960.00',
              reseller_id: '236',
              reseller_name: '天津助飞企业咨询管理有限公司',
            },
          },
          { event: 'delta', data: { text: '已为你备好 **T+Cloud 标准版 2026** 一键下单卡，核对数量点击确认即可直接前往付款。' } },
          { event: 'done', data: { links: ['retail-orders'], model: 'test-copilot' } },
        ]),
      })
    }
    return route.fulfill({ json: { code: 200, message: 'success', data: { items: [] } } })
  })

  await page.goto('/login/customer?view=overview')
  await page.getByTestId('global-ai-fab').click()
  const drawer = page.getByTestId('global-ai-drawer')

  await drawer.locator('textarea').fill('帮我买 2 套 T+Cloud 标准版')
  await drawer.getByRole('button', { name: '发送' }).click()

  const purchaseCard = drawer.getByTestId('ai-purchase-card')
  await expect(purchaseCard).toBeVisible()
  await expect(purchaseCard).toContainText('天津助飞企业咨询管理有限公司')
  await expect(purchaseCard).toContainText('¥7960.00')

  await purchaseCard.getByLabel('订购套数').fill('3')
  await expect(purchaseCard).toContainText('¥11940.00')

  await purchaseCard.getByRole('button', { name: '确认下单并前往付款' }).click()
  await expect(purchaseCard).toContainText('订单 #901 已生成')

  expect(createdOrderPayload?.product_id).toBe('31')
  expect(createdOrderPayload?.reseller_id).toBe('236')
  expect(createdOrderPayload?.quantity).toBe(3)
  expect(createdOrderPayload?.expected_unit_cents).toBe(398000)
  expect(createdOrderPayload?.expected_annual).toBe(true)
  expect(createdOrderPayload?.request_id).toBeTruthy()
  await expect(page).toHaveURL(/\/login\/customer\?view=retail-orders&order_id=901/)
})

test('full-screen AI workspace renders clickable internal website links and UI walkthrough guide card', async ({ page }) => {
  const user = { id: '501', username: 'owner_demo', member_role: 'OWNER', organization: dealerOrg }

  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'dealer-ws-tok', expiresAt: Date.now() + 60_000 }))
  })

  await page.route('**/api/**', async route => {
    const req = route.request()
    const url = new URL(req.url())
    if (url.pathname === '/api/user/profile') return route.fulfill({ json: { code: 200, message: 'success', data: user } })
    if (url.pathname === '/api/org/current') return route.fulfill({ json: { code: 200, message: 'success', data: dealerOrg } })
    if (url.pathname === '/api/workspace/badges') return route.fulfill({ json: { code: 200, message: 'success', data: { total: 0, pages: {}, items: [] } } })
    if (url.pathname === '/api/channel/v1/projects') return route.fulfill({ json: { code: 200, message: 'success', data: { items: [], counts: { all: 0, mine: 0, waiting: 0 } } } })
    if (url.pathname === '/api/retail/v1/operations/customers') return route.fulfill({ json: { code: 200, message: 'success', data: { items: [], next_cursor: '' } } })
    if (url.pathname === '/api/ai/workspace/stream' && req.method() === 'POST') {
      return route.fulfill({
        status: 200,
        headers: { 'Content-Type': 'text/event-stream; charset=utf-8' },
        body: sse([
          {
            event: 'action',
            data: {
              type: 'navigate',
              key: 'tables',
              path: '/tables',
              label: '表格工作台（含 AI 表格助手与公章导出）',
              summary: '支持 AI 生成选型偏离表、拖放上传公章并导出带章 Excel。',
              guide_steps: ['点击左侧业务表格或 AI 表格助手', '点右上角公章设置上传红章', '点导出与打印自动落款带章 Excel'],
              auto_open: false,
            },
          },
          { event: 'delta', data: { text: '你可以直接打开 [表格工作台](/tables) 进行盖章导出，或点击 [客户档案管理](/login/dealer?view=customers) 维护客户资料。' } },
          { event: 'done', data: { links: [], model: 'test-ws' } },
        ]),
      })
    }
    return route.fulfill({ json: { code: 200, message: 'success', data: {} } })
  })

  await page.goto('/login/dealer?view=requirement')
  // Full-screen AI workspace should not duplicate the floating FAB
  await expect(page.getByTestId('global-ai-fab')).toHaveCount(0)

  await page.getByLabel('给渠道业务助手发消息').fill('能不能把具体网页链接调出来然后结合界面跟我讲怎么用')
  await page.locator('.ai-send-btn').click()

  const navCard = page.getByTestId('ai-nav-card')
  await expect(navCard).toBeVisible()
  await expect(navCard).toContainText('/tables')
  await expect(navCard).toContainText('点右上角公章设置上传红章')

  await expect(page.locator('a.ai-md-link[href="/tables"]')).toBeVisible()
  await page.locator('a.ai-md-link[href="/login/dealer?view=customers"]').click()
  await expect(page).toHaveURL(/\/login\/dealer\?view=customers/)
  await expect(page.getByTestId('global-ai-fab')).toBeVisible()
})
