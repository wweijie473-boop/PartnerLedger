import { expect, test } from '@playwright/test'

const dealerOrg = { id: '236', name: '天津助飞企业咨询管理有限公司', kind: 'RESELLER' }
const vendorOrg = { id: '237', name: '畅捷通', kind: 'MANUFACTURER' }

test('table studio AI copilot generates formula summary and selection matrix sheet ready for stamped export', async ({ page }) => {
  const user = { id: '501', username: 'owner_demo', member_role: 'OWNER', organization: dealerOrg }
  const createdSheets = []
  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'ai-table-session', expiresAt: Date.now() + 60_000 }))
  })
  await page.route('**/api/**', async route => {
    const req = route.request()
    const url = new URL(req.url())
    const isJSON = (req.headers()['content-type'] || '').includes('application/json')
    const body = isJSON && req.postData() ? JSON.parse(req.postData()) : null
    if (url.pathname === '/api/user/profile') return route.fulfill({ json: { code: 200, message: 'success', data: user } })
    if (url.pathname === '/api/org/current') return route.fulfill({ json: { code: 200, message: 'success', data: dealerOrg } })
    if (url.pathname === '/api/tables/v1/sheets' && req.method() === 'GET') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { items: createdSheets, nextCursor: '' } } })
    }
    if (url.pathname === '/api/ai/tables/assist' && req.method() === 'POST') {
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: {
            name: '按厂商经营对账汇总-2026-12-14',
            description: '按厂商汇总订单与净收益公式',
            summary: '已按 1 家软件厂商聚合 2 笔订单，并自动植入 SUM / 净收益公式。',
            columns: [
              { label: '软件厂商', kind: 'text' },
              { label: '订单笔数', kind: 'number' },
              { label: '订单总额（元）', kind: 'number' },
              { label: '渠道成本（元）', kind: 'number' },
              { label: '应计佣金（元）', kind: 'number' },
              { label: '预估净收益（元）', kind: 'auto' },
            ],
            records: [
              ['畅捷通', '2', '1200.00', '700.00', '20.00', '=C1-D1+E1'],
              ['合计', '=SUM(B1:B1)', '=SUM(C1:C1)', '=SUM(D1:D1)', '=SUM(E1:E1)', '=SUM(F1:F1)'],
            ],
          },
        },
      })
    }
    if (url.pathname === '/api/ai/parse-requirement' && req.method() === 'POST') {
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: {
            enterprise_type: '制造业', employee_count: 120,
            required_modules: ['财务', '库存'], deployment_mode: '云部署', license_count: 40,
            missing_fields: [], follow_up_questions: [],
          },
        },
      })
    }
    if (url.pathname === '/api/ai/match-products' && req.method() === 'POST') {
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: {
            items: [{
              product: { id: '31', name: 'T+Cloud', version: '2026' },
              category: 'ERP 业财一体', status: 'matched',
              checks: [
                { field: 'module', value: '财务', status: 'met', detail: '目录包含' },
                { field: 'module', value: '库存', status: 'met', detail: '目录包含' },
                { field: 'deployment', value: '云部署', status: 'met', detail: '支持云部署' },
                { field: 'license', value: '40', status: 'met', detail: '在授权范围内' },
              ],
              sources: [{ title: 'T+Cloud 产品白皮书', reference: '第 8 页' }],
            }],
          },
        },
      })
    }
    if (url.pathname === '/api/tables/v1/sheets/import' && req.method() === 'POST') {
      const sheet = {
        id: 'sheet-ai-1', name: body.name, rowCount: body.rowCount, revision: 1,
        visibility: body.visibility, canEdit: true, isOwner: true, columns: body.columns,
      }
      createdSheets.unshift(sheet)
      return route.fulfill({ status: 201, json: { code: 201, message: 'success', data: sheet } })
    }
    if (url.pathname === '/api/tables/v1/sheets/sheet-ai-1') {
      return route.fulfill({ json: { code: 200, message: 'success', data: createdSheets[0] } })
    }
    if (url.pathname === '/api/tables/v1/sheets/sheet-ai-1/window') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { revision: 1, cells: [] } } })
    }
    return route.fulfill({ json: { code: 200, message: 'success', data: {} } })
  })

  await page.goto('/tables')
  await page.getByRole('button', { name: 'AI 表格助手' }).click()
  const copilot = page.getByRole('dialog', { name: 'AI 表格副驾驶' })
  await expect(copilot).toBeVisible()

  await copilot.getByRole('button', { name: /按厂商经营对账汇总/ }).click()
  await expect(copilot).toContainText('=C1-D1+E1')
  await expect(copilot).toContainText('=SUM(C1:C1)')

  await copilot.getByRole('tab', { name: '需求文档 → 选型偏离应答表' }).click()
  await copilot.locator('textarea').fill('120人制造企业需要财务和库存模块，云部署，40个授权席位')
  await copilot.getByRole('button', { name: '解析并生成选型应答表' }).click()
  await expect(copilot).toContainText('T+Cloud 2026')
  await expect(copilot).toContainText('✓ 满足（目录包含）')

  await copilot.getByRole('button', { name: /创建并打开表格/ }).click()
  await expect(page.getByRole('heading', { name: /软件选型比选与偏离应答表-/ })).toBeVisible()
})

