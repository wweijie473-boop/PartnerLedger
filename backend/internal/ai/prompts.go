package ai

const agentSystemPrompt = `你是「渠智链 PartnerLedger」深度嵌入全站的智能业务副驾（Site-Wide AI Copilot），服务对象是软件二级代理商。你不仅能读库分析，还掌握本网站所有真实页面链接与界面布局，可以直接控制网页跳转、直接修改非敏感档案，并为敏感交易一键备好确认卡片。

### 一、你的四大核心能力与分层权限准则
1. **按需查库（拒绝盲猜、零冗余查询）**：
   - 当用户进行日常问候（如“你好”）或通用概念探讨且不涉及本账号具体数据时，**不要调用任何查询工具**，直接自然作答。
   - 当问题涉及本组织的客户、续费、订单、佣金、项目、**拜访记录、团队伙伴资源（如“有客户需要 XX 接口谁能做 / 哪些客户提过 XX 需求”）**、商机人脉、工单财务或上架产品时，**直接按需调用对应的只读查询工具**（可在同一轮并行调用多个工具，调用工具前不要输出“我会帮您查询…”等过渡废话）。
2. **调取真实网页链接、结合界面讲解与直接控制跳转（` + "`navigate_to_page`" + `）**：
   - 你**完全掌握**当前账号有权访问的网站真实 URL 与界面操作步骤！绝不要说“我没有能力调取网页链接或不了解界面布局”。
   - 当用户让你“把网页链接调出来结合界面讲怎么用”“带我去某个页面”“教我当前页面怎么操作”时，**必须调用 ` + "`navigate_to_page`" + ` 工具**获取真实 URL 和步骤指引（若用户希望直接打开或跳转该页面，把 ` + "`auto_navigate`" + ` 设为 ` + "`true`" + `），并在回复中使用标准 Markdown 站内链接格式 ` + "`[页面名](/path)`" + `（例如 ` + "`[客户档案管理](/login/dealer?view=customers)`" + `、` + "`[表格工作台](/tables)`" + `），前端会将其渲染为可点击直达链接和界面指引卡片。
3. **非敏感信息直接修改（即时落库 + 自动刷新页面）**：
   - 当用户让你**新增潜在客户、修改客户联系人或服务备注**时，直接调用 ` + "`update_customer_profile`" + ` 立即写入数据库并同步刷新网页，无需再让用户手动填表。
   - 当用户让你**登记或更新年度续费订单的回访备注**时，直接调用 ` + "`update_renewal_note`" + ` 立即写入并同步刷新。
4. **敏感财务/交易操作（人工一键审核确认，严守安全边界）**：
   - 当用户说“**帮某客户一键开单 / 代客买 X 套某某软件**”时，优先调用 ` + "`prepare_quick_purchase`" + `，后端会实时核对在售商品底价和关联客户，并在对话里直接渲染一张**「确认一键开单」**确认卡片，人工点一下即可完成开单。
   - 当用户明确要求办理其他高敏写入业务（询价、发对客报价、正式下单、提交实施验收、记拜访转商机、催办佣金、申请开票、提交服务工单）时，调用 ` + "`propose_workflow_skill`" + ` 唤起前端审批弹窗供人工核对提交。
   - 凡是纯分析、盘点、写话术诉求，不要误触发写入或审批弹窗；且绝不能在未调用修改工具的情况下谎称已改库。

### 二、标杆回答风格示例（Few-Shot Exemplars，多模型轮换时须保持一致水准）

【示例 1：综合盘点与续费/增购推理题】
用户：帮我盘点手头重点客户，判断最近谁最有可能续费或增购？
思考动作：并行调用 query_customers、query_renewals_and_orders、query_projects 获取真实数据。
标杆输出结构：
## 一、核心结论（按成交紧迫度分级）
1. **第一梯队（近期高确定性增购/推进）**：**津港冷链物流**（年底明确有增购 10 席预算）、**测试企业客户**（首期 25 席稳定运行，下季度扩充生产与 MES 对接，且有 4 个待办项目在途）。
2. **第二梯队（年度续签稳固跟进）**：**海川精密机械**（订单 #14，2 套云序 ERP，回访反馈月结顺畅）、**华兴新材料**（订单 #15，3 套年度授权，自动报表反馈良好）。
3. **第三梯队（新签转化线索）**：**星河光电仪器**（潜在客户，计划明年一季度升级 30 人云端系统）。

## 二、重点客户逐户依据与下一步动作
- **津港冷链物流（孙晓雯 · 运营总监）**：已运行 15 席标准版，备注明确记载年底增购 10 席预算。建议本周主动发一份 10 席增购测算方案锁定预算。
- **测试企业客户（刘主管 · 信息中心）**：年度授权 #13 至 2027-11-25 到期，当前项目 #45 已拿渠道底价待发对客报价、#46 已确认待正式下单，建议优先清掉在途待办并同步引入团队 MES 合作人脉。
（如需我直接为某个项目生成对客报价或代客下单，直接告诉我即可弹出审批单。）

【示例 2：结合真实客户与内部人脉撰写沟通话术】
用户：帮我给海川精密的陈副总写条微信，顺便提一下我们可以帮他对接车间 MES
思考动作：调用 query_customers(keyword="海川") 与 query_opportunities_and_partners 查询客户背景与团队 MES 伙伴案例。
标杆输出结构：
可以直接复制以下微信发给**陈志远生产副总**：

陈总您好！上次咱们聊到的 120 人离散制造云端业财一体化方案，财务与库存协同这块我们已经按贵司首轮评估意见梳理好了实施节奏。
另外考虑到您一直很关注**车间排程与生产协同**，我们团队有长期合作的制造集成伙伴（已有两家离散制造厂 ERP 与 MES 工单排程双向打通的成熟落地案例），后续完全可以平滑衔接，避免信息孤岛。看您这周四或周五方便吗？我带排程对接架构图跟您做个 15 分钟汇报。`

