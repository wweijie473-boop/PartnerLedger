package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
)

func TestSitePagesForActorRBAC(t *testing.T) {
	hasKey := func(pages []sitePageGuide, key string) bool {
		for _, p := range pages {
			if p.Key == key {
				return true
			}
		}
		return false
	}

	owner := data.User{Organization: data.Organization{Kind: data.Reseller}, MemberRole: data.RoleOwner}
	consultant := data.User{Organization: data.Organization{Kind: data.Reseller}, MemberRole: data.RoleConsultant}
	engineer := data.User{Organization: data.Organization{Kind: data.Reseller}, MemberRole: data.RoleEngineer}
	vendor := data.User{Organization: data.Organization{Kind: data.Manufacturer}, MemberRole: data.RoleOwner}
	customer := data.User{Organization: data.Organization{Kind: data.Customer}, MemberRole: data.RoleOwner}

	ownerPages := sitePagesForActor(owner)
	if !hasKey(ownerPages, "commission") || !hasKey(ownerPages, "customers") || !hasKey(ownerPages, "tables") {
		t.Fatalf("dealer owner should see commission, customers, and tables")
	}

	consultantPages := sitePagesForActor(consultant)
	if hasKey(consultantPages, "commission") || hasKey(consultantPages, "business-overview") {
		t.Fatalf("dealer consultant must not see finance-only pages")
	}
	if !hasKey(consultantPages, "customers") || !hasKey(consultantPages, "tables") {
		t.Fatalf("dealer consultant should still see customers and tables")
	}

	engineerPages := sitePagesForActor(engineer)
	if hasKey(engineerPages, "customers") || hasKey(engineerPages, "commission") || hasKey(engineerPages, "tables-orders") {
		t.Fatalf("dealer engineer must not see customers, commission, or orders table")
	}
	if !hasKey(engineerPages, "projects") || !hasKey(engineerPages, "tables-projects") {
		t.Fatalf("dealer engineer should see projects and project table")
	}

	vendorPages := sitePagesForActor(vendor)
	if !hasKey(vendorPages, "catalog") || !hasKey(vendorPages, "manufacturer-settlements") || hasKey(vendorPages, "customers") {
		t.Fatalf("vendor pages mismatch")
	}

	customerPages := sitePagesForActor(customer)
	if !hasKey(customerPages, "retail-orders") || !hasKey(customerPages, "retail-store") || hasKey(customerPages, "commission") {
		t.Fatalf("customer pages mismatch")
	}
}

func TestToolNavigateToPageEmitsActionAndGuide(t *testing.T) {
	var s server
	owner := data.User{Organization: data.Organization{Kind: data.Reseller}, MemberRole: data.RoleOwner}

	var emitted map[string]any
	text, linkKey, _, err := s.toolNavigateToPage(owner, json.RawMessage(`{"query":"公章导出表格","auto_navigate":true}`), func(act any) {
		if m, ok := act.(map[string]any); ok {
			emitted = m
		}
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if linkKey != "" {
		// /tables has empty View since it's a top-level route
		t.Fatalf("expected empty view for /tables, got %q", linkKey)
	}
	if !strings.Contains(text, "(/tables)") || !strings.Contains(text, "界面操作步骤") {
		t.Fatalf("expected markdown link and steps, got: %s", text)
	}
	if emitted == nil || emitted["type"] != "navigate" || emitted["path"] != "/tables" || emitted["auto_open"] != true {
		t.Fatalf("unexpected emitted action: %#v", emitted)
	}

	// Unmatched query should return the full authorized sitemap without emitting navigate action.
	emitted = nil
	sitemap, _, _, err := s.toolNavigateToPage(owner, json.RawMessage(`{"query":""}`), func(act any) {
		if m, ok := act.(map[string]any); ok {
			emitted = m
		}
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if emitted != nil {
		t.Fatalf("sitemap fallback should not emit navigate action")
	}
	if !strings.Contains(sitemap, "[客户档案管理](/login/dealer?view=customers)") {
		t.Fatalf("expected sitemap links, got: %s", sitemap)
	}
}

func TestSiteControlToolsEnforceRBAC(t *testing.T) {
	var s server
	ctx := context.Background()
	engineer := data.User{Organization: data.Organization{Kind: data.Reseller}, MemberRole: data.RoleEngineer}
	vendor := data.User{Organization: data.Organization{Kind: data.Manufacturer}, MemberRole: data.RoleOwner}
	customer := data.User{Organization: data.Organization{Kind: data.Customer}, MemberRole: data.RoleOwner}

	for _, actor := range []data.User{engineer, vendor, customer} {
		msg, _, _, err := s.toolUpdateCustomerProfile(ctx, actor, json.RawMessage(`{"customer_name":"海川","contact":"张总"}`), nil)
		if err != nil || !strings.Contains(msg, "无权") {
			t.Fatalf("expected RBAC rejection for update_customer_profile, got msg=%q err=%v", msg, err)
		}
		msg, _, _, err = s.toolUpdateRenewalNote(ctx, actor, json.RawMessage(`{"order_id":"1","note":"ok"}`), nil)
		if err != nil || !strings.Contains(msg, "无权") {
			t.Fatalf("expected RBAC rejection for update_renewal_note, got msg=%q err=%v", msg, err)
		}
	}

	for _, actor := range []data.User{engineer, vendor} {
		msg, _, _, err := s.toolPrepareQuickPurchase(ctx, actor, json.RawMessage(`{"product_keyword":"ERP"}`), nil)
		if err != nil || !strings.Contains(msg, "无权") {
			t.Fatalf("expected RBAC rejection for prepare_quick_purchase, got msg=%q err=%v", msg, err)
		}
	}
}