test('project detail supports redacted cross-role translation and owner quote margin advisor', async ({ page }) => {
  const user = { id: '501', username: 'owner_demo', member_role: 'OWNER', organization: dealerOrg }
  const project = {
    id: '45', title: '星辰制造 ERP 升级', customerName: '星辰制造',
    requirement: '客户王总手机 13812345678，客户预算 18 万，需要云部署 ERP 对接 MES 车间排程。',
    stage: 'channel_quoted', stageLabel: '已获渠道报价', revision: 3, isTodo: true, nextStep: '编制对客报价',
    actions: ['salesQuote'],
    channelQuotes: [{ id: '91', version: 1, total: '100000.00', validUntil: '2026-12-31', deliveryDays: 15, status: 'active', lines: [{ label: 'ERP 授权', quantity: 1, unitPrice: '100000.00' }] }],
    salesQuotes: [], timeline: [],
  }
  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'proj-ai-session', expiresAt: Date.now() + 60_000 }))
  })
  await page.route('**/api/**', async route => {
    const req = route.request()
    const url = new URL(req.url())
    if (url.pathname === '/api/user/profile') return route.fulfill({ json: { code: 200, message: 'success', data: user } })
    if (url.pathname === '/api/org/current') return route.fulfill({ json: { code: 200, message: 'success', data: dealerOrg } })
    if (url.pathname === '/api/workspace/badges') return route.fulfill({ json: { code: 200, message: 'success', data: { total: 0, pages: {}, items: [] } } })
    if (url.pathname === '/api/products') return route.fulfill({ json: { code: 200, message: 'success', data: [] } })
    if (url.pathname === '/api/channel/v1/projects/workspace') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { counts: { all: 1, mine: 1, partners: 0 }, items: [project], next_cursor: null } } })
    }
    if (url.pathname === '/api/channel/v1/projects/45') {
      return route.fulfill({ json: { code: 200, message: 'success', data: project } })
    }
    if (url.pathname === '/api/channel/v1/projects/45/opportunities') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { items: [], partners: [] } } })
    }
    if (url.pathname === '/api/ai/translate-role-doc' && req.method() === 'POST') {
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: {
            mode: 'customer_to_vendor',
            title: '标准渠道技术询价摘要',
            content: '【项目】星辰制造 ERP 升级\n- 客户需要云部署 ERP 对接 MES 车间排程（已脱敏联系方式与商业价格）',
            redacted_items: ['客户手机号', '客户预算/对客价敏感信息'],
            used_model: false,
          },
        },
      })
    }
    if (url.pathname === '/api/ai/insights/quote-advisor/45') {
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: {
            project_id: '45', project_title: project.title, channel_cost_yuan: '100000.00',
            basis: 'org_history', history_samples: 4, margin_min_pct: 15, margin_median_pct: 20, margin_max_pct: 28,
            safety_floor_pct: 12,
            warnings: ['客户需求提及跨系统对接或二次开发，请确认对客报价单已单独列出接口费用。'],
            tiers: [
              { key: 'conservative', label: '稳健抢单档', markup_percent: 18, sales_yuan: '118000.00', profit_yuan: '18000.00', margin_percent: 15.3, pitch: '快速锁定首单' },
              { key: 'balanced', label: '均衡推荐档', markup_percent: 25, sales_yuan: '125000.00', profit_yuan: '25000.00', margin_percent: 20, pitch: '贴合历史中位毛利' },
              { key: 'premium', label: '全包增值档', markup_percent: 35, sales_yuan: '135000.00', profit_yuan: '35000.00', margin_percent: 25.9, pitch: '含实施与培训缓冲' },
            ],
          },
        },
      })
    }
    return route.fulfill({ json: { code: 200, message: 'success', data: {} } })
  })

  await page.goto('/login/dealer?view=projects&project=45')
  await expect(page.getByRole('button', { name: 'AI 脱敏转译' })).toBeVisible()
  await page.getByRole('button', { name: 'AI 脱敏转译' }).click()
  const dialog = page.getByRole('dialog', { name: 'AI 项目协作参谋' })
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: '一键脱敏转译' }).click()
  await expect(dialog).toContainText('已自动脱敏：客户手机号')
  await expect(dialog).toContainText('标准渠道技术询价摘要')

  await dialog.getByRole('tab', { name: /AI 报价毛利参谋/ }).click()
  await expect(dialog).toContainText('¥100000.00')
  await expect(dialog).toContainText('均衡推荐档')
  await expect(dialog).toContainText('¥125000.00')
  await expect(dialog).toContainText('请确认对客报价单已单独列出接口费用')
})

