import { expect, test } from '@playwright/test'

const dealerOrg = { id: '236', name: '天津助飞企业咨询管理有限公司', kind: 'RESELLER' }
const vendorOrg = { id: '237', name: '畅捷通', kind: 'MANUFACTURER' }

test('打包弹窗一次审批自动执行建项与询价，代理商显示天津助飞名称与 Logo，厂商显示畅捷通', async ({ page, context }) => {
  const projects = []
  const drafts = new Map()

  await context.route('**/api/**', async route => {
    const req = route.request()
    const { pathname, searchParams } = new URL(req.url())
    const method = req.method()
    const token = req.headers().authorization?.replace('Bearer ', '')
    const isVendor = token === 'vendor-session'
    const org = isVendor ? vendorOrg : dealerOrg
    const reply = (data, status = 200, message = 'success') => route.fulfill({ status, json: { code: status, message, data } })

    if (pathname === '/api/user/profile') {
      return reply({ id: isVendor ? '2' : '1', username: isVendor ? 'test_vendor' : 'test_dealer', organization: org })
    }
    if (pathname === '/api/org/current') return reply(org)
    if (pathname === '/api/workspace/badges') return reply({ total: 0, pages: {}, items: [] })
    if (pathname === '/api/channel/v1/organization-links') {
      return reply({ items: [{ id: '239', name: '海川精密机械制造有限公司' }] })
    }
    if (pathname === '/api/ai/workspace/stream') {
      return route.fulfill({ status: 404, json: { code: 404, message: 'not_found', data: null } })
    }
    if (pathname === '/api/ai/workspace/route') {
      const text = req.postDataJSON().text
      if (text.includes('发送给厂商')) return reply({ intent: 'submit_inquiry', use_project_requirement: true })
      if (text.includes('项目进展')) return reply({ intent: 'project_status', use_project_requirement: true })
      return reply({ intent: 'prepare_inquiry', use_project_requirement: false })
    }
    if (pathname === '/api/ai/parse-requirement') {
      return reply({
        enterprise_type: '制造业',
        employee_count: 120,
        required_modules: ['财务', '库存'],
        deployment_mode: '云部署',
        license_count: null,
        follow_up_questions: ['需要为多少位用户开通软件授权？'],
      })
    }
    if (pathname === '/api/ai/match-products') {
      return reply({
        items: [{
          product: { id: '34', name: '云序 ERP 专业版', version: 'v5.2', published: true, manufacturerName: '畅捷通' },
          status: 'needs_confirmation',
          checks: [{ value: '财务', status: 'met', detail: '支持财务核算' }],
          sources: [{ title: '云序 ERP 专业版', reference: '产品手册', excerpt: '采购、库存、财务 · 云部署' }],
        }],
      })
    }
    if (pathname === '/api/products/34') {
      return reply({ id: '34', name: '云序 ERP 专业版', version: 'v5.2', published: true, manufacturerName: '畅捷通' })
    }
    if (pathname === '/api/channel/v1/projects/workspace') {
      const visible = projects.filter(p => !isVendor || p.stage !== 'requested')
      const limit = Number(searchParams.get('limit')) || 20
      return reply({
        items: visible.slice(0, limit),
        counts: { all: visible.length, mine: visible.filter(p => p.isTodo).length, partners: 0 },
        stages: [],
        next_cursor: null,
      })
    }
    if (pathname === '/api/channel/v1/projects' && method === 'GET') {
      const visible = projects.filter(p => !isVendor || p.stage !== 'requested')
      return reply({ items: visible, next_cursor: null })
    }
    if (pathname === '/api/channel/v1/projects' && method === 'POST') {
      const body = req.postDataJSON()
      const created = {
        id: '101',
        title: body.title,
        requirement: body.requirement,
        customerName: '海川精密机械制造有限公司',
        revision: 1,
        stage: 'requested',
        stageLabel: '待整理需求',
        isTodo: true,
        nextStep: '提交厂商询价',
        actions: ['submitInquiry'],
        timeline: [],
      }
      projects.push(created)
      return reply(created, 201)
    }
    if (pathname === '/api/channel/v1/projects/101/inquiry-draft') {
      if (method === 'GET') {
        return drafts.has('101') ? reply(drafts.get('101')) : reply(null, 404, 'not_found')
      }
      const body = req.postDataJSON()
      const saved = {
        projectId: '101',
        projectRevision: body.revision,
        productId: body.productId,
        summary: `员工人数：${body.requirement.employee_count}；授权席位：${body.requirement.license_count}`,
      }
      drafts.set('101', saved)
      return reply(saved, 201)
    }
    if (pathname === '/api/channel/v1/projects/101/actions/submitInquiry') {
      const body = req.postDataJSON()
      const proj = projects[0]
      proj.revision += 1
      proj.stage = 'inquired'
      proj.stageLabel = '待厂商报价'
      proj.inquiry = { summary: body.payload.summary }
      proj.product = '34'
      proj.productName = '云序 ERP 专业版'
      proj.actions = []
      return reply(proj)
    }
    if (pathname === '/api/channel/v1/projects/101') {
      const proj = projects[0]
      if (!proj || (isVendor && proj.stage === 'requested')) return reply(null, 404, 'not_found')
      return reply(proj)
    }
    return reply({ items: [], next_cursor: null })
  })

  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'dealer-session', expiresAt: Date.now() + 60_000 }))
  })
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/login/dealer')

  const accountBtn = page.getByRole('button', { name: '账号：test_dealer，天津助飞企业咨询管理有限公司' })
  await expect(accountBtn).toBeVisible()
  await expect(accountBtn.locator('img[src="/brand/zhufei-logo.png"]')).toBeVisible()

  const navigation = page.getByRole('navigation', { name: '工作台栏目' })
  const tab = navigation.getByRole('button', { name: 'AI 工作台' })
  await expect(tab.locator('svg')).toBeVisible()
  await tab.click()
  await expect(page.getByRole('button', { name: '语音输入' })).toBeVisible()

  const composer = page.getByRole('textbox', { name: '给渠道业务助手发消息' })
  await composer.fill('制造企业员工 120 人，需要财务和库存模块，希望云部署。帮我准备询价草稿。')
  await composer.press('Enter')

  const dialog = page.getByRole('dialog', { name: '审批采购询价工作流' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByLabel('员工人数')).toHaveValue('120')
  await expect(dialog.getByLabel('授权用户数')).toHaveValue('')
  await expect(dialog.getByLabel('所需模块')).toHaveValue('财务、库存')
  await dialog.getByRole('button', { name: '不同意' }).click()
  await expect(page.getByText('已取消本次审批，未执行任何业务写入。')).toBeVisible()

  await composer.fill('制造企业员工 120 人，需要财务和库存模块，希望云部署。帮我准备询价草稿。')
  await composer.press('Enter')
  await expect(dialog).toBeVisible()
  await dialog.getByLabel('授权用户数').fill('25')
  await dialog.getByRole('button', { name: '同意并自动执行' }).click()
  await expect(page.getByText('审批已执行完成：已自动保存询价草稿，项目仍待询价。')).toBeVisible()
  await expect(page.getByText(/授权席位：25/)).toBeVisible()

  const vendor = await context.newPage()
  await vendor.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'vendor-session', expiresAt: Date.now() + 60_000 }))
  })
  await vendor.goto('/login/vendor?project=101')
  await expect(vendor.getByRole('button', { name: '账号：test_vendor，畅捷通' })).toBeVisible()
  await expect(vendor.getByText('项目暂不可访问')).toBeVisible()

  await composer.fill('把这份询价发送给厂商')
  await composer.press('Enter')
  const sendDialog = page.getByRole('dialog', { name: '审批发送厂商询价' })
  await expect(sendDialog).toBeVisible()
  await expect(sendDialog.getByText(/授权席位：25/)).toBeVisible()
  await sendDialog.getByRole('button', { name: '同意并发送询价' }).click()
  await expect(page.getByText('审批已执行完成：询价已提交给软件厂商。')).toBeVisible()

  await vendor.reload()
  await expect(vendor.getByText(/授权席位：25/)).toBeVisible()

  await composer.fill('帮我查一下当前项目进展')
  await composer.press('Enter')
  await expect(page.getByText(/的当前进展。/)).toBeVisible()
})

