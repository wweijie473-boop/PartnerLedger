package api

import (
	"bytes"
	"fmt"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
	"gorm.io/gorm"
	"image"
	"image/png"
	"slices"
	"strings"
	"testing"
)

func testBusinessTables(t *testing.T, db *gorm.DB, request func(string, string, string, string, int, any), org uint64, dealer, other, customer, vendor string) {
	t.Helper()
	const ops = "/api/retail/v1/operations/"
	const projects = ops + "business-tables/projects"
	const orders = ops + "business-tables/orders"
	const settings = ops + "customer-print"
	type page struct {
		Items   []businessRecord
		Columns []string
		Next    string `json:"next_cursor"`
	}
	for _, token := range []string{customer, vendor} {
		request("GET", projects, token, "", 403, nil)
		request("GET", orders, token, "", 403, nil)
	}
	var p, tail, o page
	request("GET", projects, dealer, "", 200, &p)
	if len(p.Items) != 50 || p.Next == "" {
		t.Fatal("project page missing cursor")
	}
	request("GET", projects+"?after="+p.Next, dealer, "", 200, &tail)
	if len(tail.Items) != 2 || tail.Items[1]["title"] != "AI_report%-52" {
		t.Fatal("missing last project")
	}
	request("GET", orders, dealer, "", 200, &o)
	if len(o.Items) != 3 || o.Items[0]["origin"] != "项目采购" || o.Items[0]["amount"] != "449.97" || o.Items[0]["cost"] != "39003.00" || o.Items[0]["receipt"] != "已收款" || o.Items[0]["payout"] != "已收款" || o.Items[1]["commission"] != "1.52" {
		t.Fatalf("wrong locked data or retail scope: %v", o.Items)
	}
	var retail page
	request("GET", orders+"?after="+o.Items[0]["id"], dealer, "", 200, &retail)
	if len(retail.Items) != 2 || retail.Items[0]["id"] != o.Items[1]["id"] {
		t.Fatal("ledger transition")
	}
	request("GET", projects+"?after=r1", dealer, "", 400, nil)
	var admin data.User
	if err := db.Where("organization_id = ?", org).Order("id").First(&admin).Error; err != nil {
		t.Fatal(err)
	}
	role := func(r string) {
		if err := db.Model(&admin).Update("member_role", r).Error; err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		role(data.RoleOwner)
		for _, table := range []string{"pl_dealer_customer_prints", "pl_dealer_print_seals"} {
			if err := db.Exec("DELETE FROM "+table+" WHERE organization_id = ?", org).Error; err != nil {
				t.Error(err)
			}
		}
	})
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewNRGBA(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	request("PUT", settings+"/seal", dealer, img.String(), 200, nil)
	selection := fmt.Sprintf(`"ids":[%q,%q],"columns":["amount","number"]`, o.Items[1]["id"], o.Items[0]["id"])
	doc := `{"request_id":"ba000000-0000-4000-8000-000000000001","stamp":true,` + selection + "}"
	pr := fmt.Sprintf(`{"request_id":"ba000000-0000-4000-8000-000000000002","stamp":true,"ids":[%q],"columns":["title"]}`, tail.Items[1]["id"])
	type result struct {
		Rows [][]string
		Seal string
	}
	var output result
	request("POST", orders+"/export", dealer, "{"+selection+"}", 200, &output)
	if len(output.Rows) != 2 || output.Rows[1][0] != "449.97" || output.Rows[0][1] != o.Items[1]["number"] {
		t.Fatal("row/column order changed")
	}
	request("POST", orders+"/export", other, "{"+selection+"}", 409, nil)
	request("POST", orders+"/documents", other, doc, 409, nil)
	request("POST", projects+"/documents", other, pr, 409, nil)
	request("POST", orders+"/export", dealer, fmt.Sprintf(`{"ids":[%q,%q],"columns":["number"]}`, o.Items[0]["id"], o.Items[0]["id"]), 400, nil)
	request("POST", orders+"/documents", dealer, doc, 200, &output)
	if output.Seal == "" || output.Rows[1][0] != "449.97" {
		t.Fatal("stamped order print missing")
	}
	request("POST", orders+"/documents", dealer, doc, 200, nil)
	request("POST", orders+"/documents", dealer, strings.Replace(doc, "amount", "cost", 1), 409, nil)
	request("PUT", settings+"/settings", dealer, `{"consultant_can_stamp":true}`, 200, nil)
	role(data.RoleConsultant)
	var limited page
	request("GET", orders, dealer, "", 200, &limited)
	for _, key := range []string{"cost", "commission", "receipt", "payout"} {
		if slices.Contains(limited.Columns, key) {
			t.Fatal("restricted column")
		}
		for _, item := range limited.Items {
			if _, ok := item[key]; ok {
				t.Fatal("restricted value")
			}
		}
		request("POST", orders+"/export", dealer, "{"+strings.Replace(selection, "amount", key, 1)+"}", 400, nil)
		request("POST", orders+"/documents", dealer, strings.Replace(doc, "amount", key, 1), 400, nil)
	}
	if limited.Items[1]["status"] != "厂商已确认收款" {
		t.Fatal("commission status disclosed")
	}
	request("POST", projects+"/documents", dealer, pr, 200, &output)
	if output.Seal == "" || output.Rows[0][0] != "AI_report%-52" {
		t.Fatal("delegated project print missing")
	}
	request("GET", settings+"/history", dealer, "", 403, nil)
	role(data.RoleOwner)
	request("PUT", settings+"/settings", dealer, `{"consultant_can_stamp":false}`, 200, nil)
	var history struct{ Items []dealerCustomerPrint }
	request("GET", settings+"/history", dealer, "", 200, &history)
	if len(history.Items) != 2 || history.Items[0].Selection.Source != "projects" || len(history.Items[1].Selection.Records) != 2 {
		t.Fatal("incorrect audit or duplicate print")
	}
	role(data.RoleConsultant)
	request("POST", projects+"/documents", dealer, pr, 403, nil)
	role(data.RoleEngineer)
	request("GET", orders, dealer, "", 403, nil)
	request("POST", orders+"/export", dealer, "{"+selection+"}", 403, nil)
	request("GET", projects, dealer, "", 200, nil)
	request("POST", projects+"/documents", dealer, pr, 403, nil)
	plain := strings.Replace(strings.Replace(pr, "true", "false", 1), "000000000002", "000000000003", 1)
	request("POST", projects+"/documents", dealer, plain, 200, nil)
}