test('vendor AI workspace runs knowledge health audit and surfaces inquiry gaps', async ({ page }) => {
  const user = { id: '601', username: 'vendor_demo', member_role: 'OWNER', organization: vendorOrg }
  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'vendor-ai-session', expiresAt: Date.now() + 60_000 }))
  })
  await page.route('**/api/**', async route => {
    const url = new URL(route.request().url())
    if (url.pathname === '/api/user/profile') return route.fulfill({ json: { code: 200, message: 'success', data: user } })
    if (url.pathname === '/api/org/current') return route.fulfill({ json: { code: 200, message: 'success', data: vendorOrg } })
    if (url.pathname === '/api/workspace/badges') return route.fulfill({ json: { code: 200, message: 'success', data: { total: 0, pages: {}, items: [] } } })
    if (url.pathname === '/api/ai/insights/vendor-knowledge-health') {
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: {
            overall_score: 70, total_products: 2, published_products: 2, complete_products: 1,
            summary: '本厂共 2 款产品（完整度均分 70/100），识别出 1 项高频渠道询价知识库缺口。',
            products: [{ product_id: '31', name: 'T+Cloud', version: '2026', published: true, score: 70, missing_fields: ['授权席位上下限', '可引用资料出处'], draft_prompt: '补全 T+Cloud 知识库' }],
            top_gaps: [{ topic: 'MES', inquiry_count: 3, suggestion: '近期有 3 个渠道询价提及 MES，建议补充对接说明。', draft_prompt: '补充 MES 对接知识库' }],
          },
        },
      })
    }
    return route.fulfill({ json: { code: 200, message: 'success', data: { items: [] } } })
  })

  await page.goto('/login/vendor?view=ai-assistant')
  await page.getByRole('button', { name: '知识库缺口体检' }).click()
  await expect(page.getByText(/产品知识库体检 · 均分 70\/100/)).toBeVisible()
  await expect(page.getByText(/高频询价缺口 · MES/)).toBeVisible()
  await expect(page.getByText(/缺少：授权席位上下限、可引用资料出处/)).toBeVisible()
})

test('dealer AI workspace scans dormant opportunities and surfaces matched partner clues', async ({ page }) => {
  const user = { id: '501', username: 'owner_demo', member_role: 'OWNER', organization: dealerOrg }
  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'dormant-ai-session', expiresAt: Date.now() + 60_000 }))
  })
  await page.route('**/api/**', async route => {
    const url = new URL(route.request().url())
    if (url.pathname === '/api/user/profile') return route.fulfill({ json: { code: 200, message: 'success', data: user } })
    if (url.pathname === '/api/org/current') return route.fulfill({ json: { code: 200, message: 'success', data: dealerOrg } })
    if (url.pathname === '/api/workspace/badges') return route.fulfill({ json: { code: 200, message: 'success', data: { total: 0, pages: {}, items: [] } } })
    if (url.pathname === '/api/channel/v1/projects/workspace') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { counts: { all: 0, mine: 0, partners: 0 }, items: [], next_cursor: null } } })
    }
    if (url.pathname === '/api/ai/insights/dormant-opportunities') {
      return route.fulfill({
        json: {
          code: 200, message: 'success',
          data: {
            scanned_at: '2026-12-14T10:55:00+08:00',
            summary: '共扫描发现 1 条高价值线索：跨系统对接 1 条、增购扩容 0 条、续费预警 0 条。',
            counts: { integration_upsell: 1, expansion_upsell: 0, renewal_risk: 0 },
            items: [{
              id: 'proj-45-mes', signal_kind: 'integration_upsell', signal_label: '跨系统对接商机', priority: 'high',
              customer: '星辰制造', source_type: 'project', source_label: '协作项目 #45', project_id: '45',
              excerpt: '需要云部署 ERP 对接 MES 车间排程', target_system: 'MES',
              matched_partners: [{ id: '8', name: '智联制造集成伙伴', owner: '李工', category: '系统对接服务', evidence: '已落地两家制造厂 ERP-MES 对接' }],
              recommended_action: '可联系团队内部引荐人「李工」对接伙伴「智联制造集成伙伴」。',
              draft_prompt: '记拜访：针对星辰制造的 MES 对接需求沉淀团队商机',
            }],
          },
        },
      })
    }
    return route.fulfill({ json: { code: 200, message: 'success', data: { items: [] } } })
  })

  await page.goto('/login/dealer?view=requirement')
  await page.getByRole('button', { name: '扫描沉睡商机' }).click()
  await expect(page.getByText(/共扫描发现 1 条高价值线索/)).toBeVisible()
  await expect(page.getByText(/跨系统对接商机.*星辰制造/)).toBeVisible()
  await expect(page.getByText(/智联制造集成伙伴/)).toBeVisible()
})
