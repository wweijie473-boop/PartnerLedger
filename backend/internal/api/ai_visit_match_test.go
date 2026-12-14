package api

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/wweijie473-boop/PartnerLedger/backend/internal/channel"
)

func TestExtractMatchTermsAndVisitPartnerMatching(t *testing.T) {
	terms := extractMatchTerms("客户当场说需要开发一个 ID 接口对接 ERP 与 MES")
	for _, want := range []string{"id", "erp", "mes", "接口", "对接"} {
		if !slices.Contains(terms, want) {
			t.Fatalf("expected term %q in %v", want, terms)
		}
	}

	// Build a minimal desk via JSON unmarshal so unexported channelPartner fields are populated cleanly.
	var desk channel.OpportunityDesk
	deskJSON := `{
		"partners": [
			{"id":"11","name":"津云接口科技有限公司","owner":"王经理","category":"integration","source":"erp","target":"other","evidence":"擅长开发各类 ID 接口和 API 对接，有两家制造厂案例"},
			{"id":"12","name":"明远财税培训中心","owner":"赵老师","category":"training","source":"oa","target":"","evidence":"专注办公软件培训"}
		],
		"items": [],
		"gaps": [],
		"reverseMatches": [],
		"tasks": []
	}`
	if err := json.Unmarshal([]byte(deskJSON), &desk); err != nil {
		t.Fatalf("unmarshal desk fixture: %v", err)
	}

	visit := channel.VisitView{
		ID: "7",
		VisitDraft: channel.VisitDraft{
			VisitedAt:    "2026-12-14 14:30",
			CustomerKey:  "o5",
			CustomerName: "丹丹",
			Text:         "客户当场说需要开发一个 ID 接口，咱们标准软件里没有。",
		},
	}

	res := matchVisitAgainstPartners(visit, desk, map[string]string{})
	if res.CustomerName != "丹丹" || res.VisitedAt != "2026-12-14 14:30" {
		t.Fatalf("unexpected visit metadata: %+v", res)
	}
	if len(res.Matches) != 1 || res.Matches[0].Name != "津云接口科技有限公司" {
		t.Fatalf("expected exactly 津云接口科技有限公司 to match, got %+v", res.Matches)
	}
	if !slices.Contains(res.Matches[0].MatchedTerms, "ID") || !slices.Contains(res.Matches[0].MatchedTerms, "接口") {
		t.Fatalf("expected ID and 接口 in matched terms, got %v", res.Matches[0].MatchedTerms)
	}
}
