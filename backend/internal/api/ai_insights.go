package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/ai"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/catalog"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/channel"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
)

// --- 1. Dormant Opportunity Scanner ---

type dormantPartnerMatch struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Owner    string `json:"owner"`
	Category string `json:"category"`
	Evidence string `json:"evidence"`
}

type dormantOpportunityClue struct {
	ID                string                `json:"id"`
	SignalKind        string                `json:"signal_kind"`
	SignalLabel       string                `json:"signal_label"`
	Priority          string                `json:"priority"`
	Customer          string                `json:"customer"`
	SourceType        string                `json:"source_type"`
	SourceLabel       string                `json:"source_label"`
	ProjectID         string                `json:"project_id,omitempty"`
	Excerpt           string                `json:"excerpt"`
	TargetSystem      string                `json:"target_system,omitempty"`
	MatchedPartners   []dormantPartnerMatch `json:"matched_partners"`
	RecommendedAction string                `json:"recommended_action"`
	DraftPrompt       string                `json:"draft_prompt"`
}

type dormantScanReport struct {
	ScannedAt string                   `json:"scanned_at"`
	Summary   string                   `json:"summary"`
	Counts    map[string]int           `json:"counts"`
	Items     []dormantOpportunityClue `json:"items"`
}

type dormantSignalRule struct {
	kind     string
	label    string
	target   string
	category string
	keywords []string
	priority string
}

var dormantSignalRules = []dormantSignalRule{
	{kind: "integration_upsell", label: "跨系统对接商机", target: "mes", category: "integration", keywords: []string{"MES", "车间", "排程", "工单对接", "报工", "产线"}, priority: "high"},
	{kind: "integration_upsell", label: "跨系统对接商机", target: "wms", category: "integration", keywords: []string{"WMS", "条码", "扫码入库", "立体仓", "PDA"}, priority: "high"},
	{kind: "integration_upsell", label: "跨系统对接商机", target: "oa", category: "integration", keywords: []string{"OA", "钉钉", "飞书", "企微", "企业微信", "审批流对接"}, priority: "medium"},
	{kind: "integration_upsell", label: "跨系统对接商机", target: "crm", category: "integration", keywords: []string{"CRM", "线索对接", "商机同步"}, priority: "medium"},
	{kind: "integration_upsell", label: "数据迁移 / 接口二开", target: "other", category: "migration", keywords: []string{"接口开发", "二开", "二次开发", "凭证导出", "历史数据迁移", "老系统迁移", "金蝶", "用友"}, priority: "medium"},
	{kind: "expansion_upsell", label: "增购 / 扩容线索", target: "", category: "other", keywords: []string{"增购", "扩充", "加席位", "增加席位", "新增席位", "分公司", "二期", "升级版本", "新工厂"}, priority: "high"},
}

func detectDormantSignal(text string) (dormantSignalRule, string, bool) {
	upper := strings.ToUpper(text)
	for _, rule := range dormantSignalRules {
		for _, kw := range rule.keywords {
			if strings.Contains(upper, strings.ToUpper(kw)) {
				return rule, kw, true
			}
		}
	}
	return dormantSignalRule{}, "", false
}

func trimExcerpt(text string, maxRunes int) string {
	clean := strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
	runes := []rune(clean)
	if len(runes) <= maxRunes {
		return clean
	}
	return string(runes[:maxRunes]) + "…"
}

