import { expect, test } from '@playwright/test'

const dealerOrg = { id: '236', name: '天津助飞企业咨询管理有限公司', kind: 'RESELLER' }

test('dealer records visit with date and customer in one step and matches team partner in Opportunities', async ({ page }) => {
  const user = { id: '501', username: 'owner_demo', member_role: 'OWNER', organization: dealerOrg }
  const visits = []
  const partners = [
    {
      id: '11',
      name: '津云接口科技有限公司',
      owner: '王经理',
      category: 'integration',
      source: 'erp',
      target: '',
      evidence: '擅长开发各类 ID 接口和 API 对接，有两家制造厂案例',
    },
  ]
  let savedPayload = null

  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'dealer-visits-tok', expiresAt: Date.now() + 60_000 }))
  })

  await page.route('**/api/**', async route => {
    const req = route.request()
    const url = new URL(req.url())
    const body = req.postData() ? JSON.parse(req.postData()) : null

    if (url.pathname === '/api/user/profile') return route.fulfill({ json: { code: 200, message: 'success', data: user } })
    if (url.pathname === '/api/org/current') return route.fulfill({ json: { code: 200, message: 'success', data: dealerOrg } })
    if (url.pathname === '/api/workspace/badges') return route.fulfill({ json: { code: 200, message: 'success', data: { total: 0, pages: {}, items: [] } } })
    if (url.pathname === '/api/channel/v1/projects') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { items: [{ id: '45', title: 'ERP 升级项目', customerName: '丹丹' }], next_cursor: null } } })
    }
    if (url.pathname === '/api/retail/v1/operations/customers') {
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: { items: [{ id: 'o5', name: '丹丹', linked: true, prospect: false }], next_cursor: '' },
        },
      })
    }
    if (url.pathname === '/api/channel/v1/visits' && req.method() === 'GET') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { items: visits } } })
    }
    if (url.pathname === '/api/channel/v1/visits' && req.method() === 'POST') {
      savedPayload = body.payload
      const created = {
        id: '71',
        revision: 1,
        updatedAt: '2026-12-14T06:30:00Z',
        confirmed: false,
        opportunityId: '',
        ...body.payload,
      }
      visits.unshift(created)
      return route.fulfill({ status: 201, json: { code: 201, message: 'success', data: created } })
    }
    if (url.pathname === '/api/channel/v1/opportunities/desk') {
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: { items: [], partners, gaps: [], reverseMatches: [], tasks: [] },
        },
      })
    }
    if (url.pathname === '/api/channel/v1/opportunities/partners' && req.method() === 'POST') {
      const added = { id: '12', ...body.payload }
      partners.unshift(added)
      return route.fulfill({ status: 201, json: { code: 201, message: 'success', data: added } })
    }
    if (url.pathname === '/api/ai/insights/visit-opportunity-matches') {
      const analyzed = visits.map(v => ({
        visit_id: v.id,
        visited_at: v.visitedAt,
        customer_key: v.customerKey,
        customer_name: v.customerName,
        project_id: v.projectId,
        project_title: v.projectId ? 'ERP 升级项目' : '',
        text: v.text,
        additional: v.additional,
        matches: v.text.includes('ID')
          ? [{ partner_id: '11', name: '津云接口科技有限公司', owner: '王经理', evidence: partners[0].evidence, matched_terms: ['ID', '接口'], score: 10 }]
          : [],
      }))
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: { visits: analyzed, total_visits: analyzed.length, matched_count: analyzed.filter(v => v.matches.length).length, partner_count: partners.length },
        },
      })
    }
    return route.fulfill({ json: { code: 200, message: 'success', data: {} } })
  })

  await page.goto('/login/dealer?view=visits')
  await page.getByLabel('拜访日期与时间').fill('2026-12-14T15:00')
  await page.getByLabel('关联客户（可选）').selectOption('o5')
  await page.getByLabel('拜访记录').fill('丹丹当场说需要开发一个 ID 接口对接老系统，咱们标准软件没有。')
  await page.getByRole('button', { name: '保存拜访记录' }).click()

  expect(savedPayload?.visitedAt).toBe('2026-12-14 15:00')
  expect(savedPayload?.customerKey).toBe('o5')
  expect(savedPayload?.customerName).toBe('丹丹')
  await expect(page.getByText('拜访记录已保存')).toBeVisible()
  await expect(page.getByText('可找：津云接口科技有限公司（ID/接口）')).toBeVisible()

  await page.getByRole('button', { name: '前往商机拾遗分析 →' }).click()
  await expect(page).toHaveURL(/view=opportunities/)
  await expect(page.getByText('津云接口科技有限公司')).toBeVisible()
  await expect(page.getByText('2026-12-14 15:00')).toBeVisible()

  await page.getByLabel('按需求或客户搜索拜访与伙伴').fill('ID')
  await expect(page.getByText('手头能做「ID」的团队伙伴（1 家）')).toBeVisible()

  await page.getByRole('button', { name: '录入团队伙伴' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('合作公司 / 团队名称').fill('星海插件开发工作室')
  await dialog.getByLabel('团队内谁能引荐').fill('李经理')
  await dialog.getByLabel('承接类型').selectOption('plugin')
  await dialog.getByLabel(/详细能力说明/).fill('擅长定制各类 IDE 插件与条码报工工具')
  await dialog.getByRole('button', { name: '保存伙伴能力' }).click()

  await expect(page.getByText('星海插件开发工作室')).toBeVisible()
})
