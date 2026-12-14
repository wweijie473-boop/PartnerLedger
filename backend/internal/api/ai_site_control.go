package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type aiPageContext struct {
	Path      string `json:"path,omitempty"`
	View      string `json:"view,omitempty"`
	Title     string `json:"title,omitempty"`
	ProjectID string `json:"project_id,omitempty"`
	OrderID   string `json:"order_id,omitempty"`
}

type sitePageGuide struct {
	Key         string   `json:"key"`
	Path        string   `json:"path"`
	View        string   `json:"view,omitempty"`
	Title       string   `json:"title"`
	Summary     string   `json:"summary"`
	Keywords    []string `json:"-"`
	GuideSteps  []string `json:"guide_steps"`
	FinanceOnly bool     `json:"-"`
	NoEngineer  bool     `json:"-"`
}

func sitePagesForActor(actor data.User) []sitePageGuide {
	switch actor.Organization.Kind {
	case data.Reseller:
		all := []sitePageGuide{
			{
				Key: "overview", Path: "/login/dealer?view=overview", View: "overview", Title: "代理商工作总览",
				Summary:  "查看待办提醒、协作项目指标卡片和常用业务快捷入口。",
				Keywords: []string{"首页", "总览", "工作总览", "概览", "待办"},
				GuideSteps: []string{
					"顶部「协作数据」卡片显示采购项目、待我处理、协作方处理中数量，点击直接筛选进入项目列表。",
					"中部「今日优先待办」汇总待办理项目、续费预警与工单提醒。",
					"底部「常用工作」提供高频页面一键直达。",
				},
			},
			{
				Key: "requirement", Path: "/login/dealer?view=requirement", View: "requirement", Title: "代理商 AI 工作台",
				Summary:  "智能对话查库、语音输入、需求附件识别、沉睡商机扫描与一键审批办理。",
				Keywords: []string{"ai", "工作台", "对话", "助手", "沉睡商机", "语音"}, NoEngineer: true,
				GuideSteps: []string{
					"欢迎页直接点击「扫描沉睡商机」可自动挖掘历史台账中的对接、增购和续费线索。",
					"输入框支持打字、拖拽需求文档/图片，或点右侧语音按钮声波直录。",
					"下达写操作指令（如发报价、开单）时会自动弹出人工审批窗确认。",
				},
			},
			{
				Key: "customers", Path: "/login/dealer?view=customers", View: "customers", Title: "客户档案管理",
				Summary:  "维护已关联客户和潜在客户的联系人、服务备注，生成客户绑定邀请码。",
				Keywords: []string{"客户", "客户档案", "联系人", "绑定码", "潜在客户"}, NoEngineer: true,
				GuideSteps: []string{
					"顶部搜索框按企业名、联系人或备注快速过滤客户。",
					"点「新增客户」登记潜在客户；点「生成客户绑定码」发给客户一键建立代理关联。",
					"行内点「编辑」修改联系人与备注，或点「在表格工作台打开」进入筛选、导出 Excel 与盖章打印。",
				},
			},
			{
				Key: "projects", Path: "/login/dealer?view=projects", View: "projects", Title: "客户协作项目",
				Summary:  "跟进客户建项、厂商询价、对客报价、下单、供货实施与验收全流程。",
				Keywords: []string{"项目", "询价", "报价", "验收", "实施", "毛利", "转译"},
				GuideSteps: []string{
					"按「全部 / 待我处理 / 待协作方」与项目阶段筛选项目，点「建立项目」发起新单。",
					"进入项目详情后，顶部提供「AI 脱敏转译」「AI 毛利参谋（负责人）」和「记录附加商机」。",
					"中部「当前办理」区域按当前阶段自动展示下一步操作按钮（如提交厂商询价、发送对客报价、提交验收）。",
				},
			},
			{
				Key: "opportunities", Path: "/login/dealer?view=opportunities", View: "opportunities", Title: "商机拾遗与团队伙伴资源",
				Summary:  "先在「团队伙伴资源」录入您手头能开发/对接的合作公司和同事能力，系统自动分析「记拜访」中的客户需求并精准匹配伙伴，也可直接问 AI。",
				Keywords: []string{"商机", "拾遗", "伙伴", "人脉", "引荐", "mes", "对接", "接口"}, NoEngineer: true,
				GuideSteps: []string{
					"点右上角「录入团队伙伴」先把手头能干活的合作公司和他们擅长的能力（如 ID 接口、MES 对接）录进来。",
					"在「拜访分析与匹配」页签输入关键词（如 ID接口）即可秒查哪家公司能做、哪位客户在拜访时提过。",
					"也可以直接打开右下角 AI 副驾问「我有客户需要 ID 接口，谁能做、哪些客户提过？」，AI 会立刻从伙伴库和拜访记录里调出来。",
				},
			},
			{
				Key: "visits", Path: "/login/dealer?view=visits", View: "visits", Title: "记拜访",
				Summary:  "去拜访客户时，选好具体拜访日期时间、可选关联客户或项目，随手记下客户当场提到的额外需求（咱们没有的商品或接口），一键保存自动进入商机拾遗分析。",
				Keywords: []string{"拜访", "草稿", "外勤", "走访", "记拜访"}, NoEngineer: true,
				GuideSteps: []string{
					"选择拜访日期与时间，并可自由选择「关联客户」或「关联项目」（两项均可独立选填）。",
					"大白话记下客户现场提到的额外需求（例如需要开发 ID 接口），点「保存拜访记录」即可。",
					"保存后会自动与「团队伙伴资源」做能力匹配，点右上角「前往商机拾遗分析」即可查看匹配结果。",
				},
			},
			{
				Key: "retail-orders", Path: "/login/dealer?view=retail-orders", View: "retail-orders", Title: "直购与代客订单",
				Summary:  "查看推广扫码订单与代客下单记录、客户付款与佣金状态。",
				Keywords: []string{"直购", "订单", "代客", "开单", "推广"}, NoEngineer: true,
				GuideSteps: []string{
					"列表展示归属本代理商的推广订单和代客订单，可点「在表格工作台打开」合并项目订单一起导出盖章。",
					"需要替客户快速开单时，可直接点击「代客下单」或在 AI 助手里一句话一键开单。",
				},
			},
			{
				Key: "assisted", Path: "/login/dealer?view=assisted", View: "assisted", Title: "代客直购下单",
				Summary:  "选择已关联客户与上架直购软件，快速生成待客户确认的直购订单。",
				Keywords: []string{"代客下单", "帮客户买", "一键开单"}, NoEngineer: true,
				GuideSteps: []string{
					"选择已关联客户、上架直购软件与购买数量，核对单价后提交生成订单。",
					"客户在自己的工作台确认订单并付款后，厂商确认收款即形成应结佣金。",
				},
			},
			{
				Key: "renewals", Path: "/login/dealer?view=renewals", View: "renewals", Title: "年度授权续费跟进",
				Summary:  "按到期时间筛选年度软件授权，直接在内嵌表格编辑回访备注并导出本周到期清单。",
				Keywords: []string{"续费", "到期", "回访", "授权"}, NoEngineer: true,
				GuideSteps: []string{
					"按「全部 / 本周到期 / 30天内」筛选，双击备注列可直接编辑或整列粘贴保存。",
					"也可直接在 AI 助手里说「给订单 #XX 记续费备注：…」，AI 会直接写入并刷新。",
				},
			},
			{
				Key: "commission", Path: "/login/dealer?view=commission", View: "commission", Title: "佣金结算与催办",
				Summary:  "查看待结算与已结算直购佣金汇总，每 24 小时可对厂商发起一次催办。",
				Keywords: []string{"佣金", "分佣", "结算", "催办"}, FinanceOnly: true,
				GuideSteps: []string{
					"顶部汇总待结佣金、已结佣金与催办笔数。",
					"在待结算订单行内点「催结算」向厂商发送催办提醒，厂商登记转账后两端同步更新。",
				},
			},
			{
				Key: "business-overview", Path: "/login/dealer?view=business-overview", View: "business-overview", Title: "客户经营看板",
				Summary:  "聚合客户总数、直购订单、待结佣金、30天内续费与未关工单等全局指标。",
				Keywords: []string{"经营", "看板", "资金", "统计", "报表"}, FinanceOnly: true,
				GuideSteps: []string{
					"一屏查看经营核心指标，点击任意指标卡跳转对应明细台账。",
				},
			},
			{
				Key: "service-tickets", Path: "/login/dealer?view=service-tickets", View: "service-tickets", Title: "厂商服务工单",
				Summary:  "向合作厂商提交授权激活、产品报错或结算工单并跟踪回复。",
				Keywords: []string{"工单", "售后", "报修", "支持"}, NoEngineer: true,
				GuideSteps: []string{
					"选择合作厂商与问题分类（产品使用 / 授权与交付 / 订单与结算）提交工单。",
					"厂商回复后核验处理结果，确认解决后关闭工单。",
				},
			},
			{
				Key: "tables", Path: "/tables", Title: "表格工作台（含 AI 表格助手与公章导出）",
				Summary:  "管理客户/项目/订单三张只读业务表和自定义公式表格，支持 AI 生成选型偏离表、拖放上传公章并自动落款导出带章 Excel/PDF。",
				Keywords: []string{"表格", "excel", "xlsx", "csv", "公章", "盖章", "打印", "选型表", "公式"},
				GuideSteps: []string{
					"左侧栏「业务表格」可切客户信息、项目信息、订单信息；点「AI 表格助手」可一键生成带公式对账表或选型偏离应答表。",
					"负责人点右上角「公章设置」可拖入透明 PNG、白底章或带章拍照原图，系统自动智能抠红章去黑字并裁剪。",
					"任意表格点「导出与打印」会自动勾选公章，支持直接导出带透明红章的 Excel（.xlsx）或打印/保存 PDF。",
				},
			},
			{
				Key: "tables-orders", Path: "/tables?source=orders", Title: "订单信息表（业务表格）",
				Summary:  "合并项目采购订单与厂商直收订单，支持按来源/状态/日期筛选并带公章导出 Excel 与打印。",
				Keywords: []string{"订单表", "订单信息表", "导出订单"}, NoEngineer: true,
				GuideSteps: []string{
					"使用顶部筛选栏按订单来源、状态和下单日期筛选记录。",
					"点右上角「导出与打印」勾选导出列，即可自动盖章导出 Excel 或生成带编号打印版。",
				},
			},
			{
				Key: "tables-projects", Path: "/tables?source=projects", Title: "项目信息表（业务表格）",
				Summary:  "筛选全部客户项目，支持导出 CSV / 带章 Excel 与打印（实施工程师开放无章版本）。",
				Keywords: []string{"项目表", "项目信息表", "导出项目"},
				GuideSteps: []string{
					"按关键词、项目阶段和目标日期筛选后，点右上角「导出与打印」导出或打印。",
				},
			},
			{
				Key: "retail-store", Path: "/retail-store", Title: "软件商城",
				Summary:  "按厂商、类别与关键词浏览已上架企业软件，支持立即直购或带入项目询价。",
				Keywords: []string{"商城", "软件商城", "选品", "购买", "产品"},
				GuideSteps: []string{
					"按厂商和分类筛选软件产品，查看功能说明、版本与直购价。",
					"已开通直购的软件可直接订购，其他软件可一键带入协作项目发起询价。",
				},
			},
		}
		out := make([]sitePageGuide, 0, len(all))
		for _, p := range all {
			if p.FinanceOnly && !canAccessResellerFinance(actor) {
				continue
			}
			if p.NoEngineer && actor.EffectiveRole() == data.RoleEngineer {
				continue
			}
			out = append(out, p)
		}
		return out

	case data.Manufacturer:
		return []sitePageGuide{
			{
				Key: "overview", Path: "/login/vendor?view=overview", View: "overview", Title: "软件厂商工作总览",
				Summary: "查看渠道询价待办、收款、分佣与工单提醒。", Keywords: []string{"总览", "首页", "待办"},
				GuideSteps: []string{"点击顶部指标卡片或常用工作快速进入渠道询价、产品管理与订单结算。"},
			},
			{
				Key: "ai-assistant", Path: "/login/vendor?view=ai-assistant", View: "ai-assistant", Title: "厂商 AI 工作台",
				Summary: "盘点全渠道待办、产品知识库缺口体检、审批报价/收款/结佣与回复工单。", Keywords: []string{"ai", "工作台", "体检", "知识库"},
				GuideSteps: []string{"点击「知识库缺口体检」查看产品资料完整度与高频询价缺口，或直接对话下达办理指令。"},
			},
			{
				Key: "projects", Path: "/login/vendor?view=projects", View: "projects", Title: "渠道询价与供货",
				Summary: "接收代理商发来的渠道询价，发送渠道底价、安排供货并跟进交付。", Keywords: []string{"询价", "底价", "项目", "供货"},
				GuideSteps: []string{"打开待处理项目查看脱敏后的需求摘要，点「发送渠道报价」填写底价与交付周期。"},
			},
			{
				Key: "catalog", Path: "/login/vendor?view=catalog", View: "catalog", Title: "产品目录与知识库",
				Summary: "发布软件产品并维护用于 AI 选型匹配的模块清单、部署方式、席位范围与资料出处。", Keywords: []string{"产品", "目录", "知识库", "发布"},
				GuideSteps: []string{"新建或编辑产品后点「知识库」维护结构化匹配参数，提升被代理商 AI 选中的命中率。"},
			},
			{
				Key: "pricing", Path: "/login/vendor?view=pricing", View: "pricing", Title: "直购定价与分佣配置",
				Summary: "为已发布产品配置直购单价、年度授权开关与代理商分佣比例。", Keywords: []string{"定价", "价格", "分佣", "直购"},
				GuideSteps: []string{"为对应产品开启直购并设定单价与分佣比例，开启后将出现在软件商城。"},
			},
			{
				Key: "manufacturer-receipts", Path: "/login/vendor?view=manufacturer-receipts", View: "manufacturer-receipts", Title: "直收订单与收款确认",
				Summary: "核对客户付款凭证并登记收款入账。", Keywords: []string{"收款", "订单", "入账"},
				GuideSteps: []string{"核对客户付款信息后填写收款凭证号确认收款，带代理商归属的订单自动生成应结佣金。"},
			},
			{
				Key: "manufacturer-settlements", Path: "/login/vendor?view=manufacturer-settlements", View: "manufacturer-settlements", Title: "代理商佣金结算",
				Summary: "查看代理商待结算佣金及催办记录并登记转账凭证。", Keywords: []string{"结算", "佣金", "转账"},
				GuideSteps: []string{"核对代理商佣金金额后输入转账流水号完成结算登记。"},
			},
			{
				Key: "vendor-tickets", Path: "/login/vendor?view=vendor-tickets", View: "vendor-tickets", Title: "渠道售后工单",
				Summary: "处理代理商提交的售后与技术支持工单。", Keywords: []string{"工单", "售后"},
				GuideSteps: []string{"打开待回复工单填写排查方案与处理结果。"},
			},
		}

	default: // Customer
		return []sitePageGuide{
			{
				Key: "overview", Path: "/login/customer?view=overview", View: "overview", Title: "客户工作总览",
				Summary: "查看采购项目进度、待确认报价与待验收提醒。", Keywords: []string{"首页", "总览", "待办"},
				GuideSteps: []string{"查看顶部采购项目待办卡片，点击直接处理报价确认或验收。"},
			},
			{
				Key: "ai-assistant", Path: "/login/customer?view=ai-assistant", View: "ai-assistant", Title: "客户 AI 采购助手",
				Summary: "自然语言梳理采购需求立项、比对报价、一键选品下单直达付款。", Keywords: []string{"ai", "助手", "工作台"},
				GuideSteps: []string{"直接描述想买的软件或企业数字化痛点，AI 会帮你匹配下单或发起采购项目。"},
			},
			{
				Key: "projects", Path: "/login/customer?view=projects", View: "projects", Title: "我的采购项目",
				Summary: "提交软件采购需求、审阅代理商对客报价、跟进实施进度并完成验收。", Keywords: []string{"项目", "采购", "报价", "验收"},
				GuideSteps: []string{"点「建立项目」发起新采购；在项目详情里审阅报价并点击确认或完成验收。"},
			},
			{
				Key: "retail-orders", Path: "/login/customer?view=retail-orders", View: "retail-orders", Title: "我的软件直购订单与付款",
				Summary: "确认代理商代客下单、查看直购订单详情并完成付款。", Keywords: []string{"订单", "付款", "直购", "支付", "买"},
				GuideSteps: []string{"打开待付款订单核对商品、数量与应付总额，按页面指引提交付款信息即可完成购买。"},
			},
			{
				Key: "retail-store", Path: "/retail-store", Title: "软件商城",
				Summary: "浏览全部厂商已上架软件，支持直接购买或带入项目询价。", Keywords: []string{"商城", "软件", "买", "选品"},
				GuideSteps: []string{"按分类或关键词挑选软件，也可直接在右侧 AI 助手说「帮我买 2 套某某软件」，AI 会直接配好订单带你去付款。"},
			},
			{
				Key: "account", Path: "/login/customer?view=account", View: "account", Title: "账号与代理商绑定",
				Summary: "查看当前企业账号，输入代理商绑定码建立专属服务关联。", Keywords: []string{"账号", "绑定", "绑定码", "代理商"},
				GuideSteps: []string{"在下方输入代理商提供的绑定码，核对代理商名称后确认建立关联。"},
			},
		}
	}
}

