import { expect, test } from '@playwright/test'

const rolePages = {
  customer: {
    title: '企业客户工作台',
    group: '采购项目',
    view: 'projects',
    page: '我的采购项目',
    org: { id: '238', name: '测试企业客户', kind: 'CUSTOMER' },
  },
  dealer: {
    title: '代理商工作台',
    group: '客户经营',
    view: 'visits',
    page: '记拜访',
    neighbor: '商机拾遗',
    org: { id: '236', name: '天津助飞企业咨询管理有限公司', kind: 'RESELLER' },
  },
  vendor: {
    title: '软件厂商工作台',
    group: '产品管理',
    view: 'catalog',
    page: '产品目录',
    org: { id: '237', name: '畅捷通', kind: 'MANUFACTURER' },
  },
}

for (const width of [1440, 390]) {
  test(`all three formal workspaces keep the current area and full directory accessible at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 850 })
    let currentRole = 'dealer'
    await page.route('**/api/**', async route => {
      const { pathname } = new URL(route.request().url())
      const org = rolePages[currentRole].org
      const reply = data => route.fulfill({ json: { code: 200, message: 'success', data } })
      if (pathname === '/api/user/profile') return reply({ id: '1', username: 'test_' + currentRole, organization: org })
      if (pathname === '/api/org/current') return reply(org)
      if (pathname === '/api/workspace/badges') return reply({ total: 0, pages: {}, items: [] })
      if (pathname === '/api/channel/v1/projects/workspace') {
        return reply({ items: [], counts: { all: 0, mine: 0, partners: 0 }, stages: [], next_cursor: null })
      }
      if (pathname === '/api/channel/v1/opportunities/desk') {
        return reply({ items: [], partners: [], gaps: [], reverseMatches: [], tasks: [] })
      }
      return reply({ items: [], next_cursor: null })
    })

    for (const [role, target] of Object.entries(rolePages)) {
      currentRole = role
      await page.addInitScript(token => {
        sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token, expiresAt: Date.now() + 60_000 }))
      }, 'session-' + role)
      await page.goto('/login/' + role)
      await expect(page.getByRole('heading', { name: target.title, exact: true })).toBeVisible()
      await expect(page.getByText('正式工作台', { exact: true })).toBeVisible()
      if (role === 'dealer') {
        await expect(page.locator('.workspace-avatar-logo img[src="/brand/zhufei-logo.png"]')).toBeVisible()
      }
      if (role === 'vendor') {
        await expect(page.locator('.workspace-avatar-logo img[src="/brand/chanjet-logo.png"]')).toBeVisible()
      }
      const trigger = page.getByRole('button', { name: '全部功能' })
      const directory = page.getByRole('navigation', { name: '全部工作台功能' })
      await trigger.press('Enter')
      await expect(directory).toBeVisible()
      await expect(directory.getByRole('button', { name: target.page, exact: true })).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(trigger).toBeFocused()
      await expect(directory).toBeHidden()
      await trigger.click()
      await directory.getByRole('button', { name: target.page, exact: true }).click()
      await expect(page).toHaveURL(new RegExp('[?&]view=' + target.view + '(?:&|$)'))
      await expect(page.getByRole('navigation', { name: '工作台栏目' }).getByRole('link', { name: target.group, exact: true })).toBeVisible()
      if (target.neighbor) {
        const group = page.getByRole('navigation', { name: '当前栏目功能' })
        if (width === 390) {
          const picker = group.getByRole('combobox', { name: '栏目功能' })
          await expect(picker).toHaveValue(target.view)
          await picker.selectOption({ label: target.neighbor })
          await expect(page).toHaveURL(/view=opportunities$/)
        } else {
          await expect(group.getByRole('link', { name: target.neighbor })).toBeVisible()
        }
      }
      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.body.clientWidth)).toBe(0)
    }
  })
}

test('the storefront editor opens on the first visit while its settings are loading', async ({ page }) => {
  const org = rolePages.vendor.org
  const firstPaint = Promise.withResolvers()
  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'vendor-session', expiresAt: Date.now() + 60_000 }))
  })
  await page.route('**/api/**', async route => {
    const { pathname } = new URL(route.request().url())
    const reply = data => route.fulfill({ json: { code: 200, message: 'success', data } })
    if (pathname === '/api/user/profile') return reply({ id: '1', username: 'test_vendor', organization: org })
    if (pathname === '/api/org/current') return reply(org)
    if (pathname === '/api/workspace/badges') return reply({ total: 0, pages: {}, items: [] })
    if (pathname === '/api/channel/v1/projects/workspace') return reply({ items: [], counts: { all: 0, mine: 0, partners: 0 }, stages: [], next_cursor: null })
    if (pathname === '/api/retail/v1/manufacturer-storefront') {
      await firstPaint.promise
      return reply({ id: org.id, name: org.name, settings: { title: '测试商城' }, items: [], published: false })
    }
    return reply({ items: [], next_cursor: null })
  })

  await page.goto('/login/vendor')
  await expect(page.getByRole('heading', { name: '软件厂商工作台' })).toBeVisible()
  await page.route('**/src/live/ManufacturerStorefront.vue*', async route => {
    await firstPaint.promise
    await route.continue()
  })
  try {
    await page.getByRole('navigation', { name: '工作台栏目' }).getByRole('link', { name: '产品管理' }).click()
    await page.getByRole('navigation', { name: '当前栏目功能' }).getByRole('link', { name: '商城设置' }).click()
    await expect(page).toHaveURL(/view=storefront$/)
    await expect(page.getByRole('heading', { name: '商城设置', exact: true })).toBeVisible()
    await expect(page.getByText('正在读取商城设置')).toBeVisible()
  } finally {
    firstPaint.resolve()
  }
  await expect(page.getByRole('textbox', { name: '专区标题' })).toHaveValue('测试商城')
})

test('removed local demo routes (/experience/* and /demo) render not-found cleanly', async ({ page }) => {
  for (const removedPath of ['/experience/dealer', '/experience/vendor', '/experience/customer', '/experience/retail-store', '/demo']) {
    await page.goto(removedPath)
    await expect(page.getByRole('heading', { name: '页面不存在', exact: true })).toBeVisible()
  }
})

test('the live manufacturer saves allowances and resolves tickets through Go API paths', async ({ page }) => {
  const organization = { id: '237', name: '畅捷通', kind: 'MANUFACTURER' }
  const peer = { id: '236', name: '天津助飞企业咨询管理有限公司', limit_cents: '0', pending_cents: '0', paid_cents: '0' }
  const ticket = { id: '83', reseller_id: peer.id, subject: '补充授权说明', category: '授权与交付', detail: '请确认。',
    created_at: '2026-11-20T02:00:00Z', status: 'open', revision: 1, replies: [] }
  const actions = []
  const ops = '/api/retail/v1/operations'
  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'test-session', expiresAt: Date.now() + 60_000 }))
  })
  await page.route('**/api/**', async route => {
    const req = route.request()
    const endpoint = new URL(req.url()).pathname
    const method = req.method()
    if (method !== 'GET') {
      const body = req.postDataJSON()
      actions.push({ method, endpoint, body })
      if (endpoint === ops + '/allowances/236') peer.limit_cents = String(body.limit_cents)
      if (endpoint === ops + '/tickets/83/resolve') {
        ticket.status = 'resolved'
        ticket.revision += 1
      }
    }
    let data = { items: [], next_cursor: null }
    if (endpoint === '/api/user/profile') data = { id: '84', username: 'test_vendor', organization }
    if (endpoint === '/api/org/current') data = organization
    if (endpoint === '/api/workspace/badges') data = { total: 0, pages: {}, items: [] }
    if (endpoint === ops + '/partners') data.items = [peer]
    if (endpoint === ops + '/tickets') data.items = [ticket]
    await route.fulfill({ json: { code: 200, message: 'success', data } })
  })

  await page.goto('/login/vendor?view=vendor-finance')
  await page.getByRole('button', { name: '服务费额度', exact: true }).click()
  await page.getByRole('button', { name: '设置额度', exact: true }).click()
  await page.getByLabel('金额（元）').fill('123.45')
  await page.getByRole('button', { name: '保存额度' }).click()
  await expect(page.getByRole('row').filter({ hasText: peer.name })).toContainText('¥123.45')
  await page.goto('/login/vendor?view=vendor-tickets')
  const summary = page.locator('summary').filter({ hasText: ticket.subject })
  await expect(summary).toContainText(peer.name)
  await summary.click()
  await page.getByRole('button', { name: '填写处理结果' }).click()
  await page.getByLabel('处理结果').fill('授权已核对。')
  await page.getByRole('button', { name: '提交处理结果' }).click()
  await expect(summary).toContainText('待代理商确认')
  expect(actions).toEqual([
    { method: 'PUT', endpoint: ops + '/allowances/236', body: { limit_cents: 12345 } },
    { method: 'POST', endpoint: ops + '/tickets/83/resolve', body: { reply: '授权已核对。', revision: 1 } },
  ])
})

test('a customer checkout deep link resolves inside its section without becoming a general menu entry', async ({ page }) => {
  const code = 'a'.repeat(32)
  const organization = { id: '238', name: '测试企业客户', kind: 'CUSTOMER' }
  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'cust-session', expiresAt: Date.now() + 60_000 }))
  })
  await page.route('**/api/**', async route => {
    const endpoint = new URL(route.request().url()).pathname
    const data = endpoint === '/api/user/profile' ? { id: '72', username: 'test_customer', organization }
      : endpoint === '/api/org/current' ? organization
        : endpoint === '/api/workspace/badges' ? { total: 0, pages: {}, items: [] }
          : {
              items: [{ product_id: '51', manufacturer: '畅捷通', name: '示例软件', version: '2026', unit_cents: 12000 }],
              next_cursor: null,
            }
    await route.fulfill({ json: { code: 200, message: 'success', data } })
  })
  await page.goto('/login/customer?view=checkout&product=51&code=' + code)
  await expect(page.getByRole('heading', { name: '确认厂商订单' })).toBeVisible()
  await expect(page.getByLabel('订购产品')).toHaveValue('51')
  await page.getByRole('button', { name: '全部功能' }).click()
  const directory = page.getByRole('navigation', { name: '全部工作台功能' })
  await expect(directory.getByRole('button', { name: '确认厂商订单' })).toHaveCount(0)
  await directory.getByRole('button', { name: '厂商订购订单' }).click()
  await expect(page).toHaveURL(/view=retail-orders$/)
})