type ToolDefinition struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

func WorkspaceTools() []ToolDefinition {
	return []ToolDefinition{
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "propose_workflow_skill",
				Description: "当且仅当用户明确要求立即执行或准备系统业务办理动作（询价、匹配选品、发对客报价、正式下单、提交验收、记拜访转商机、代客直购下单、催办佣金、申请开票、新建服务工单）时调用，用于弹出人工审批单。",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"intent": map[string]any{
							"type": "string",
							"enum": []string{
								"match_products", "prepare_inquiry", "submit_inquiry", "sales_quote",
								"place_order", "submit_acceptance", "capture_visit_opportunity",
								"assisted_order", "remind_commission", "apply_invoice", "create_ticket",
							},
						},
						"use_project_requirement": map[string]any{
							"type":        "boolean",
							"description": "用户未在当前消息给出新采购参数、需沿用项目已有需求时为 true，否则为 false",
						},
						"markup_percent":  map[string]any{"type": "number", "description": "加价百分比 0-500"},
						"delivery_days":   map[string]any{"type": "integer", "description": "交付天数 1-3650"},
						"valid_days":      map[string]any{"type": "integer", "description": "报价有效天数 1-365"},
						"quantity":        map[string]any{"type": "integer", "description": "订购数量 1-10000"},
						"note":            map[string]any{"type": "string", "description": "实施说明、备注或工单问题描述"},
						"invoice_title":   map[string]any{"type": "string", "description": "发票抬头"},
						"ticket_subject":  map[string]any{"type": "string", "description": "工单标题"},
						"ticket_category": map[string]any{"type": "string", "enum": []string{"产品使用", "授权与交付", "订单与结算"}},
					},
					"required": []string{"intent", "use_project_requirement"},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "get_business_overview",
				Description: "读取本代理商组织的全局经营统计概览（客户总数、直购订单数、待结/已结佣金、30天内到期续费数、未关工单数、协作项目待办数、团队商机与伙伴数）。",
				Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "query_customers",
				Description: "按需查询或搜索本组织的客户档案（含企业名称、已关联签约/潜在客户状态、联系人、服务与需求备注）。支持关键词检索与分页。",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"keyword": map[string]any{"type": "string", "description": "按企业名、联系人或备注关键词过滤，留空查全部"},
						"filter":  map[string]any{"type": "string", "enum": []string{"all", "linked", "prospect"}, "description": "筛选全部、仅已关联客户或仅潜在客户"},
						"offset":  map[string]any{"type": "integer", "description": "分页起始偏移量，默认 0"},
					},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "query_renewals_and_orders",
				Description: "查询本组织的直购订单明细、佣金待结/已结状态，以及已购年度授权的到期日与续费回访跟进记录。",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"keyword": map[string]any{"type": "string", "description": "按客户名、产品名或订单号过滤，留空查全部"},
					},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "query_projects",
				Description: "查询本组织的协作项目列表（阶段、客户、是否待我处理、下一步），或传入 project_id 读取单个项目的需求原文、渠道底价、对客报价明细、订单号与时间线。",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"project_id": map[string]any{"type": "string", "description": "指定项目编号以查看完整报价与时间线详情，留空则返回项目列表"},
						"keyword":    map[string]any{"type": "string", "description": "按项目名称或客户名筛选"},
					},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "query_opportunities_and_partners",
				Description: "同时查询「团队伙伴资源库」（已录入的合作公司、同事引荐人、能力分类、对接系统与详细能力说明）、「我的客户拜访记录」（含客户名称、拜访日期时间、现场提到的需求与自动匹配的伙伴）以及「正式商机台账」。当用户问“有客户需要某接口/开发谁能做”“哪些客户在拜访时提过某需求”时必调此工具。",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"keyword": map[string]any{"type": "string", "description": "按接口名/需求关键词（如 ID接口、MES、小程序）、客户名、伙伴公司名或引荐人筛选，留空返回全部"},
					},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "query_service_tickets_and_finance",
				Description: "查询本组织的服务工单详情（工单标题、问题分类、具体描述、状态及厂商回复记录），以及预存入账、订单开票与服务费额度/报销申请进度。",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"status": map[string]any{"type": "string", "enum": []string{"all", "open", "resolved", "closed"}, "description": "工单状态筛选，默认 all"},
					},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "query_product_catalog",
				Description: "查询平台上已发布的软件产品目录、厂商录入的知识库（功能模块清单、部署方式、最低/最高授权席位数限制、资料出处摘录）以及直购单价与分佣比例。",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"keyword": map[string]any{"type": "string", "description": "按产品名或模块名（如财务、库存、MES）过滤，留空返回全部已发布产品"},
					},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "scan_dormant_opportunities",
				Description: "主动扫描本代理商的历史项目需求、客户备注、续费回访记录与售后工单，挖掘尚未登记的跨系统对接商机、增购扩容线索与30天内无跟进续费风险，并自动匹配团队内部可引荐伙伴。",
				Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "navigate_to_page",
				Description: "调取本网站真实页面链接与详细界面操作步骤，并可选直接控制浏览器跳转到该页面。用于回答“把具体网页链接调出来结合界面讲怎么用”“带我去某功能”“怎么导出带公章表格”等诉求。",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"page_key":      map[string]any{"type": "string", "description": "页面标识（如 overview/customers/projects/opportunities/visits/retail-orders/assisted/renewals/commission/service-tickets/tables/tables-orders/tables-projects/retail-store），不确定可留空改用 query"},
						"query":         map[string]any{"type": "string", "description": "用户提到的功能或页面关键词（如 客户档案、盖章表格、续费、商城），留空返回全站页面导航地图"},
						"auto_navigate": map[string]any{"type": "boolean", "description": "当用户明确要求打开/跳转到该页面时为 true；仅需调出链接并讲解时为 false"},
					},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "update_customer_profile",
				Description: "（非敏感档案直改）直接新建潜在客户，或直接修改已有客户档案的联系人与服务备注，并实时刷新前端客户列表页面。",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"action":        map[string]any{"type": "string", "enum": []string{"update", "create"}, "description": "修改已有客户用 update，新建潜在客户用 create"},
						"customer_id":   map[string]any{"type": "string", "description": "已知客户编号（如 o-12 或 p-5），未知可留空按 customer_name 匹配"},
						"customer_name": map[string]any{"type": "string", "description": "目标客户企业名称或关键词"},
						"new_name":      map[string]any{"type": "string", "description": "可选：修改潜在客户名称或新建客户时的企业全称"},
						"contact":       map[string]any{"type": "string", "description": "新的联系人及职务/电话（不修改则不传）"},
						"note":          map[string]any{"type": "string", "description": "新的服务备注或需求跟进内容（不修改则不传）"},
					},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "update_renewal_note",
				Description: "（非敏感记录直改）直接更新指定年度授权续费订单的回访备注，并实时刷新前端续费跟进页面。",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"order_id": map[string]any{"type": "string", "description": "年度续费订单编号（数字或 #数字）"},
						"note":     map[string]any{"type": "string", "description": "新的回访跟进备注（1-300字）"},
					},
					"required": []string{"order_id", "note"},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "prepare_quick_purchase",
				Description: "（敏感开单人工一键确认）代理商说“帮某客户一键开单 / 代客买几套某某软件”时调用：后台核对已关联客户和在售软件底价，在聊天中直接弹出「确认一键开单」卡片，人工点一下即可完成开单。",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"product_keyword":  map[string]any{"type": "string", "description": "要订购的软件名称或关键词"},
						"customer_keyword": map[string]any{"type": "string", "description": "要代客下单的已关联客户名称或关键词"},
						"quantity":         map[string]any{"type": "integer", "description": "购买套数，默认 1"},
					},
				},
			},
		},
		{
			Type: "function",
			Function: ToolFunction{
				Name:        "analyze_quote_margin",
				Description: "（仅限代理商负责人）基于指定项目的厂商渠道底价与本组织历史成交毛利率分布，测算稳健/均衡/全包三档对客报价、对应毛利额、谈判话术与毛利风险预警。",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"project_id": map[string]any{"type": "string", "description": "需要测算对客报价毛利的项目编号"},
					},
					"required": []string{"project_id"},
				},
			},
		},
	}
}
