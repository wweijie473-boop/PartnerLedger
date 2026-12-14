package api

import (
	"slices"
	"strings"
	"testing"
)

func TestDetectDormantSignal(t *testing.T) {
	rule, kw, ok := detectDormantSignal("客户现有 ERP 需要对接车间 MES 排程报工")
	if !ok || rule.kind != "integration_upsell" || rule.target != "mes" || kw == "" {
		t.Fatalf("expected MES integration signal, got ok=%v rule=%+v kw=%q", ok, rule, kw)
	}
	rule2, _, ok2 := detectDormantSignal("年底计划增购 15 个授权席位给新分公司")
	if !ok2 || rule2.kind != "expansion_upsell" {
		t.Fatalf("expected expansion upsell signal, got ok=%v rule=%+v", ok2, rule2)
	}
	if _, _, ok3 := detectDormantSignal("日常例行回访，当前财务模块运行平稳"); ok3 {
		t.Fatal("benign follow-up should not trigger dormant signal")
	}
}

func TestComputeQuoteAdvisor(t *testing.T) {
	report := computeQuoteAdvisor("45", "制造企业 ERP 升级", "需要私有化部署并对接车间 MES 接口及历史数据迁移", 100000_00, []float64{10, 25, 35})
	if report.Basis != "org_history" || report.HistorySamples != 3 {
		t.Fatalf("expected org_history with 3 samples, got %+v", report)
	}
	if len(report.Tiers) != 3 {
		t.Fatalf("expected 3 tiers, got %d", len(report.Tiers))
	}
	if !(report.Tiers[0].MarkupPercent < report.Tiers[1].MarkupPercent && report.Tiers[1].MarkupPercent < report.Tiers[2].MarkupPercent) {
		t.Fatalf("tiers not strictly ordered: %+v", report.Tiers)
	}
	if report.Tiers[1].SalesYuan != "125000.00" || report.Tiers[1].ProfitYuan != "25000.00" {
		t.Fatalf("unexpected balanced tier calculation: %+v", report.Tiers[1])
	}
	if len(report.Warnings) < 2 {
		t.Fatalf("expected scope and low-margin warnings, got %v", report.Warnings)
	}

	fallback := computeQuoteAdvisor("46", "标准财务上云", "标准云财务 10 席", 50000_00, nil)
	if fallback.Basis != "industry_default" || len(fallback.Tiers) != 3 {
		t.Fatalf("expected industry_default fallback, got %+v", fallback)
	}
}

func TestRedactSensitiveChannelText(t *testing.T) {
	raw := "客户王总手机 13812345678，邮箱 wang@example.com，客户预算：18万元，需要财务和库存云部署。"
	scrubbed, tags := redactSensitiveChannelText("customer_to_vendor", raw)
	for _, secret := range []string{"13812345678", "wang@example.com", "18万"} {
		if strings.Contains(scrubbed, secret) {
			t.Fatalf("sensitive token %q leaked in %q", secret, scrubbed)
		}
	}
	if !slices.Contains(tags, "客户手机号") || !slices.Contains(tags, "客户邮箱") || !slices.Contains(tags, "客户预算/对客价敏感信息") {
		t.Fatalf("missing redaction audit tags: %v", tags)
	}

	vendorRaw := "本产品渠道底价：80000元，佣金比例：12%，支持云部署与标准实施培训。"
	vScrubbed, vTags := redactSensitiveChannelText("vendor_to_customer", vendorRaw)
	if strings.Contains(vScrubbed, "80000") || strings.Contains(vScrubbed, "12%") {
		t.Fatalf("vendor cost leaked in %q", vScrubbed)
	}
	if !slices.Contains(vTags, "渠道底价/佣金敏感信息") {
		t.Fatalf("missing vendor cost redaction tag: %v", vTags)
	}
}

func TestTableAssistSummaryFormulasAndRBAC(t *testing.T) {
	orders := []businessRecord{
		{"manufacturer": "畅捷通", "customer": "星辰制造", "amount": "1000.00", "cost": "700.00", "commission": "0.00"},
		{"manufacturer": "畅捷通", "customer": "海河商贸", "amount": "200.00", "cost": "0.00", "commission": "20.00"},
	}

	ownerSheet := buildVendorOrderSummarySheet(orders, true)
	if len(ownerSheet.Columns) != 6 || len(ownerSheet.Records) != 2 {
		t.Fatalf("unexpected owner sheet shape: cols=%d rows=%d", len(ownerSheet.Columns), len(ownerSheet.Records))
	}
	if ownerSheet.Records[0][5] != "=C1-D1+E1" || ownerSheet.Records[1][2] != "=SUM(C1:C1)" {
		t.Fatalf("expected live formulas in owner sheet, got %v", ownerSheet.Records)
	}

	consultantSheet := buildVendorOrderSummarySheet(orders, false)
	if len(consultantSheet.Columns) != 3 {
		t.Fatalf("consultant sheet must omit cost/commission/profit columns, got %+v", consultantSheet.Columns)
	}
	for _, col := range consultantSheet.Columns {
		if strings.Contains(col.Label, "成本") || strings.Contains(col.Label, "佣金") || strings.Contains(col.Label, "收益") {
			t.Fatalf("restricted finance column leaked to consultant: %s", col.Label)
		}
	}

	projSheet := buildProjectStageSummarySheet([]businessRecord{
		{"status": "待验收", "customer": "星辰制造"},
		{"status": "待验收", "customer": "海河商贸"},
	})
	if len(projSheet.Records) != 2 || projSheet.Records[0][1] != "2" || projSheet.Records[1][1] != "=SUM(B1:B1)" {
		t.Fatalf("unexpected project stage sheet: %v", projSheet.Records)
	}
}