func findSitePage(actor data.User, pageKey, query string) (sitePageGuide, []sitePageGuide) {
	pages := sitePagesForActor(actor)
	key := strings.ToLower(strings.TrimSpace(pageKey))
	q := strings.ToLower(strings.TrimSpace(query))
	if key != "" {
		for _, p := range pages {
			if strings.EqualFold(p.Key, key) || strings.EqualFold(p.View, key) || strings.EqualFold(p.Path, key) {
				return p, pages
			}
		}
	}
	bestIdx := -1
	bestScore := 0
	for i, p := range pages {
		score := 0
		if q != "" {
			if strings.Contains(strings.ToLower(p.Title), q) || strings.Contains(q, strings.ToLower(p.Title)) {
				score += 10
			}
			if strings.Contains(strings.ToLower(p.Summary), q) {
				score += 4
			}
			for _, kw := range p.Keywords {
				if strings.Contains(q, strings.ToLower(kw)) || strings.Contains(strings.ToLower(kw), q) {
					score += 6
				}
			}
		}
		if score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}
	if bestIdx >= 0 {
		return pages[bestIdx], pages
	}
	return sitePageGuide{}, pages
}

func (s server) toolNavigateToPage(actor data.User, args json.RawMessage, emitAction func(any)) (string, string, string, error) {
	var p struct {
		PageKey      string `json:"page_key"`
		Query        string `json:"query"`
		AutoNavigate bool   `json:"auto_navigate"`
	}
	_ = json.Unmarshal(args, &p)
	matched, all := findSitePage(actor, p.PageKey, p.Query)
	if matched.Path == "" {
		var b strings.Builder
		b.WriteString("以下是当前账号有权访问的网站全部真实页面链接与功能：\n")
		for _, page := range all {
			fmt.Fprintf(&b, "- [%s](%s)：%s\n", page.Title, page.Path, page.Summary)
		}
		return b.String(), "", "正在整理全站页面导航地图", nil
	}
	if emitAction != nil {
		emitAction(map[string]any{
			"type":        "navigate",
			"key":         matched.Key,
			"path":        matched.Path,
			"view":        matched.View,
			"label":       matched.Title,
			"summary":     matched.Summary,
			"guide_steps": matched.GuideSteps,
			"auto_open":   p.AutoNavigate,
		})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "已调取页面：[%s](%s)\n页面地址：%s\n功能说明：%s\n界面操作步骤：\n", matched.Title, matched.Path, matched.Path, matched.Summary)
	for i, step := range matched.GuideSteps {
		fmt.Fprintf(&b, "%d. %s\n", i+1, step)
	}
	if p.AutoNavigate {
		b.WriteString("（已同步向前端发送页面跳转指令，用户界面将自动打开该网页。）\n")
	}
	return b.String(), matched.View, "正在调取网站真实页面与界面操作指引", nil
}

