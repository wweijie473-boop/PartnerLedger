package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/wweijie473-boop/PartnerLedger/backend/internal/channel"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
	"gorm.io/gorm"
)

func testAIReports(t *testing.T, db *gorm.DB, request func(string, string, string, string, int, any), customer, id string, dealerID, otherID, customerID, makerID uint64) {
	t.Helper()
	ctx := t.Context()
	svc := server{db: db, channel: channel.New(db)}
	member := func(org uint64, kind, role string) data.User {
		return data.User{OrganizationID: org, Organization: data.Organization{ID: org, Kind: kind}, MemberRole: role}
	}
	owner := member(dealerID, data.Reseller, data.RoleOwner)
	consultant := member(dealerID, data.Reseller, data.RoleConsultant)
	engineer := member(dealerID, data.Reseller, data.RoleEngineer)
	outside := member(otherID, data.Reseller, data.RoleOwner)
	vendor := member(makerID, data.Manufacturer, data.RoleOwner)
	client := member(customerID, data.Customer, data.RoleOwner)
	report := func(actor data.User, tool, args string) string {
		t.Helper()
		text, _, _, err := svc.executeDealerReadTool(ctx, actor, tool, []byte(args))
		if err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		return text
	}
	detail := fmt.Sprintf(`{"project_id":%q}`, id)
	if !strings.Contains(report(owner, "query_projects", detail), "最新渠道底价") {
		t.Fatal("owner missing quote")
	}
	if text := report(consultant, "query_projects", detail); strings.Contains(text, "渠道底价") || !strings.Contains(text, "最新对客报价") {
		t.Fatal("consultant quote projection")
	}
	for _, actor := range []data.User{engineer, vendor, client} {
		if !strings.Contains(report(actor, "query_customers", "{}"), "无权") {
			t.Fatal("invalid dealer access")
		}
		if _, err := svc.buildDealerSnapshot(ctx, actor); err != channel.ErrForbidden {
			t.Fatal("snapshot accepted invalid actor")
		}
	}
	if !strings.Contains(report(consultant, "get_business_overview", "{}"), "无权") {
		t.Fatal("consultant overview")
	}
	for _, test := range []struct{ tool, want, hidden string }{
		{"query_renewals_and_orders", "Discussed renewal", "应计佣金"},
		{"query_product_catalog", "ERP", "代理商分佣"},
		{"query_service_tickets_and_finance", "工单", "财务申请"},
	} {
		if text := report(owner, test.tool, "{}"); !strings.Contains(text, test.hidden) {
			t.Fatalf("%s: missing owner fields", test.tool)
		}
		if text := report(consultant, test.tool, "{}"); !strings.Contains(text, test.want) || strings.Contains(text, test.hidden) {
			t.Fatalf("%s: wrong consultant fields", test.tool)
		}
	}
	if text, err := svc.toolVendorOrders(ctx, vendor, ""); err != nil || !strings.Contains(text, "归属代理商：无") {
		t.Fatalf("missing vendor direct order %v", err)
	}
	if text, err := svc.toolCustomerOrdersAndDealers(ctx, client); err != nil || !strings.Contains(text, "服务代理商：无") {
		t.Fatalf("missing customer direct order %v", err)
	}
	if _, err := svc.toolVendorOverview(ctx, vendor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.toolVendorFinanceAndTickets(ctx, vendor); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.toolVendorProducts(ctx, vendor); err != nil {
		t.Fatal(err)
	}
	// Only the last project matches this literal search.
	var initial int64
	if err := db.Table("pl_channel_projects").Where("reseller_id = ?", dealerID).Count(&initial).Error; err != nil || initial >= 50 {
		t.Fatalf("unexpected initial project count %d: %v", initial, err)
	}
	for i := initial + 1; i <= 52; i++ {
		body := fmt.Sprintf(`{"requestId":"ab000000-0000-4000-8000-%012d","title":"AI_report%%-%d","requirement":"fixture"}`, i, i)
		request("POST", "/api/channel/v1/projects", customer, body, 201, nil)
	}
	if text := report(owner, "get_business_overview", "{}"); !strings.Contains(text, "协作项目总数：52 个") {
		t.Fatalf("wrong overview: %s", text)
	}
	if text := report(owner, "query_projects", "{}"); !strings.Contains(text, "匹配 52 个，展示 50 个") {
		t.Fatal("limited result presented as total")
	}
	filter := `{"keyword":"AI_report%-52"}`
	if !strings.Contains(report(consultant, "query_projects", filter), "AI_report%-52") {
		t.Fatal("late match not found")
	}
	if strings.Contains(report(outside, "query_projects", filter), "AI_report%-52") || strings.Contains(report(outside, "query_projects", `{"keyword":"待整理需求"}`), "AI_report") {
		t.Fatal("outside project visible")
	}
	if text, err := svc.buildDealerSnapshot(ctx, consultant); err != nil || strings.Contains(text, "佣金") || !strings.Contains(text, "52 个") {
		t.Fatalf("snapshot did not apply restrictions and totals: %v", err)
	}
	if text, err := svc.toolCustomerProjects(ctx, client, ""); err != nil || !strings.Contains(text, "共有 52 个") {
		t.Fatal("customer count truncated")
	}
}