func (s server) scanDormantOpportunities(ctx context.Context, actor data.User) (dormantScanReport, error) {
	now := time.Now().In(chinaTime)
	report := dormantScanReport{
		ScannedAt: now.Format(time.RFC3339),
		Counts:    map[string]int{"integration_upsell": 0, "expansion_upsell": 0, "renewal_risk": 0},
		Items:     make([]dormantOpportunityClue, 0),
	}
	if s.db == nil {
		report.Summary = "当前未连接数据库。"
		return report, nil
	}

	// Load org's existing opportunities & partners from the channel service.
	desk, err := s.channel.Desk(ctx, actor)
	if err != nil {
		return report, err
	}
	capturedKey := map[string]bool{}
	for _, opp := range desk.Items {
		capturedKey[opp.ProjectID+"|"+opp.Target] = true
	}
	matchPartners := func(target, category string) []dormantPartnerMatch {
		matches := make([]dormantPartnerMatch, 0)
		for _, p := range desk.Partners {
			pid := strconv.FormatUint(p.ID, 10)
			if target != "" && (strings.EqualFold(p.Target, target) || strings.EqualFold(p.Source, target)) {
				matches = append(matches, dormantPartnerMatch{
					ID: pid, Name: p.Name, Owner: p.Owner,
					Category: capabilityLabels[p.Category], Evidence: trimExcerpt(p.Evidence, 60),
				})
			} else if target == "" && category != "" && p.Category == category {
				matches = append(matches, dormantPartnerMatch{
					ID: pid, Name: p.Name, Owner: p.Owner,
					Category: capabilityLabels[p.Category], Evidence: trimExcerpt(p.Evidence, 60),
				})
			}
			if len(matches) >= 3 {
				break
			}
		}
		return matches
	}

	seen := map[string]bool{}
	addClue := func(clue dormantOpportunityClue) {
		dedup := clue.Customer + "|" + clue.SignalKind + "|" + clue.TargetSystem + "|" + clue.SourceType
		if seen[dedup] {
			return
		}
		seen[dedup] = true
		report.Counts[clue.SignalKind]++
		report.Items = append(report.Items, clue)
	}

	// 1. Scan channel projects (requirements) for uncaptured integration / expansion signals.
	var projects []struct {
		ID          uint64
		Title       string
		Requirement string
		Customer    string
	}
	if err := s.db.WithContext(ctx).Table("pl_channel_projects AS p").
		Select("p.id, p.title, p.requirement, c.name AS customer").
		Joins("JOIN pl_organizations c ON c.id = p.customer_id").
		Where("p.reseller_id = ?", actor.OrganizationID).
		Order("p.id DESC").Limit(60).Scan(&projects).Error; err != nil {
		return report, err
	}
	for _, p := range projects {
		rule, kw, ok := detectDormantSignal(p.Title + " " + p.Requirement)
		if !ok {
			continue
		}
		pid := strconv.FormatUint(p.ID, 10)
		if rule.target != "" && capturedKey[pid+"|"+rule.target] {
			continue
		}
		partners := matchPartners(rule.target, rule.category)
		action := fmt.Sprintf("项目 #%s 原文提及「%s」，建议拆分为独立附加商机跟进。", pid, kw)
		if len(partners) > 0 {
			action = fmt.Sprintf("可联系团队内部引荐人「%s」对接伙伴「%s」，避免非主营需求流失。", partners[0].Owner, partners[0].Name)
		}
		addClue(dormantOpportunityClue{
			ID:                fmt.Sprintf("proj-%d-%s", p.ID, rule.target),
			SignalKind:        rule.kind,
			SignalLabel:       rule.label,
			Priority:          rule.priority,
			Customer:          p.Customer,
			SourceType:        "project",
			SourceLabel:       fmt.Sprintf("协作项目 #%d · %s", p.ID, p.Title),
			ProjectID:         pid,
			Excerpt:           trimExcerpt(p.Requirement, 90),
			TargetSystem:      strings.ToUpper(rule.target),
			MatchedPartners:   partners,
			RecommendedAction: action,
			DraftPrompt:       fmt.Sprintf("记拜访：针对客户「%s」在项目 #%d 中提到的「%s」需求，请帮我沉淀为团队附加商机并匹配可引荐伙伴", p.Customer, p.ID, kw),
		})
	}

	// 2. Scan customer notes for expansion / integration clues.
	var customers []operationsCustomer
	if err := s.db.WithContext(ctx).Raw("SELECT * FROM ("+dealerCustomerRows+") customers ORDER BY id LIMIT 100",
		actor.OrganizationID, actor.OrganizationID, actor.OrganizationID, actor.OrganizationID, actor.OrganizationID).Scan(&customers).Error; err != nil {
		return report, err
	}
	for _, cust := range customers {
		if strings.TrimSpace(cust.Note) == "" {
			continue
		}
		rule, kw, ok := detectDormantSignal(cust.Note)
		if !ok {
			continue
		}
		partners := matchPartners(rule.target, rule.category)
		action := fmt.Sprintf("客户备注含「%s」线索，建议本周主动联系「%s」确认预算与排期。", kw, fallbackText(cust.Contact, "客户对接人"))
		addClue(dormantOpportunityClue{
			ID:                "cust-" + cust.ID,
			SignalKind:        rule.kind,
			SignalLabel:       rule.label,
			Priority:          rule.priority,
			Customer:          cust.Name,
			SourceType:        "customer_note",
			SourceLabel:       "客户档案备注",
			Excerpt:           trimExcerpt(cust.Note, 90),
			TargetSystem:      strings.ToUpper(rule.target),
			MatchedPartners:   partners,
			RecommendedAction: action,
			DraftPrompt:       fmt.Sprintf("帮我给客户「%s」（%s）写一段微信跟进话术，结合备注里提到的「%s」推进增购或对接方案", cust.Name, fallbackText(cust.Contact, "对接人"), kw),
		})
	}

	// 3. Scan upcoming 30-day renewals without recent follow-up notes.
	var renewals []struct {
		ID           uint64
		Customer     string
		ProductName  string
		RenewalDueOn *time.Time
		FollowupNote string
	}
	cutoff := now.AddDate(0, 0, 35).Format(time.DateOnly)
	if err := s.db.WithContext(ctx).Table("pl_retail_orders AS o").
		Select("o.id, c.name AS customer, o.product_name, o.renewal_due_on, COALESCE(n.note, '') AS followup_note").
		Joins("JOIN pl_organizations c ON c.id = o.customer_id").
		Joins("LEFT JOIN pl_dealer_renewal_notes n ON n.order_id = o.id").
		Where("o.reseller_id = ? AND o.renewal_due_on IS NOT NULL AND o.renewal_due_on <= ? AND o.status <> 'declined'", actor.OrganizationID, cutoff).
		Order("o.renewal_due_on ASC, o.id ASC").Limit(25).Scan(&renewals).Error; err != nil {
		return report, err
	}
	for _, r := range renewals {
		if r.RenewalDueOn == nil {
			continue
		}
		dueLocal := time.Date(r.RenewalDueOn.Year(), r.RenewalDueOn.Month(), r.RenewalDueOn.Day(), 23, 59, 59, 0, chinaTime)
		daysLeft := int(math.Ceil(dueLocal.Sub(now).Hours() / 24))
		if daysLeft < -15 {
			continue
		}
		if rule, kw, ok := detectDormantSignal(r.FollowupNote); ok {
			addClue(dormantOpportunityClue{
				ID:                fmt.Sprintf("ren-upsell-%d", r.ID),
				SignalKind:        rule.kind,
				SignalLabel:       rule.label,
				Priority:          "high",
				Customer:          r.Customer,
				SourceType:        "renewal_note",
				SourceLabel:       fmt.Sprintf("续费回访 · 订单 #%d", r.ID),
				Excerpt:           trimExcerpt(r.FollowupNote, 90),
				TargetSystem:      strings.ToUpper(rule.target),
				MatchedPartners:   matchPartners(rule.target, rule.category),
				RecommendedAction: fmt.Sprintf("续费回访记录提及「%s」，可结合续签同步打包增购方案。", kw),
				DraftPrompt:       fmt.Sprintf("结合订单 #%d 的续费回访备注，帮我给「%s」草拟一份续签+「%s」增购沟通话术", r.ID, r.Customer, kw),
			})
		}
		if strings.TrimSpace(r.FollowupNote) == "" && daysLeft <= 30 {
			label := fmt.Sprintf("剩余 %d 天到期，尚无续费回访记录", daysLeft)
			if daysLeft < 0 {
				label = fmt.Sprintf("已超期 %d 天，尚无续费回访记录", -daysLeft)
			}
			addClue(dormantOpportunityClue{
				ID:                fmt.Sprintf("ren-risk-%d", r.ID),
				SignalKind:        "renewal_risk",
				SignalLabel:       "续费到期预警",
				Priority:          "high",
				Customer:          r.Customer,
				SourceType:        "renewal",
				SourceLabel:       fmt.Sprintf("直购订单 #%d · %s", r.ID, r.ProductName),
				Excerpt:           fmt.Sprintf("%s 到期日 %s（%s）", r.ProductName, r.RenewalDueOn.Format(time.DateOnly), label),
				MatchedPartners:   []dormantPartnerMatch{},
				RecommendedAction: "建议立即回访客户确认使用满意度与续费/增购意向。",
				DraftPrompt:       fmt.Sprintf("客户「%s」的 %s（订单 #%d）即将到期，帮我写一段自然得体的续费关怀与增购探询微信", r.Customer, r.ProductName, r.ID),
			})
		}
	}

	// 4. Scan open service tickets for integration / migration pain points.
	var tickets []struct {
		ID      uint64
		Subject string
		Detail  string
	}
	if err := s.db.WithContext(ctx).Table("pl_channel_service_tickets").
		Select("id, subject, detail").
		Where("reseller_id = ? AND status <> 'closed'", actor.OrganizationID).
		Order("created_at DESC, id DESC").Limit(30).Scan(&tickets).Error; err != nil {
		return report, err
	}
	for _, tk := range tickets {
		rule, kw, ok := detectDormantSignal(tk.Subject + " " + tk.Detail)
		if !ok {
			continue
		}
		partners := matchPartners(rule.target, rule.category)
		addClue(dormantOpportunityClue{
			ID:                fmt.Sprintf("tkt-%d", tk.ID),
			SignalKind:        rule.kind,
			SignalLabel:       rule.label,
			Priority:          "medium",
			Customer:          "渠道工单关联客户",
			SourceType:        "ticket",
			SourceLabel:       fmt.Sprintf("服务工单 #%d · %s", tk.ID, tk.Subject),
			Excerpt:           trimExcerpt(tk.Detail, 90),
			TargetSystem:      strings.ToUpper(rule.target),
			MatchedPartners:   partners,
			RecommendedAction: fmt.Sprintf("售后工单暴露「%s」痛点，可在解决工单后顺势推进实施/对接增值服务。", kw),
			DraftPrompt:       fmt.Sprintf("针对服务工单 #%d 提到的「%s」问题，帮我分析能否转化为增值对接服务并给出跟进建议", tk.ID, kw),
		})
	}

	// Sort high priority first.
	slices.SortStableFunc(report.Items, func(a, b dormantOpportunityClue) int {
		rank := func(p string) int {
			if p == "high" {
				return 0
			}
			return 1
		}
		return rank(a.Priority) - rank(b.Priority)
	})
	if len(report.Items) > 15 {
		report.Items = report.Items[:15]
	}
	if len(report.Items) == 0 {
		report.Summary = "暂未发现未登记的沉睡商机或 30 天内无跟进的续费风险，当前台账跟进良好。"
	} else {
		report.Summary = fmt.Sprintf("共扫描发现 %d 条高价值线索：跨系统对接 %d 条、增购扩容 %d 条、续费预警 %d 条。",
			len(report.Items), report.Counts["integration_upsell"], report.Counts["expansion_upsell"], report.Counts["renewal_risk"])
	}
	return report, nil
}