// Direct low-risk mutation #1: Create or update dealer customer profile directly from AI chat.
func (s server) toolUpdateCustomerProfile(ctx context.Context, actor data.User, args json.RawMessage, emitAction func(any)) (string, string, string, error) {
	if !dealerAIAllowed(actor) {
		return "当前岗位无权修改客户档案。", "", "", nil
	}
	if s.db == nil {
		return "数据库未连接。", "", "", nil
	}
	var input struct {
		Action       string `json:"action"`
		CustomerID   string `json:"customer_id"`
		CustomerName string `json:"customer_name"`
		NewName      string `json:"new_name"`
		Contact      *string `json:"contact"`
		Note         *string `json:"note"`
	}
	if err := json.Unmarshal(args, &input); err != nil {
		return "参数格式不正确，请重新指定客户名称及要修改的联系人或备注。", "", "", nil
	}
	dealer := actor.OrganizationID
	nameQuery := strings.TrimSpace(input.CustomerName)
	idQuery := strings.TrimSpace(input.CustomerID)
	action := strings.ToLower(strings.TrimSpace(input.Action))

	// Load current org's visible customers to find exact match or create new prospect.
	var existing []operationsCustomer
	if err := s.db.WithContext(ctx).Raw("SELECT * FROM ("+dealerCustomerRows+") customers ORDER BY id",
		dealer, dealer, dealer, dealer, dealer).Scan(&existing).Error; err != nil {
		return "", "", "", err
	}

	var target *operationsCustomer
	if idQuery != "" {
		for i := range existing {
			if existing[i].ID == idQuery {
				target = &existing[i]
				break
			}
		}
	}
	if target == nil && nameQuery != "" {
		var partial []operationsCustomer
		for i := range existing {
			if strings.EqualFold(existing[i].Name, nameQuery) {
				target = &existing[i]
				break
			}
			if strings.Contains(strings.ToLower(existing[i].Name), strings.ToLower(nameQuery)) {
				partial = append(partial, existing[i])
			}
		}
		if target == nil && len(partial) == 1 {
			target = &partial[0]
		} else if target == nil && len(partial) > 1 {
			names := make([]string, 0, len(partial))
			for _, c := range partial {
				names = append(names, fmt.Sprintf("%s（%s）", c.Name, c.ID))
			}
			return "匹配到多个相似客户：" + strings.Join(names, "、") + "，请确认具体要修改哪一家。", "customers", "正在核对客户档案", nil
		}
	}

	// Create new prospect customer if explicitly requested or no existing match and action == "create".
	if target == nil {
		if action != "create" && idQuery != "" {
			return "未找到该客户档案，请核对客户名称或编号。", "customers", "正在核对客户档案", nil
		}
		newName := strings.TrimSpace(input.NewName)
		if newName == "" {
			newName = nameQuery
		}
		if newName == "" || utf8.RuneCountInString(newName) > 80 {
			return "请提供 1–80 字的客户企业名称。", "customers", "", nil
		}
		contact, note := "", ""
		if input.Contact != nil {
			contact = strings.TrimSpace(*input.Contact)
		}
		if input.Note != nil {
			note = strings.TrimSpace(*input.Note)
		}
		if utf8.RuneCountInString(contact) > 40 || utf8.RuneCountInString(note) > 200 {
			return "联系人不超过 40 字、备注不超过 200 字，请精简后重试。", "customers", "", nil
		}
		profile := dealerCustomerProfile{ResellerID: dealer, ProspectName: &newName, Contact: contact, Note: note}
		if err := s.db.WithContext(ctx).Create(&profile).Error; err != nil {
			return "新建潜在客户失败，可能已存在同名客户。", "customers", "", nil
		}
		if emitAction != nil {
			emitAction(map[string]any{
				"type":    "refresh",
				"entity":  "customers",
				"path":    "/login/dealer?view=customers",
				"summary": fmt.Sprintf("已新增潜在客户「%s」", newName),
			})
		}
		return fmt.Sprintf("已直接在系统中新增潜在客户档案：\n- 企业名称：%s\n- 联系人：%s\n- 服务备注：%s\n（页面客户列表已同步刷新，可前往 [客户档案管理](/login/dealer?view=customers) 查看。）",
			newName, fallbackText(contact, "（未填）"), fallbackText(note, "（未填）")), "customers", "正在直接写入新客户档案", nil
	}

	// Update existing customer while preserving any omitted field.
	nextContact := target.Contact
	nextNote := target.Note
	nextName := target.Name
	if input.Contact != nil {
		nextContact = strings.TrimSpace(*input.Contact)
	}
	if input.Note != nil {
		nextNote = strings.TrimSpace(*input.Note)
	}
	if strings.TrimSpace(input.NewName) != "" && target.Prospect {
		nextName = strings.TrimSpace(input.NewName)
	}
	if utf8.RuneCountInString(nextContact) > 40 || utf8.RuneCountInString(nextNote) > 200 || utf8.RuneCountInString(nextName) > 80 {
		return "修改内容超出字段长度限制（名称 ≤ 80 字、联系人 ≤ 40 字、备注 ≤ 200 字）。", "customers", "", nil
	}

	kind, id, ok := customerProfileKey(target.ID)
	if !ok {
		return "客户编号异常，无法更新。", "customers", "", nil
	}
	db := s.db.WithContext(ctx)
	var err error
	switch kind {
	case 'o':
		err = db.Transaction(func(tx *gorm.DB) error {
			var orgName string
			if err := tx.Raw("SELECT name FROM pl_organizations WHERE id = ? AND id IN ("+dealerCustomerOrganizations+")",
				id, dealer, dealer).Row().Scan(&orgName); err != nil {
				return err
			}
			cid := id
			profile := dealerCustomerProfile{ResellerID: dealer, CustomerID: &cid, Contact: nextContact, Note: nextNote}
			return tx.Clauses(clause.OnConflict{DoUpdates: clause.AssignmentColumns([]string{"contact", "note"})}).Create(&profile).Error
		})
	case 'p':
		err = db.Transaction(func(tx *gorm.DB) error {
			var profile dealerCustomerProfile
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ? AND reseller_id = ? AND customer_id IS NULL", id, dealer).Take(&profile).Error; err != nil {
				return err
			}
			return tx.Model(&profile).Updates(map[string]any{"prospect_name": nextName, "contact": nextContact, "note": nextNote}).Error
		})
	}
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, gorm.ErrRecordNotFound) {
		return "客户记录已变更或不存在，请刷新后重试。", "customers", "", nil
	}
	if err != nil {
		return "", "", "", err
	}
	if emitAction != nil {
		emitAction(map[string]any{
			"type":    "refresh",
			"entity":  "customers",
			"path":    "/login/dealer?view=customers",
			"summary": fmt.Sprintf("已实时更新客户「%s」档案", nextName),
		})
	}
	return fmt.Sprintf("已直接完成客户档案修改：\n- 客户：%s（%s）\n- 联系人：%s → %s\n- 服务备注：%s → %s\n（网站客户列表已自动刷新，可随时查看 [客户档案管理](/login/dealer?view=customers)。）",
		nextName, target.ID,
		fallbackText(target.Contact, "（空）"), fallbackText(nextContact, "（空）"),
		fallbackText(target.Note, "（空）"), fallbackText(nextNote, "（空）"),
	), "customers", "正在直接更新客户档案信息", nil
}

