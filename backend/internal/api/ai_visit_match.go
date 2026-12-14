package api

import (
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/channel"
)

type visitPartnerHit struct {
	PartnerID    string   `json:"partner_id"`
	Name         string   `json:"name"`
	Owner        string   `json:"owner"`
	Category     string   `json:"category"`
	CategoryText string   `json:"category_label"`
	Evidence     string   `json:"evidence"`
	MatchedTerms []string `json:"matched_terms"`
	Score        int      `json:"score"`
}

type analyzedVisitMatch struct {
	VisitID       string            `json:"visit_id"`
	VisitedAt     string            `json:"visited_at"`
	CustomerKey   string            `json:"customer_key"`
	CustomerName  string            `json:"customer_name"`
	ProjectID     string            `json:"project_id"`
	ProjectTitle  string            `json:"project_title"`
	OpportunityID string            `json:"opportunity_id"`
	Text          string            `json:"text"`
	Additional    string            `json:"additional"`
	Matches       []visitPartnerHit `json:"matches"`
}

var (
	visitASCIIWordRe = regexp.MustCompile(`[a-zA-Z0-9+_-]{2,20}`)
	visitZhStopWords = map[string]bool{
		"公司": true, "有限": true, "科技": true, "团队": true, "客户": true, "系统": true,
		"项目": true, "我们": true, "他们": true, "可以": true, "需要": true, "一个": true,
		"合作": true, "案例": true, "支持": true, "服务": true, "能力": true, "需求": true,
		"进行": true, "负责": true, "相关": true, "其他": true, "目前": true, "已经": true,
		"没有": true, "希望": true, "打算": true, "提供": true, "企业": true, "软件": true,
	}
	visitDomainTerms = []string{
		"接口", "对接", "连接器", "插件", "迁移", "培训", "二次开发", "定制开发", "开发",
		"条码", "扫码", "报工", "排程", "仓储", "库存", "财务", "审批", "钉钉", "企微",
		"企业微信", "飞书", "小程序", "微信", "公众号", "商城", "电商", "发票", "税控",
		"金蝶", "用友", "畅捷通", "管家婆", "浪潮", "泛微", "致远", "物联网", "看板", "报表",
		"大屏", "单点登录", "权限", "同步", "集成", "数据清洗", "数据迁移", "实施",
	}
)

func extractMatchTerms(raw string) []string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	add := func(term string) {
		t := strings.TrimSpace(term)
		if t == "" || seen[t] || visitZhStopWords[t] {
			return
		}
		seen[t] = true
		out = append(out, t)
	}
	for _, m := range visitASCIIWordRe.FindAllString(lower, -1) {
		if len(m) >= 2 && m != "other" && m != "none" {
			add(m)
		}
	}
	for _, term := range visitDomainTerms {
		if strings.Contains(lower, term) {
			add(term)
		}
	}
	return out
}

