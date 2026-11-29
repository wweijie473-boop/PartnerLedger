package api

import (
	"encoding/json"
	"testing"

	"github.com/wweijie473-boop/PartnerLedger/backend/internal/channel"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
)

func TestResellerRoleRedactionAndPermissions(t *testing.T) {
	rawJSON := `{
		"id":"101",
		"title":"T+Cloud 升级项目",
		"stage":"channel_quoted",
		"stageLabel":"渠道已报价",
		"revision":3,
		"isTodo":true,
		"nextStep":"发送对客报价",
		"actions":["salesQuote","reviseChannel","requestInfo","implement"],
		"channelQuotes":[{"id":"CQ-1","version":1,"status":"active","total":"32000.00","validUntil":"2099-12-31","deliveryDays":10,"lines":[]}],
		"salesQuotes":[{"id":"SQ-1","version":1,"status":"active","total":"42000.00","validUntil":"2099-12-31","deliveryDays":12,"lines":[]}],
		"order":{"id":"SO-1","channelQuoteId":"CQ-1","salesQuoteId":"SQ-1"},
		"timeline":[]
	}`

	makeView := func() channel.View {
		var v channel.View
		if err := json.Unmarshal([]byte(rawJSON), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	owner := data.User{Organization: data.Organization{Kind: data.Reseller}, MemberRole: data.RoleOwner}
	consultant := data.User{Organization: data.Organization{Kind: data.Reseller}, MemberRole: data.RoleConsultant}
	engineer := data.User{Organization: data.Organization{Kind: data.Reseller}, MemberRole: data.RoleEngineer}

	vOwner := makeView()
	redactProjectView(owner, &vOwner)
	if vOwner.Channel == nil || vOwner.Order.ChannelQuoteID != "CQ-1" {
		t.Fatalf("owner must retain channel quotes and channelQuoteId")
	}

	vConsultant := makeView()
	redactProjectView(consultant, &vConsultant)
	if vConsultant.Channel != nil || vConsultant.Order.ChannelQuoteID != "" {
		t.Fatalf("consultant must not see upstream channel quotes")
	}
	if vConsultant.Sales == nil {
		t.Fatalf("consultant should still see customer-facing salesQuotes")
	}
	for _, act := range vConsultant.Actions {
		if act == "salesQuote" || act == "reviseChannel" {
			t.Fatalf("consultant must not retain pricing/channel revision actions, got %v", vConsultant.Actions)
		}
	}

	vEngineer := makeView()
	redactProjectView(engineer, &vEngineer)
	if vEngineer.Channel != nil || vEngineer.Sales != nil {
		t.Fatalf("engineer must not see either channel or sales quotes")
	}
	if len(vEngineer.Actions) != 1 || vEngineer.Actions[0] != "implement" {
		t.Fatalf("engineer should only retain implement action, got %v", vEngineer.Actions)
	}
}

func TestEventHubSubscribeAndBroadcast(t *testing.T) {
	hub := newEventHub()
	sub, unsub := hub.subscribe(237)
	defer unsub()

	hub.broadcastLocal(workspaceEvent{
		ID:          "ev-1",
		Kind:        "project",
		Summary:     "代理商已提交新的渠道询价单",
		SourceOrgID: 236,
		OrgIDs:      []uint64{236, 237},
	})

	select {
	case got := <-sub:
		if got.Summary != "代理商已提交新的渠道询价单" {
			t.Fatalf("unexpected summary: %q", got.Summary)
		}
	default:
		t.Fatal("expected subscriber for org 237 to receive event")
	}
}