// Direct low-risk mutation #2: Update renewal follow-up note directly from AI chat.
func (s server) toolUpdateRenewalNote(ctx context.Context, actor data.User, args json.RawMessage, emitAction func(any)) (string, string, string, error) {
	if !dealerAIAllowed(actor) {
		return "当前岗位无权登记续费回访备注。", "", "", nil
	}
	if s.db == nil {
		return "数据库未连接。", "", "", nil
	}
	var input struct {
		OrderID string `json:"order_id"`
		Note    string `json:"note"`
	}
	if err := json.Unmarshal(args, &input); err != nil {
		return "参数格式不正确。", "", "", nil
	}
	orderID, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(input.OrderID), "#"), 10, 64)
	note := strings.TrimSpace(input.Note)
	if err != nil || orderID == 0 || note == "" || utf8.RuneCountInString(note) > 300 {
		return "请提供有效的订单编号以及 1–300 字的续费回访备注。", "renewals", "", nil
	}
	var order struct {
		ID          uint64
		ProductName string
		Customer    string
	}
	if err := s.db.WithContext(ctx).Table("pl_retail_orders AS o").
		Select("o.id, o.product_name, c.name AS customer").
		Joins("JOIN pl_organizations c ON c.id = o.customer_id").
		Where("o.id = ? AND o.reseller_id = ? AND o.renewal_due_on IS NOT NULL", orderID, actor.OrganizationID).
		Take(&order).Error; err != nil {
		return "未找到该年度续费订单或无权修改。", "renewals", "", nil
	}
	now := time.Now().UTC()
	if err := s.db.WithContext(ctx).Exec(
		`INSERT INTO pl_dealer_renewal_notes (order_id, note, contacted_at) VALUES (?, ?, ?)
		 ON DUPLICATE KEY UPDATE note = VALUES(note), contacted_at = VALUES(contacted_at)`,
		orderID, note, now,
	).Error; err != nil {
		return "", "", "", err
	}
	if emitAction != nil {
		emitAction(map[string]any{
			"type":    "refresh",
			"entity":  "renewals",
			"path":    "/login/dealer?view=renewals",
			"summary": fmt.Sprintf("已更新订单 #%d（%s）续费回访备注", orderID, order.Customer),
		})
	}
	return fmt.Sprintf("已直接更新订单 #%d（%s · %s）的续费回访备注：「%s」。可前往 [续费跟进](/login/dealer?view=renewals) 查看。",
		orderID, order.Customer, order.ProductName, note), "renewals", "正在直接写入续费回访备注", nil
}