func matchVisitAgainstPartners(visit channel.VisitView, desk channel.OpportunityDesk, projectTitles map[string]string) analyzedVisitMatch {
	content := strings.TrimSpace(visit.Text + " " + visit.Additional + " " + visit.Main)
	contentLower := strings.ToLower(content)
	visitTerms := extractMatchTerms(content)
	visitTermSet := make(map[string]bool, len(visitTerms))
	for _, t := range visitTerms {
		visitTermSet[t] = true
	}

	hits := make([]visitPartnerHit, 0)
	for _, partner := range desk.Partners {
		partnerRaw := strings.Join([]string{
			partner.Name,
			capabilityLabels[partner.Category],
			partner.Source,
			partner.Target,
			partner.Evidence,
		}, " ")
		partnerLower := strings.ToLower(partnerRaw)
		partnerTerms := extractMatchTerms(partnerRaw)

		matched := make([]string, 0)
		score := 0
		for _, pt := range partnerTerms {
			if visitTermSet[pt] || (len(pt) >= 2 && strings.Contains(contentLower, pt)) {
				matched = append(matched, strings.ToUpper(pt))
				if len(pt) <= 4 && visitASCIIWordRe.MatchString(pt) {
					score += 6 // High-signal tech/system keyword like ID, API, MES, WMS, ERP
				} else {
					score += 4
				}
			}
		}
		// Also check direct partner system tags against visit text.
		for _, sys := range []string{partner.Source, partner.Target} {
			s := strings.ToLower(strings.TrimSpace(sys))
			if s != "" && s != "other" && strings.Contains(contentLower, s) {
				upper := strings.ToUpper(s)
				if !slices.Contains(matched, upper) {
					matched = append(matched, upper)
					score += 6
				}
			}
		}
		// Check if any visit alphanumeric token (e.g. "id", "api") appears in partner text.
		for _, vt := range visitTerms {
			if strings.Contains(partnerLower, vt) {
				label := vt
				if visitASCIIWordRe.MatchString(vt) {
					label = strings.ToUpper(vt)
				}
				if !slices.Contains(matched, label) {
					matched = append(matched, label)
					score += 5
				}
			}
		}

		if score > 0 && len(matched) > 0 {
			hits = append(hits, visitPartnerHit{
				PartnerID:    partner.IDString(),
				Name:         partner.Name,
				Owner:        partner.Owner,
				Category:     partner.Category,
				CategoryText: fallbackText(capabilityLabels[partner.Category], partner.Category),
				Evidence:     partner.Evidence,
				MatchedTerms: matched,
				Score:        score,
			})
		}
	}

	slices.SortStableFunc(hits, func(a, b visitPartnerHit) int {
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		return strings.Compare(a.Name, b.Name)
	})

	visitedAt := strings.TrimSpace(visit.VisitedAt)
	if visitedAt == "" && !visit.UpdatedAt.IsZero() {
		visitedAt = visit.UpdatedAt.In(chinaTime).Format("2006-01-02 15:04")
	}

	return analyzedVisitMatch{
		VisitID:       visit.ID,
		VisitedAt:     visitedAt,
		CustomerKey:   visit.CustomerKey,
		CustomerName:  visit.CustomerName,
		ProjectID:     visit.ProjectID,
		ProjectTitle:  projectTitles[visit.ProjectID],
		OpportunityID: visit.OpportunityID,
		Text:          visit.Text,
		Additional:    visit.Additional,
		Matches:       hits,
	}
}

func (s server) dealerVisitOpportunityMatches(c *gin.Context) {
	actor := principal(c)
	if !dealerAIAllowed(actor) {
		respond(c, http.StatusForbidden, "forbidden", nil)
		return
	}
	ctx := c.Request.Context()
	visits, err := s.channel.Visits(ctx, actor)
	if err != nil {
		respond(c, http.StatusServiceUnavailable, "dependencies_unavailable", nil)
		return
	}
	desk, err := s.channel.Desk(ctx, actor)
	if err != nil {
		respond(c, http.StatusServiceUnavailable, "dependencies_unavailable", nil)
		return
	}
	projectTitles := make(map[string]string)
	if page, _, err := s.channel.ProjectReport(ctx, actor, ""); err == nil {
		for _, p := range page.Items {
			projectTitles[p.ID] = p.Title
		}
	}

	keyword := strings.ToLower(strings.TrimSpace(c.Query("q")))
	kwTerms := extractMatchTerms(keyword)
	results := make([]analyzedVisitMatch, 0, len(visits))
	matchedCount := 0
	for _, v := range visits {
		item := matchVisitAgainstPartners(v, desk, projectTitles)
		if keyword != "" {
			hay := strings.ToLower(item.CustomerName + " " + item.ProjectTitle + " " + item.Text + " " + item.Additional + " " + item.VisitedAt)
			for _, hit := range item.Matches {
				hay += " " + strings.ToLower(hit.Name+" "+hit.Owner+" "+hit.Evidence+" "+strings.Join(hit.MatchedTerms, " "))
			}
			hitKw := strings.Contains(hay, keyword)
			if !hitKw && len(kwTerms) > 0 {
				hitKw = true
				for _, t := range kwTerms {
					if !strings.Contains(hay, t) {
						hitKw = false
						break
					}
				}
			}
			if !hitKw {
				continue
			}
		}
		if len(item.Matches) > 0 {
			matchedCount++
		}
		results = append(results, item)
	}

	respond(c, http.StatusOK, "success", gin.H{
		"visits":        results,
		"total_visits":  len(results),
		"matched_count": matchedCount,
		"partner_count": len(desk.Partners),
	})
}