test('Codex 声波录音胶囊支持实时波形展示、左键取消与蓝键一键转写直发', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 860 })
  await page.addInitScript(() => {
    sessionStorage.setItem('partnerledger-api-session', JSON.stringify({ token: 'demo-session', expiresAt: Date.now() + 60_000 }))
    navigator.mediaDevices.getUserMedia = async () => {
      const ctx = new AudioContext()
      const osc = new OscillatorNode(ctx, { frequency: 260 })
      const gain = new GainNode(ctx, { gain: 0.28 })
      const dest = ctx.createMediaStreamDestination()
      osc.connect(gain)
      gain.connect(dest)
      osc.start()
      let tick = 0
      setInterval(() => {
        tick++
        gain.gain.value = tick % 3 === 0 ? 0.002 : (0.12 + (tick % 5) * 0.06)
      }, 60)
      return dest.stream
    }
  })

  await page.route('**/api/**', async route => {
    const url = new URL(route.request().url())
    const p = url.pathname
    if (p === '/api/user/profile') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { id: '1', username: 'test_dealer', organization: dealerOrg } } })
    }
    if (p === '/api/org/current') {
      return route.fulfill({ json: { code: 200, message: 'success', data: dealerOrg } })
    }
    if (p === '/api/workspace/badges') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { total: 0, pages: {}, items: [] } } })
    }
    if (p === '/api/ai/transcribe') {
      return route.fulfill({ json: { code: 200, message: 'success', data: { text: '帮我查看一下我的所有客户信息' } } })
    }
    if (p === '/api/ai/workspace/stream') {
      return route.fulfill({
        status: 200,
        contentType: 'text/event-stream; charset=utf-8',
        body: 'event: delta\ndata: {"text":"已整理客户：**海川精密机械制造有限公司**"}\n\nevent: done\ndata: {"links":["customers"],"model":"test"}\n\n',
      })
    }
    return route.fulfill({ json: { code: 200, message: 'success', data: { items: [], next_cursor: null } } })
  })

  await page.goto('/login/dealer?view=requirement')
  const micBtn = page.getByRole('button', { name: '语音输入' })
  await expect(micBtn).toBeVisible()
  await micBtn.click()

  const cancelBtn = page.getByRole('button', { name: '取消录音' })
  const stopBtn = page.getByRole('button', { name: '完成说词并转写' })
  const sendVoiceBtn = page.getByRole('button', { name: '完成录音并直接发送' })
  await expect(cancelBtn).toBeVisible()
  await expect(stopBtn).toBeVisible()
  await expect(sendVoiceBtn).toBeVisible()

  const podBox = await page.locator('.ai-composer-pod.is-voice-mode').boundingBox()
  const cancelBox = await cancelBtn.boundingBox()
  const sendBox = await sendVoiceBtn.boundingBox()
  expect(cancelBox.x - podBox.x).toBeGreaterThanOrEqual(7)
  expect(cancelBox.x - podBox.x).toBeLessThanOrEqual(11)
  expect((podBox.x + podBox.width) - (sendBox.x + sendBox.width)).toBeGreaterThanOrEqual(7)
  expect((podBox.x + podBox.width) - (sendBox.x + sendBox.width)).toBeLessThanOrEqual(11)

  await expect.poll(() => page.locator('.ai-wave-bar.is-active').count()).toBeGreaterThan(3)

  await page.getByRole('button', { name: '取消录音' }).click()
  await expect(page.getByRole('textbox', { name: '给渠道业务助手发消息' })).toBeVisible()

  await micBtn.click()
  await page.waitForTimeout(350)
  await page.getByRole('button', { name: '完成录音并直接发送' }).click()
  await expect(page.getByText('海川精密机械制造有限公司')).toBeVisible()
})