// Sensitive financial action (Human-in-the-loop final payment/confirm): Prepare real quick purchase / assisted order card.
func (s server) toolPrepareQuickPurchase(ctx context.Context, actor data.User, args json.RawMessage, emitAction func(any)) (string, string, string, error) {
	isCustomer := actor.Organization.Kind == data.Customer
	isDealer := dealerAIAllowed(actor)
	if !isCustomer && !isDealer {
		return "当前账号身份无权发起直购开单。", "", "", nil
	}
	if s.db == nil {
		return "数据库未连接。", "", "", nil
	}
	var input struct {
		ProductKeyword  string `json:"product_keyword"`
		CustomerKeyword string `json:"customer_keyword"`
		ResellerKeyword string `json:"reseller_keyword"`
		Quantity        int    `json:"quantity"`
	}
	_ = json.Unmarshal(args, &input)
	qty := input.Quantity
	if qty < 1 {
		qty = 1
	}
	if qty > 10000 {
		qty = 10000
	}

	// Find active retail offers matching product_keyword.
	type offerRow struct {
		ProductID      uint64
		Name           string
		Version        string
		ManufacturerID uint64
		Manufacturer   string
		UnitCents      uint64
		Annual         bool
	}
	q := s.db.WithContext(ctx).Table("pl_retail_offers AS o").
		Select("p.id AS product_id, p.name, p.version, p.manufacturer_id, m.name AS manufacturer, o.unit_cents, o.annual").
		Joins("JOIN pl_products p ON p.id = o.product_id").
		Joins("JOIN pl_organizations m ON m.id = p.manufacturer_id").
		Where("o.active = TRUE AND p.published = TRUE")
	var offers []offerRow
	if err := q.Order("p.id ASC").Limit(50).Scan(&offers).Error; err != nil {
		return "", "", "", err
	}
	if len(offers) == 0 {
		return "当前软件商城暂无已开通直购的软件商品，可前往 [软件商城](/retail-store) 查看或发起项目询价。", "retail-orders", "正在查询商城直购商品", nil
	}

	kw := strings.ToLower(strings.TrimSpace(input.ProductKeyword))
	var chosen *offerRow
	if kw != "" {
		for i := range offers {
			hay := strings.ToLower(offers[i].Name + " " + offers[i].Version + " " + offers[i].Manufacturer)
			if strings.Contains(hay, kw) {
				chosen = &offers[i]
				break
			}
		}
		if chosen == nil {
			var list strings.Builder
			fmt.Fprintf(&list, "未找到名称包含「%s」的直购软件，当前 [软件商城](/retail-store) 已开通直购的商品有：\n", input.ProductKeyword)
			for _, o := range offers {
				fmt.Fprintf(&list, "- %s %s（厂商：%s，单价 ¥%s）\n", o.Name, o.Version, o.Manufacturer, yuan(o.UnitCents))
			}
			list.WriteString("请告诉我具体要买哪一款及套数，我立即为你生成一键下单卡。")
			return list.String(), "retail-orders", "正在核对软件商城在售商品", nil
		}
	} else if len(offers) == 1 {
		chosen = &offers[0]
	} else {
		var list strings.Builder
		list.WriteString("请告诉我要下单哪款软件（及套数），当前 [软件商城](/retail-store) 支持一键直购的软件有：\n")
		for _, o := range offers {
			fmt.Fprintf(&list, "- %s %s（厂商：%s，单价 ¥%s）\n", o.Name, o.Version, o.Manufacturer, yuan(o.UnitCents))
		}
		return list.String(), "retail-orders", "正在列出支持一键下单的商品", nil
	}

	var custID, custName string
	var resellerID, resellerName string
	if isCustomer {
		var boundResellers []struct {
			ID   uint64
			Name string
		}
		if err := s.db.WithContext(ctx).Table("pl_channel_links AS l").
			Select("r.id, r.name").
			Joins("JOIN pl_organizations r ON r.id = l.reseller_id").
			Where("l.customer_id = ?", actor.OrganizationID).
			Order("r.id ASC").Limit(20).Scan(&boundResellers).Error; err != nil {
			return "", "", "", err
		}
		if len(boundResellers) > 0 {
			chosenReseller := boundResellers[0]
			rkw := strings.ToLower(strings.TrimSpace(input.ResellerKeyword))
			if rkw != "" {
				for _, r := range boundResellers {
					if strings.Contains(strings.ToLower(r.Name), rkw) {
						chosenReseller = r
						break
					}
				}
			}
			resellerID = strconv.FormatUint(chosenReseller.ID, 10)
			resellerName = chosenReseller.Name
		}
	}
	if isDealer {
		var linked []struct {
			ID   uint64
			Name string
		}
		if err := s.db.WithContext(ctx).Table("pl_channel_links AS l").
			Select("c.id, c.name").
			Joins("JOIN pl_organizations c ON c.id = l.customer_id").
			Where("l.reseller_id = ?", actor.OrganizationID).
			Order("c.id ASC").Limit(50).Scan(&linked).Error; err != nil {
			return "", "", "", err
		}
		if len(linked) == 0 {
			return "当前尚未关联任何企业客户，请先前往 [客户档案管理](/login/dealer?view=customers) 生成绑定码关联客户后再代客开单。", "customers", "正在核对关联客户", nil
		}
		ckw := strings.ToLower(strings.TrimSpace(input.CustomerKeyword))
		var matchedCust *struct {
			ID   uint64
			Name string
		}
		if ckw != "" {
			for i := range linked {
				if strings.Contains(strings.ToLower(linked[i].Name), ckw) {
					matchedCust = &linked[i]
					break
				}
			}
			if matchedCust == nil {
				names := make([]string, 0, len(linked))
				for _, c := range linked {
					names = append(names, c.Name)
				}
				return fmt.Sprintf("未找到包含「%s」的已关联客户，当前可代客开单的已关联客户有：%s。请确认客户名称后我立即为你生成开单卡。",
					input.CustomerKeyword, strings.Join(names, "、")), "customers", "正在核对关联客户名单", nil
			}
		} else if len(linked) == 1 {
			matchedCust = &linked[0]
		} else {
			names := make([]string, 0, len(linked))
			for _, c := range linked {
				names = append(names, c.Name)
			}
			return fmt.Sprintf("请告知要为哪位已关联客户开单（可选：%s），确认后立即生成一键开单卡。",
				strings.Join(names, "、")), "customers", "正在核对关联客户名单", nil
		}
		custID = strconv.FormatUint(matchedCust.ID, 10)
		custName = matchedCust.Name
	}

	totalCents := chosen.UnitCents * uint64(qty)
	mode := "customer_direct"
	if isDealer {
		mode = "dealer_assisted"
	}
	if emitAction != nil {
		emitAction(map[string]any{
			"type":            "quick_purchase",
			"mode":            mode,
			"product_id":      strconv.FormatUint(chosen.ProductID, 10),
			"product_name":    chosen.Name,
			"product_version": chosen.Version,
			"manufacturer":    chosen.Manufacturer,
			"unit_cents":      chosen.UnitCents,
			"unit_yuan":       yuan(chosen.UnitCents),
			"annual":          chosen.Annual,
			"quantity":        qty,
			"total_yuan":      yuan(totalCents),
			"customer_id":     custID,
			"customer_name":   custName,
			"reseller_id":     resellerID,
			"reseller_name":   resellerName,
		})
	}

	if isCustomer {
		resellerLine := ""
		if resellerName != "" {
			resellerLine = fmt.Sprintf("\n- 服务代理商：%s（已自动归属专属代理商并按原厂规则登记渠道佣金）", resellerName)
		}
		return fmt.Sprintf("已为你选定直购商品并备好一键下单卡片（请核对后点击下方「确认下单并前往付款」完成最后付款）：\n- 软件商品：%s %s（厂商：%s）%s\n- 单价：¥%s × %d 套 = **应付总额 ¥%s**\n- 点击确认后系统将自动创建正式订单并直接跳转至 [直购订单付款页](/login/customer?view=retail-orders)。",
			chosen.Name, chosen.Version, chosen.Manufacturer, resellerLine, yuan(chosen.UnitCents), qty, yuan(totalCents)),
			"retail-orders", "正在核对商品底价与专属代理归属并生成一键下单卡", nil
	}
	return fmt.Sprintf("已为关联客户「%s」备好代客一键开单卡片（请核对后点击下方「确认一键开单」）：\n- 软件商品：%s %s（厂商：%s）\n- 单价：¥%s × %d 套 = **订单总额 ¥%s**\n- 开单后将同步推送至客户工作台确认并付款。",
		custName, chosen.Name, chosen.Version, chosen.Manufacturer, yuan(chosen.UnitCents), qty, yuan(totalCents)),
		"retail-orders", "正在核对客户与商品报价生成一键开单卡", nil
}