func (s server) dealerDormantOpportunities(c *gin.Context) {
	actor := principal(c)
	if !dealerAIAllowed(actor) {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	report, err := s.scanDormantOpportunities(c.Request.Context(), actor)
	retailRespond(c, report, err)
}

// --- 2. Owner-only AI Quote Margin Advisor ---

type quoteAdvisorTier struct {
	Key           string  `json:"key"`
	Label         string  `json:"label"`
	MarkupPercent float64 `json:"markup_percent"`
	SalesYuan     string  `json:"sales_yuan"`
	ProfitYuan    string  `json:"profit_yuan"`
	MarginPercent float64 `json:"margin_percent"`
	Pitch         string  `json:"pitch"`
}

type quoteAdvisorReport struct {
	ProjectID       string             `json:"project_id"`
	ProjectTitle    string             `json:"project_title"`
	ChannelCostYuan string             `json:"channel_cost_yuan"`
	Basis           string             `json:"basis"`
	HistorySamples  int                `json:"history_samples"`
	MarginMinPct    float64            `json:"margin_min_pct"`
	MarginMedianPct float64            `json:"margin_median_pct"`
	MarginMaxPct    float64            `json:"margin_max_pct"`
	SafetyFloorPct  float64            `json:"safety_floor_pct"`
	Tiers           []quoteAdvisorTier `json:"tiers"`
	Warnings        []string           `json:"warnings"`
}

func computeQuoteAdvisor(projectID, title, requirement string, channelCostCents uint64, historyMarkups []float64) quoteAdvisorReport {
	report := quoteAdvisorReport{
		ProjectID:       projectID,
		ProjectTitle:    title,
		ChannelCostYuan: yuan(channelCostCents),
		HistorySamples:  len(historyMarkups),
		SafetyFloorPct:  12.0,
		Warnings:        make([]string, 0),
	}
	var medianMarkup float64
	if len(historyMarkups) > 0 {
		sorted := slices.Clone(historyMarkups)
		sort.Float64s(sorted)
		report.Basis = "org_history"
		report.MarginMinPct = round1(markupToGrossMargin(sorted[0]))
		report.MarginMaxPct = round1(markupToGrossMargin(sorted[len(sorted)-1]))
		mid := len(sorted) / 2
		if len(sorted)%2 == 1 {
			medianMarkup = sorted[mid]
		} else {
			medianMarkup = (sorted[mid-1] + sorted[mid]) / 2
		}
		report.MarginMedianPct = round1(markupToGrossMargin(medianMarkup))
	} else {
		report.Basis = "industry_default"
		medianMarkup = 25.0
		report.MarginMinPct = 15.0
		report.MarginMedianPct = 20.0
		report.MarginMaxPct = 28.0
	}

	balanced := math.Max(18.0, math.Min(65.0, round1(medianMarkup)))
	conservative := math.Max(14.0, round1(balanced-7.0))
	premium := math.Min(85.0, round1(balanced+10.0))

	buildTier := func(key, label string, markup float64, pitch string) quoteAdvisorTier {
		salesCents := uint64(math.Round(float64(channelCostCents) * (1 + markup/100.0)))
		var profitCents uint64
		if salesCents > channelCostCents {
			profitCents = salesCents - channelCostCents
		}
		return quoteAdvisorTier{
			Key:           key,
			Label:         label,
			MarkupPercent: markup,
			SalesYuan:     yuan(salesCents),
			ProfitYuan:    yuan(profitCents),
			MarginPercent: round1(markupToGrossMargin(markup)),
			Pitch:         pitch,
		}
	}

	report.Tiers = []quoteAdvisorTier{
		buildTier("conservative", "稳健抢单档", conservative, "适合竞品比价激烈或首期切入型客户，优先锁定签约与后续续费/二开空间。"),
		buildTier("balanced", "均衡推荐档", balanced, "贴合本组织历史成交中位毛利，兼顾成单率与项目交付服务投入。"),
		buildTier("premium", "全包增值档", premium, "适合包含上线培训、数据整理与驻场护航的整包交付，预留充足实施缓冲。"),
	}

	upperReq := strings.ToUpper(requirement)
	if strings.Contains(upperReq, "MES") || strings.Contains(upperReq, "WMS") || strings.Contains(upperReq, "接口") || strings.Contains(upperReq, "二开") {
		report.Warnings = append(report.Warnings, "客户需求提及跨系统对接或二次开发，请确认对客报价单已单独列出接口/实施费用，避免吞噬软件毛利。")
	}
	if strings.Contains(upperReq, "迁移") || strings.Contains(upperReq, "培训") || strings.Contains(upperReq, "私有") {
		report.Warnings = append(report.Warnings, "需求涉及私有部署、数据迁移或专项培训，建议优先采用「均衡推荐档」或「全包增值档」并明确交付边界。")
	}
	if len(historyMarkups) > 0 && report.MarginMinPct < report.SafetyFloorPct {
		report.Warnings = append(report.Warnings, fmt.Sprintf("本组织历史最低毛利率曾触及 %.1f%%（低于 %.0f%% 安全线），本次报价请守住底线。", report.MarginMinPct, report.SafetyFloorPct))
	}
	return report
}

func markupToGrossMargin(markupPct float64) float64 {
	if markupPct <= 0 {
		return 0
	}
	return (markupPct / (100.0 + markupPct)) * 100.0
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

var errChannelQuoteRequired = errors.New("channel_quote_required")

func (s server) buildQuoteAdvisor(ctx context.Context, actor data.User, projectID uint64) (quoteAdvisorReport, error) {
	view, err := s.channel.Get(ctx, actor, projectID)
	if err != nil {
		return quoteAdvisorReport{}, err
	}
	var latestCost struct {
		TotalCents uint64
	}
	if s.db != nil {
		_ = s.db.WithContext(ctx).Table("pl_channel_quotes").
			Select("total_cents").
			Where("project_id = ? AND kind = 'channel'", projectID).
			Order("version DESC, id DESC").Limit(1).Scan(&latestCost).Error
	}
	if latestCost.TotalCents == 0 {
		return quoteAdvisorReport{}, errChannelQuoteRequired
	}

	var hist []struct {
		SaleCents uint64
		CostCents uint64
	}
	if s.db != nil {
		_ = s.db.WithContext(ctx).Table("pl_channel_orders AS o").
			Select("sale.total_cents AS sale_cents, cost.total_cents AS cost_cents").
			Joins("JOIN pl_channel_projects p ON p.id = o.project_id").
			Joins("JOIN pl_channel_quotes sale ON sale.id = o.sales_quote_id").
			Joins("JOIN pl_channel_quotes cost ON cost.id = o.channel_quote_id").
			Where("p.reseller_id = ? AND cost.total_cents > 0 AND sale.total_cents >= cost.total_cents", actor.OrganizationID).
			Order("o.created_at DESC").Limit(30).Scan(&hist).Error
	}
	markups := make([]float64, 0, len(hist))
	for _, h := range hist {
		markups = append(markups, float64(h.SaleCents-h.CostCents)*100.0/float64(h.CostCents))
	}
	reqText := ""
	if view.Requirement != nil {
		reqText = *view.Requirement
	}
	return computeQuoteAdvisor(strconv.FormatUint(projectID, 10), view.Title, reqText, latestCost.TotalCents, markups), nil
}

func (s server) dealerQuoteAdvisor(c *gin.Context) {
	actor := principal(c)
	if !canAccessResellerFinance(actor) {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	pid, err := strconv.ParseUint(strings.TrimSpace(c.Param("projectId")), 10, 64)
	if err != nil || pid == 0 {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	report, err := s.buildQuoteAdvisor(c.Request.Context(), actor, pid)
	if err != nil {
		if errors.Is(err, channel.ErrNotFound) {
			respond(c, http.StatusNotFound, "not_found", nil)
			return
		}
		if errors.Is(err, errChannelQuoteRequired) {
			respond(c, http.StatusConflict, "channel_quote_required", nil)
			return
		}
		retailRespond(c, nil, err)
		return
	}
	respond(c, http.StatusOK, "success", report)
}

// --- 3. Vendor Knowledge Health & Inquiry Gap Audit ---

type vendorProductHealth struct {
	ProductID     string   `json:"product_id"`
	Name          string   `json:"name"`
	Version       string   `json:"version"`
	Published     bool     `json:"published"`
	Score         int      `json:"score"`
	MissingFields []string `json:"missing_fields"`
	DraftPrompt   string   `json:"draft_prompt"`
}

type vendorInquiryGap struct {
	Topic        string `json:"topic"`
	InquiryCount int    `json:"inquiry_count"`
	Suggestion   string `json:"suggestion"`
	DraftPrompt  string `json:"draft_prompt"`
}

type vendorKnowledgeHealthReport struct {
	OverallScore      int                   `json:"overall_score"`
	TotalProducts     int                   `json:"total_products"`
	PublishedProducts int                   `json:"published_products"`
	CompleteProducts  int                   `json:"complete_products"`
	Products          []vendorProductHealth `json:"products"`
	TopGaps           []vendorInquiryGap    `json:"top_gaps"`
	Summary           string                `json:"summary"`
}

func (s server) buildVendorKnowledgeHealth(ctx context.Context, actor data.User) (vendorKnowledgeHealthReport, error) {
	report := vendorKnowledgeHealthReport{
		Products: make([]vendorProductHealth, 0),
		TopGaps:  make([]vendorInquiryGap, 0),
	}
	if s.db == nil {
		return report, nil
	}
	type prodRow struct {
		ID        uint64
		Name      string
		Version   string
		Published bool
		Knowledge catalog.Knowledge `gorm:"embedded;embeddedPrefix:knowledge_"`
	}
	var rows []prodRow
	err := s.db.WithContext(ctx).Table("pl_products").
		Select("pl_products.id, pl_products.name, pl_products.version, pl_products.published, k.category AS knowledge_category, k.modules AS knowledge_modules, k.deployment_modes AS knowledge_deployment_modes, k.license_minimum AS knowledge_license_minimum, k.license_maximum AS knowledge_license_maximum, k.sources AS knowledge_sources").
		Joins("LEFT JOIN pl_product_knowledge_profiles k ON k.product_id = pl_products.id").
		Where("pl_products.manufacturer_id = ?", actor.OrganizationID).
		Order("pl_products.id").Find(&rows).Error
	if err != nil {
		return report, err
	}

	knownModules := map[string]bool{}
	scoreSum := 0
	for _, r := range rows {
		report.TotalProducts++
		if r.Published {
			report.PublishedProducts++
		}
		missing := make([]string, 0)
		score := 0
		if strings.TrimSpace(r.Knowledge.Category) != "" {
			score += 15
		} else {
			missing = append(missing, "产品分类")
		}
		if len(r.Knowledge.Modules) > 0 {
			score += 30
			for _, m := range r.Knowledge.Modules {
				knownModules[strings.ToLower(strings.TrimSpace(m))] = true
			}
		} else {
			missing = append(missing, "支持模块清单")
		}
		if len(r.Knowledge.DeploymentModes) > 0 {
			score += 20
		} else {
			missing = append(missing, "部署方式")
		}
		if r.Knowledge.License.Minimum != nil && r.Knowledge.License.Maximum != nil {
			score += 15
		} else {
			missing = append(missing, "授权席位上下限")
		}
		if len(r.Knowledge.Sources) > 0 {
			score += 20
		} else {
			missing = append(missing, "可引用资料出处")
		}
		if score == 100 {
			report.CompleteProducts++
		}
		scoreSum += score
		pid := strconv.FormatUint(r.ID, 10)
		prompt := ""
		if len(missing) > 0 {
			prompt = fmt.Sprintf("帮我为产品 #%s（%s）补充产品匹配知识库，当前缺少：%s", pid, r.Name, strings.Join(missing, "、"))
		}
		report.Products = append(report.Products, vendorProductHealth{
			ProductID:     pid,
			Name:          r.Name,
			Version:       r.Version,
			Published:     r.Published,
			Score:         score,
			MissingFields: missing,
			DraftPrompt:   prompt,
		})
	}
	if report.TotalProducts > 0 {
		report.OverallScore = scoreSum / report.TotalProducts
	}

	// Scan recent inbound channel inquiries targeting this manufacturer for frequently asked topics not in knowledge profiles.
	var reqs []string
	_ = s.db.WithContext(ctx).Table("pl_channel_projects").
		Where("manufacturer_id = ?", actor.OrganizationID).
		Order("id DESC").Limit(50).Pluck("requirement", &reqs).Error

	topics := []string{"财务", "库存", "采购", "生产排程", "MES", "WMS", "私有部署", "云部署", "质检", "OA", "合同"}
	counts := map[string]int{}
	for _, req := range reqs {
		upper := strings.ToUpper(req)
		for _, topic := range topics {
			if strings.Contains(upper, strings.ToUpper(topic)) && !knownModules[strings.ToLower(topic)] {
				counts[topic]++
			}
		}
	}
	for topic, cnt := range counts {
		if cnt <= 0 {
			continue
		}
		report.TopGaps = append(report.TopGaps, vendorInquiryGap{
			Topic:        topic,
			InquiryCount: cnt,
			Suggestion:   fmt.Sprintf("近期有 %d 个渠道询价提及「%s」，但本厂知识库尚未明确标注，易在 AI 选型中被判为待确认或漏选。", cnt, topic),
			DraftPrompt:  fmt.Sprintf("近期渠道询价频繁问到「%s」，帮我把这项能力补充进对应产品的知识库资料中", topic),
		})
	}
	slices.SortStableFunc(report.TopGaps, func(a, b vendorInquiryGap) int {
		return b.InquiryCount - a.InquiryCount
	})
	if len(report.TopGaps) > 5 {
		report.TopGaps = report.TopGaps[:5]
	}
	report.Summary = fmt.Sprintf("本厂共 %d 款产品（完整度均分 %d/100，满分完整 %d 款），识别出 %d 项高频渠道询价知识库缺口。",
		report.TotalProducts, report.OverallScore, report.CompleteProducts, len(report.TopGaps))
	return report, nil
}

func (s server) vendorKnowledgeHealth(c *gin.Context) {
	report, err := s.buildVendorKnowledgeHealth(c.Request.Context(), principal(c))
	retailRespond(c, report, err)
}

// --- 4. Cross-Role Redacted Translator ---

var (
	reMobilePhone  = regexp.MustCompile(`(?:\+?86[-\s]?)?1[3-9]\d{9}`)
	reLandline     = regexp.MustCompile(`\b0\d{2,3}-?\d{7,8}\b`)
	reEmailAddr    = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	reCustomerCost = regexp.MustCompile(`(?:客户预算|对客预算|对客报价|报价底牌|心理价位|销售价|毛利|利润率?)\s*[:：约大概为是]?\s*[0-9.,万千百元¥%]+`)
	reVendorCost   = regexp.MustCompile(`(?:渠道底价|拿货价|代理商成本|渠道成本|返点|分佣|佣金比例?)\s*[:：约大概为是]?\s*[0-9.,万千百元¥%]+`)
)

func redactSensitiveChannelText(mode, raw string) (string, []string) {
	text := strings.TrimSpace(raw)
	redacted := make([]string, 0)
	apply := func(re *regexp.Regexp, tag, replacement string) {
		if re.MatchString(text) {
			redacted = append(redacted, tag)
			text = re.ReplaceAllString(text, replacement)
		}
	}
	if mode == "customer_to_vendor" {
		apply(reMobilePhone, "客户手机号", "[已脱敏联系方式]")
		apply(reLandline, "客户座机号", "[已脱敏联系方式]")
		apply(reEmailAddr, "客户邮箱", "[已脱敏邮箱]")
		apply(reCustomerCost, "客户预算/对客价敏感信息", "[已脱敏商业价格]")
	} else if mode == "vendor_to_customer" {
		apply(reVendorCost, "渠道底价/佣金敏感信息", "[已脱敏内部价格]")
	}
	return text, redacted
}

func deterministicRoleTranslate(mode, title, scrubbed string) (string, string) {
	lines := strings.Split(scrubbed, "\n")
	cleanLines := make([]string, 0, len(lines))
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln != "" {
			cleanLines = append(cleanLines, "- "+strings.TrimLeft(ln, "-•*· "))
		}
	}
	body := strings.Join(cleanLines, "\n")
	if body == "" {
		body = "- " + scrubbed
	}
	switch mode {
	case "customer_to_vendor":
		return "标准渠道技术询价摘要", fmt.Sprintf("【项目】%s\n【核心需求与技术条件（已脱敏）】\n%s\n\n【需原厂回复项】\n1. 推荐版本与对应模块匹配清单\n2. 授权席位档位与标准渠道底价\n3. 交付周期与报价有效期", fallbackText(title, "软件采购项目"), body)
	case "vendor_to_customer":
		return "客户视角方案价值说明", fmt.Sprintf("【项目】%s\n【方案亮点与交付说明】\n%s\n\n【上线保障】\n- 按约定交付周期完成环境部署、初始化配置与关键用户培训\n- 交付完成后支持逐项核对验收并转入持续售后支持", fallbackText(title, "数字化升级方案"), body)
	default:
		return "项目实施与交付验收说明", fmt.Sprintf("【项目】%s\n【已完成实施交付内容】\n%s\n\n【验收结论建议】\n系统环境部署、核心业务流程联调及关键用户操作培训已完成，具备正式验收上线条件，请客户核验确认。", fallbackText(title, "软件实施项目"), body)
	}
}

func (s server) translateRoleDocument(c *gin.Context) {
	actor := principal(c)
	if actor.Organization.Kind != data.Reseller {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	var input struct {
		Mode     string                   `json:"mode"`
		Title    string                   `json:"title"`
		Text     string                   `json:"text"`
		Provider *ai.WorkspaceModelConfig `json:"provider,omitempty"`
	}
	if !decodeWithLimit(c, &input, 32<<10) {
		return
	}
	mode := strings.TrimSpace(input.Mode)
	raw := strings.TrimSpace(input.Text)
	if raw == "" || len([]rune(raw)) > 4000 {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	switch mode {
	case "customer_to_vendor", "vendor_to_customer":
		if !dealerAIAllowed(actor) {
			respond(c, http.StatusForbidden, "forbidden", nil)
			return
		}
	case "engineer_acceptance_report":
		// Allowed for OWNER, CONSULTANT, and ENGINEER.
	default:
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}

	scrubbed, redacted := redactSensitiveChannelText(mode, raw)
	docTitle, fallbackDoc := deterministicRoleTranslate(mode, strings.TrimSpace(input.Title), scrubbed)

	// Enhance via configured LLM (MaaS / DeepSeek / custom provider) when available;
	// always re-run deterministic redaction on output so sensitive data can never leak.
	usedModel := false
	finalText := fallbackDoc
	if parser, ok := s.workspaceModel(c, input.Provider); ok {
		if chatter, ok := parser.(interface {
			ChatWorkspace(context.Context, string, []ai.ChatMessage) (ai.ChatResponse, error)
		}); ok {
			var prompt string
			switch mode {
			case "customer_to_vendor":
				prompt = "请把以下已脱敏的客户需求整理成发给软件厂商的【标准技术询价摘要】（结构化列出业务场景、核心模块、部署与席位要求、需厂商确认项）。严禁包含任何客户联系方式或对客预算售价，直接输出可直接发送的正文：\n\n" + scrubbed
			case "vendor_to_customer":
				prompt = "请把以下厂商技术/方案参数改写成面向甲方企业客户的【业务价值与实施里程碑说明】，通俗专业、突出业务收益与交付保障，严禁出现任何渠道底价、拿货价或佣金字样，直接输出正文：\n\n" + scrubbed
			case "engineer_acceptance_report":
				prompt = "请把以下实施工程师现场调试记录整理成规范、简洁、专业的【项目实施与交付验收说明】（含已完成交付项、联调培训情况、验收建议），直接输出正文：\n\n" + scrubbed
			}
			res, err := chatter.ChatWorkspace(c.Request.Context(), "当前任务：跨角色专业文档转译，只输出高质量中文正文。", []ai.ChatMessage{{Role: "user", Content: prompt}})
			if err == nil && strings.TrimSpace(res.Reply) != "" {
				cleaned, postRedacted := redactSensitiveChannelText(mode, res.Reply)
				finalText = cleaned
				for _, item := range postRedacted {
					if !slices.Contains(redacted, item) {
						redacted = append(redacted, item)
					}
				}
				usedModel = true
			}
		}
	}

	respond(c, http.StatusOK, "success", gin.H{
		"mode":           mode,
		"title":          docTitle,
		"content":        finalText,
		"redacted_items": redacted,
		"used_model":     usedModel,
	})
}

// --- 5. Table Studio AI Copilot (Role-Scoped Formula Sheet Generator) ---

type tableAssistColumn struct {
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

type tableAssistSheet struct {
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Columns     []tableAssistColumn `json:"columns"`
	Records     [][]string          `json:"records"`
	Summary     string              `json:"summary"`
}

func inferTableAssistPreset(prompt, preset string) string {
	if preset != "" && preset != "auto" {
		return preset
	}
	p := strings.TrimSpace(prompt)
	switch {
	case strings.Contains(p, "项目") || strings.Contains(p, "阶段") || strings.Contains(p, "进度"):
		return "projects_by_stage"
	case strings.Contains(p, "客户") && (strings.Contains(p, "订单") || strings.Contains(p, "金额") || strings.Contains(p, "对账")):
		return "orders_by_customer"
	case strings.Contains(p, "续费") || strings.Contains(p, "到期"):
		return "renewals_summary"
	default:
		return "orders_by_vendor"
	}
}

func buildVendorOrderSummarySheet(records []businessRecord, includeFinance bool) tableAssistSheet {
	type agg struct {
		count      int
		amount     float64
		cost       float64
		commission float64
	}
	groups := map[string]*agg{}
	for _, r := range records {
		vendor := strings.TrimSpace(r["manufacturer"])
		if vendor == "" {
			vendor = "未指定厂商"
		}
		g := groups[vendor]
		if g == nil {
			g = &agg{}
			groups[vendor] = g
		}
		g.count++
		if v, err := strconv.ParseFloat(r["amount"], 64); err == nil {
			g.amount += v
		}
		if includeFinance {
			if v, err := strconv.ParseFloat(r["cost"], 64); err == nil {
				g.cost += v
			}
			if v, err := strconv.ParseFloat(r["commission"], 64); err == nil {
				g.commission += v
			}
		}
	}
	names := make([]string, 0, len(groups))
	for k := range groups {
		names = append(names, k)
	}
	sort.Strings(names)

	cols := []tableAssistColumn{
		{Label: "软件厂商", Kind: "text"},
		{Label: "订单笔数", Kind: "number"},
		{Label: "订单总额（元）", Kind: "number"},
	}
	if includeFinance {
		cols = append(cols,
			tableAssistColumn{Label: "渠道成本（元）", Kind: "number"},
			tableAssistColumn{Label: "应计佣金（元）", Kind: "number"},
			tableAssistColumn{Label: "预估净收益（元）", Kind: "auto"},
		)
	}
	rows := make([][]string, 0, len(names)+1)
	for i, name := range names {
		g := groups[name]
		rowIdx := i + 1 // 1-based data row index in DataGrid (A1 is row 0)
		row := []string{name, strconv.Itoa(g.count), fmt.Sprintf("%.2f", g.amount)}
		if includeFinance {
			row = append(row,
				fmt.Sprintf("%.2f", g.cost),
				fmt.Sprintf("%.2f", g.commission),
				fmt.Sprintf("=C%d-D%d+E%d", rowIdx, rowIdx, rowIdx),
			)
		}
		rows = append(rows, row)
	}
	if len(names) > 0 {
		last := len(names)
		totalRow := []string{"合计", fmt.Sprintf("=SUM(B1:B%d)", last), fmt.Sprintf("=SUM(C1:C%d)", last)}
		if includeFinance {
			totalRow = append(totalRow,
				fmt.Sprintf("=SUM(D1:D%d)", last),
				fmt.Sprintf("=SUM(E1:E%d)", last),
				fmt.Sprintf("=SUM(F1:F%d)", last),
			)
		}
		rows = append(rows, totalRow)
	}
	today := time.Now().In(chinaTime).Format(time.DateOnly)
	desc := "按软件厂商自动汇总订单规模并生成实时公式（销售顾问视图已隐藏成本与佣金）。"
	if includeFinance {
		desc = "按软件厂商自动汇总订单额、渠道成本、直购佣金及净收益公式，可直接盖章导出 Excel。"
	}
	return tableAssistSheet{
		Name:        "按厂商经营对账汇总-" + today,
		Description: desc,
		Columns:     cols,
		Records:     rows,
		Summary:     fmt.Sprintf("已按 %d 家软件厂商聚合 %d 笔订单，并自动植入 SUM / 净收益公式。", len(names), len(records)),
	}
}

func buildCustomerOrderSummarySheet(records []businessRecord, includeFinance bool) tableAssistSheet {
	type agg struct {
		count      int
		amount     float64
		cost       float64
		commission float64
	}
	groups := map[string]*agg{}
	for _, r := range records {
		cust := strings.TrimSpace(r["customer"])
		if cust == "" {
			cust = "未命名客户"
		}
		g := groups[cust]
		if g == nil {
			g = &agg{}
			groups[cust] = g
		}
		g.count++
		if v, err := strconv.ParseFloat(r["amount"], 64); err == nil {
			g.amount += v
		}
		if includeFinance {
			if v, err := strconv.ParseFloat(r["cost"], 64); err == nil {
				g.cost += v
			}
			if v, err := strconv.ParseFloat(r["commission"], 64); err == nil {
				g.commission += v
			}
		}
	}
	names := make([]string, 0, len(groups))
	for k := range groups {
		names = append(names, k)
	}
	sort.Strings(names)

	cols := []tableAssistColumn{
		{Label: "客户名称", Kind: "text"},
		{Label: "订单笔数", Kind: "number"},
		{Label: "成交总额（元）", Kind: "number"},
	}
	if includeFinance {
		cols = append(cols,
			tableAssistColumn{Label: "渠道成本（元）", Kind: "number"},
			tableAssistColumn{Label: "直购佣金（元）", Kind: "number"},
			tableAssistColumn{Label: "预估净收益（元）", Kind: "auto"},
		)
	}
	rows := make([][]string, 0, len(names)+1)
	for i, name := range names {
		g := groups[name]
		rowIdx := i + 1
		row := []string{name, strconv.Itoa(g.count), fmt.Sprintf("%.2f", g.amount)}
		if includeFinance {
			row = append(row, fmt.Sprintf("%.2f", g.cost), fmt.Sprintf("%.2f", g.commission), fmt.Sprintf("=C%d-D%d+E%d", rowIdx, rowIdx, rowIdx))
		}
		rows = append(rows, row)
	}
	if len(names) > 0 {
		last := len(names)
		totalRow := []string{"合计", fmt.Sprintf("=SUM(B1:B%d)", last), fmt.Sprintf("=SUM(C1:C%d)", last)}
		if includeFinance {
			totalRow = append(totalRow, fmt.Sprintf("=SUM(D1:D%d)", last), fmt.Sprintf("=SUM(E1:E%d)", last), fmt.Sprintf("=SUM(F1:F%d)", last))
		}
		rows = append(rows, totalRow)
	}
	today := time.Now().In(chinaTime).Format(time.DateOnly)
	return tableAssistSheet{
		Name:        "按客户成交对账汇总-" + today,
		Description: "按客户汇总项目采购与直购订单金额并自动植入合计公式。",
		Columns:     cols,
		Records:     rows,
		Summary:     fmt.Sprintf("已按 %d 家客户聚合 %d 笔订单，生成带公式对账表。", len(names), len(records)),
	}
}

func buildProjectStageSummarySheet(records []businessRecord) tableAssistSheet {
	type agg struct {
		count     int
		customers []string
	}
	groups := map[string]*agg{}
	for _, r := range records {
		stage := strings.TrimSpace(r["status"])
		if stage == "" {
			stage = "进行中"
		}
		g := groups[stage]
		if g == nil {
			g = &agg{}
			groups[stage] = g
		}
		g.count++
		if cust := strings.TrimSpace(r["customer"]); cust != "" && !slices.Contains(g.customers, cust) && len(g.customers) < 5 {
			g.customers = append(g.customers, cust)
		}
	}
	stages := make([]string, 0, len(groups))
	for k := range groups {
		stages = append(stages, k)
	}
	sort.Strings(stages)
	rows := make([][]string, 0, len(stages)+1)
	for _, st := range stages {
		g := groups[st]
		rows = append(rows, []string{st, strconv.Itoa(g.count), strings.Join(g.customers, "、")})
	}
	if len(stages) > 0 {
		rows = append(rows, []string{"合计", fmt.Sprintf("=SUM(B1:B%d)", len(stages)), fmt.Sprintf("共 %d 个项目阶段", len(stages))})
	}
	today := time.Now().In(chinaTime).Format(time.DateOnly)
	return tableAssistSheet{
		Name:        "客户项目阶段统计-" + today,
		Description: "按项目阶段自动汇总在途与已验收项目数，支持直接盖章导出或分发跟进。",
		Columns: []tableAssistColumn{
			{Label: "项目阶段", Kind: "text"},
			{Label: "项目数量", Kind: "number"},
			{Label: "涉及客户示例", Kind: "text"},
		},
		Records: rows,
		Summary: fmt.Sprintf("已汇总 %d 个协作项目，按 %d 个阶段生成带合计公式统计表。", len(records), len(stages)),
	}
}

func (s server) loadAllBusinessRecords(ctx context.Context, actor data.User, source string) ([]businessRecord, error) {
	prefixes := []byte{'p'}
	if source == "orders" {
		prefixes = []byte{'c', 'r'}
	}
	finance := canAccessResellerFinance(actor)
	items := make([]businessRecord, 0, 64)
	for _, prefix := range prefixes {
		q, id := businessQuery(s.db.WithContext(ctx), actor, prefix)
		var rows []businessRow
		if err := q.Order(id).Limit(500).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			items = append(items, row.record(prefix, finance))
		}
	}
	return items, nil
}

func (s server) tableStudioAssist(c *gin.Context) {
	actor := principal(c)
	if actor.Organization.Kind != data.Reseller {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	var input struct {
		Preset string `json:"preset"`
		Prompt string `json:"prompt"`
	}
	if !decodeWithLimit(c, &input, 16<<10) {
		return
	}
	preset := inferTableAssistPreset(input.Prompt, strings.TrimSpace(input.Preset))
	role := actor.EffectiveRole()
	if role == data.RoleEngineer && preset != "projects_by_stage" {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}

	var sheet tableAssistSheet
	switch preset {
	case "projects_by_stage":
		records, err := s.loadAllBusinessRecords(c.Request.Context(), actor, "projects")
		if err != nil {
			retailRespond(c, nil, err)
			return
		}
		sheet = buildProjectStageSummarySheet(records)
	case "orders_by_customer":
		records, err := s.loadAllBusinessRecords(c.Request.Context(), actor, "orders")
		if err != nil {
			retailRespond(c, nil, err)
			return
		}
		sheet = buildCustomerOrderSummarySheet(records, canAccessResellerFinance(actor))
	case "orders_by_vendor":
		records, err := s.loadAllBusinessRecords(c.Request.Context(), actor, "orders")
		if err != nil {
			retailRespond(c, nil, err)
			return
		}
		sheet = buildVendorOrderSummarySheet(records, canAccessResellerFinance(actor))
	case "renewals_summary":
		if role == data.RoleEngineer {
			respond(c, http.StatusForbidden, "forbidden", nil)
			return
		}
		var rows []struct {
			ID           uint64
			Customer     string
			ProductName  string
			RenewalDueOn *time.Time
			Note         string
		}
		if err := s.db.WithContext(c.Request.Context()).Table("pl_retail_orders AS o").
			Select("o.id, c.name AS customer, o.product_name, o.renewal_due_on, COALESCE(n.note, '') AS note").
			Joins("JOIN pl_organizations c ON c.id = o.customer_id").
			Joins("LEFT JOIN pl_dealer_renewal_notes n ON n.order_id = o.id").
			Where("o.reseller_id = ? AND o.renewal_due_on IS NOT NULL AND o.status <> 'declined'", actor.OrganizationID).
			Order("o.renewal_due_on ASC, o.id ASC").Limit(200).Scan(&rows).Error; err != nil {
			retailRespond(c, nil, err)
			return
		}
		now := time.Now().In(chinaTime)
		recs := make([][]string, 0, len(rows))
		for _, r := range rows {
			exp := ""
			days := ""
			if r.RenewalDueOn != nil {
				exp = r.RenewalDueOn.Format(time.DateOnly)
				dueLocal := time.Date(r.RenewalDueOn.Year(), r.RenewalDueOn.Month(), r.RenewalDueOn.Day(), 23, 59, 59, 0, chinaTime)
				days = strconv.Itoa(int(math.Ceil(dueLocal.Sub(now).Hours() / 24)))
			}
			recs = append(recs, []string{strconv.FormatUint(r.ID, 10), r.Customer, r.ProductName, exp, days, r.Note})
		}
		sheet = tableAssistSheet{
			Name:        "年度授权续费跟进汇总-" + now.Format(time.DateOnly),
			Description: "按到期日升序汇总全部年度授权客户及剩余天数，便于安排回访与盖章发函。",
			Columns: []tableAssistColumn{
				{Label: "订单号", Kind: "text"},
				{Label: "客户名称", Kind: "text"},
				{Label: "软件产品", Kind: "text"},
				{Label: "到期日期", Kind: "date"},
				{Label: "剩余天数", Kind: "number"},
				{Label: "回访备注", Kind: "text"},
			},
			Records: recs,
			Summary: fmt.Sprintf("已汇总 %d 笔年度授权记录并按到期日排序。", len(recs)),
		}
	default:
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	respond(c, http.StatusOK, "success", sheet)
}

func fallbackText(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}

// Tool text formatters for the 3-role AI Agents.

func (s server) toolScanDormantOpportunities(ctx context.Context, actor data.User) (string, error) {
	report, err := s.scanDormantOpportunities(ctx, actor)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", report.Summary)
	for i, item := range report.Items {
		fmt.Fprintf(&b, "%d. [%s][%s] 客户：%s | 来源：%s | 摘要：%s | 建议：%s",
			i+1, item.SignalLabel, item.Priority, item.Customer, item.SourceLabel, item.Excerpt, item.RecommendedAction)
		if len(item.MatchedPartners) > 0 {
			fmt.Fprintf(&b, " | 可引荐伙伴：%s（引荐人 %s）", item.MatchedPartners[0].Name, item.MatchedPartners[0].Owner)
		}
		b.WriteByte('\n')
	}
	return b.String(), nil
}

func (s server) toolAnalyzeQuoteMargin(ctx context.Context, actor data.User, projectID string) (string, error) {
	if !canAccessResellerFinance(actor) {
		return "当前岗位无权查看渠道成本与毛利分析。", nil
	}
	clean := strings.TrimPrefix(strings.TrimSpace(projectID), "#")
	pid, err := strconv.ParseUint(clean, 10, 64)
	if err != nil || pid == 0 {
		return "请提供有效的项目编号。", nil
	}
	report, err := s.buildQuoteAdvisor(ctx, actor, pid)
	if err != nil {
		if errors.Is(err, errChannelQuoteRequired) {
			return "该项目尚未收到厂商有效渠道底价，无法测算对客毛利。", nil
		}
		return "未找到该项目或无权访问。", nil
	}
	raw, _ := json.Marshal(report)
	return string(raw), nil
}

func (s server) toolVendorKnowledgeHealth(ctx context.Context, actor data.User) (string, error) {
	report, err := s.buildVendorKnowledgeHealth(ctx, actor)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", report.Summary)
	for _, p := range report.Products {
		if len(p.MissingFields) > 0 {
			fmt.Fprintf(&b, "- 产品 #%s %s（完整度 %d/100）：缺少 %s\n", p.ProductID, p.Name, p.Score, strings.Join(p.MissingFields, "、"))
		}
	}
	for _, g := range report.TopGaps {
		fmt.Fprintf(&b, "- 高频询价缺口「%s」（近期 %d 次询价提及）：%s\n", g.Topic, g.InquiryCount, g.Suggestion)
	}
	return b.String(), nil
}
