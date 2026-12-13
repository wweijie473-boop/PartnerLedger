package api

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/channel"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
	"gorm.io/gorm"
)

// The same allowlist governs the grid, CSV and print. Do not trust browser-supplied cells.
func businessColumns(actor data.User, source string) []string {
	if actor.Organization.Kind != data.Reseller {
		return nil
	}
	switch actor.MemberRole {
	case data.RoleOwner, data.RoleConsultant, data.RoleEngineer:
	default:
		return nil
	}
	if source == "projects" {
		return []string{"number", "title", "customer", "product", "manufacturer", "status", "due"}
	}
	if source != "orders" || actor.MemberRole == data.RoleEngineer {
		return nil
	}
	cols := []string{"number", "origin", "customer", "title", "product", "manufacturer", "created", "status", "amount"}
	if canAccessResellerFinance(actor) {
		cols = append(cols, "cost", "commission", "receipt", "payout")
	}
	return cols
}

func requireBusinessTable(c *gin.Context) {
	if len(businessColumns(principal(c), c.Param("source"))) == 0 {
		respond(c, http.StatusForbidden, "forbidden", nil)
		c.Abort()
	}
}

type businessRecord map[string]string

// Stable prefixes distinguish overlapping order numbers across the two ledgers.
func businessID(source, key string) (byte, uint64, bool) {
	if len(key) < 2 {
		return 0, 0, false
	}
	prefix := key[0]
	if !(source == "projects" && prefix == 'p' || source == "orders" && (prefix == 'c' || prefix == 'r')) {
		return 0, 0, false
	}
	id, err := strconv.ParseUint(key[1:], 10, 64)
	return prefix, id, err == nil && id > 0 && strconv.FormatUint(id, 10) == key[1:]
}

type businessRow struct {
	ID                                                         uint64
	Title, Customer, Product, Manufacturer, Stage, Due, Origin string
	CreatedAt                                                  time.Time
	Amount, Cost, Commission                                   uint64
	Receipt, Payout                                            string
}

func yuan(cents uint64) string { return fmt.Sprintf("%d.%02d", cents/100, cents%100) }

func (row businessRow) record(prefix byte, finance bool) businessRecord {
	number := strconv.FormatUint(row.ID, 10)
	record := businessRecord{"id": string(prefix) + number, "number": number, "title": row.Title, "customer": row.Customer, "product": row.Product, "manufacturer": row.Manufacturer}
	if prefix == 'p' {
		record["status"] = channel.ResellerStageLabel(row.Stage)
		record["due"] = row.Due
		return record
	}
	record["created"] = row.CreatedAt.In(chinaTime).Format(time.DateOnly)
	record["amount"] = yuan(row.Amount)
	if prefix == 'c' {
		record["origin"] = "项目采购"
		record["status"] = channel.ResellerStageLabel(row.Stage)
		if finance {
			record["cost"] = yuan(row.Cost)
			record["receipt"] = row.Receipt
			record["payout"] = row.Payout
		}
	} else {
		record["origin"] = map[string]string{"promotion": "推广获客", "assisted": "代理商代下单", "direct": "商城直购"}[row.Origin]
		if !finance && (row.Stage == "settlement" || row.Stage == "settled") {
			row.Stage = "paid"
		}
		record["status"] = map[string]string{"confirmation": "待客户确认", "payment": "待厂商确认收款", "paid": "厂商已确认收款", "settlement": "待厂商结算", "settled": "已登记结算", "declined": "客户已拒绝"}[row.Stage]
		if finance {
			record["commission"] = yuan(row.Commission)
			if row.Stage == "declined" {
				record["commission"] = ""
			}
		}
	}
	return record
}

func businessQuery(db *gorm.DB, actor data.User, prefix byte) (*gorm.DB, string) {
	finance := canAccessResellerFinance(actor)
	if prefix == 'r' {
		fields := "o.id, o.created_at, o.source AS origin, o.status AS stage, o.product_name AS product, customer.name AS customer, maker.name AS manufacturer, o.unit_cents * o.quantity AS amount"
		if finance {
			fields += ", " + retailCommissionCents + " AS commission"
		}
		return db.Table("pl_retail_orders AS o").Select(fields).
			Joins("JOIN pl_organizations customer ON customer.id=o.customer_id").
			Joins("JOIN pl_organizations maker ON maker.id=o.manufacturer_id").
			Where("o.reseller_id = ?", actor.OrganizationID), "o.id"
	}
	query := db.Table("pl_channel_projects AS p").
		Joins("JOIN pl_organizations customer ON customer.id=p.customer_id").
		Joins("LEFT JOIN pl_organizations maker ON maker.id=p.manufacturer_id").
		Where("p.reseller_id = ?", actor.OrganizationID)
	fields := "p.title, customer.name AS customer, COALESCE(maker.name,'') AS manufacturer, COALESCE(NULLIF(p.product_name,''),p.preferred_product_name) AS product,p.stage"
	if prefix == 'p' {
		return query.Select(fields + ", p.id, p.due_date AS due"), "p.id"
	}
	// Use both quotes locked on the order. Never substitute a newer quote or product price.
	query = query.Joins("JOIN pl_channel_orders o ON o.project_id=p.id").
		Joins("JOIN pl_channel_quotes sale ON sale.project_id=p.id AND sale.id=o.sales_quote_id")
	fields += ",o.id,o.created_at,sale.total_cents AS amount"
	if finance {
		query = query.Joins("JOIN pl_channel_quotes cost ON cost.project_id=p.id AND cost.id=o.channel_quote_id").
			Joins("LEFT JOIN pl_channel_order_payments incoming ON incoming.order_id=o.id AND incoming.leg='customer'").
			Joins("LEFT JOIN pl_channel_order_payments outgoing ON outgoing.order_id=o.id AND outgoing.leg='channel'")
		fields += ",cost.total_cents AS cost, CASE WHEN incoming.received_at IS NOT NULL THEN '已收款' WHEN incoming.submitted_at IS NOT NULL THEN '待核验' ELSE '未登记' END AS receipt, CASE WHEN outgoing.received_at IS NOT NULL THEN '已收款' WHEN outgoing.submitted_at IS NOT NULL THEN '待核验' ELSE '未登记' END AS payout"
	}
	return query.Select(fields), "o.id"
}

func (s server) businessTable(c *gin.Context) {
	actor, source := principal(c), c.Param("source")
	prefixes := []byte{'p'}
	if source == "orders" {
		prefixes = []byte{'c', 'r'}
	}
	var start byte
	var after uint64
	if cursor := c.Query("after"); cursor != "" {
		var ok bool
		start, after, ok = businessID(source, cursor)
		if !ok {
			respond(c, 400, "invalid_request", nil)
			return
		}
	}
	items := make([]businessRecord, 0, operationsPageSize+1)
	for _, prefix := range prefixes {
		if prefix < start {
			continue
		}
		query, id := businessQuery(s.db.WithContext(c.Request.Context()), actor, prefix)
		if prefix == start {
			query = query.Where(id+" > ?", after)
		}
		var rows []businessRow
		if err := query.Order(id).Limit(operationsPageSize + 1 - len(items)).Scan(&rows).Error; err != nil {
			retailRespond(c, nil, err)
			return
		}
		for _, row := range rows {
			items = append(items, row.record(prefix, canAccessResellerFinance(actor)))
		}
		if len(items) > operationsPageSize {
			break
		}
	}
	var next *string
	if len(items) > operationsPageSize {
		items = items[:operationsPageSize]
		cursor := items[len(items)-1]["id"]
		next = &cursor
	}
	retailRespond(c, gin.H{"items": items, "columns": businessColumns(actor, source), "next_cursor": next}, nil)
}

type businessSelection struct {
	IDs     []string `json:"ids"`
	Columns []string `json:"columns"`
}
type businessPrintRequest struct {
	businessSelection
	RequestID string `json:"request_id"`
	Stamp     bool   `json:"stamp"`
}

func (s server) selectedBusinessRows(c *gin.Context, input businessSelection) ([][]string, []printCustomerName, bool) {
	actor, source := principal(c), c.Param("source")
	allowed := businessColumns(actor, source)
	if len(input.IDs) == 0 || len(input.IDs) > maxPrintCustomers || len(input.Columns) == 0 || len(input.Columns) > len(allowed) {
		respond(c, 400, "invalid_request", nil)
		return nil, nil, false
	}
	for i, col := range input.Columns {
		if !slices.Contains(allowed, col) || slices.Contains(input.Columns[:i], col) {
			respond(c, 400, "invalid_request", nil)
			return nil, nil, false
		}
	}
	groups := map[byte][]uint64{}
	byID := map[string]businessRecord{}
	for _, key := range input.IDs {
		prefix, id, ok := businessID(source, key)
		_, seen := byID[key]
		if !ok || seen {
			respond(c, 400, "invalid_request", nil)
			return nil, nil, false
		}
		byID[key] = nil
		groups[prefix] = append(groups[prefix], id)
	}
	for prefix, ids := range groups {
		q, id := businessQuery(s.db.WithContext(c.Request.Context()), actor, prefix)
		var records []businessRow
		if err := q.Where(id+" IN ?", ids).Scan(&records).Error; err != nil {
			retailRespond(c, nil, err)
			return nil, nil, false
		}
		for _, row := range records {
			record := row.record(prefix, canAccessResellerFinance(actor))
			byID[record["id"]] = record
		}
	}
	rows := make([][]string, 0, len(input.IDs))
	names := make([]printCustomerName, 0, len(input.IDs))
	for _, key := range input.IDs {
		record := byID[key]
		if record == nil {
			respond(c, 409, "business_rows_changed", nil)
			return nil, nil, false
		}
		cells := make([]string, len(input.Columns))
		for i, col := range input.Columns {
			cells[i] = record[col]
		}
		rows = append(rows, cells)
		label := record["title"]
		if source == "orders" {
			label = record["origin"] + " #" + record["number"]
		}
		names = append(names, printCustomerName{ID: key, Name: label})
	}
	return rows, names, true
}

func (s server) exportBusinessRows(c *gin.Context) {
	var input businessSelection
	if !decodeWithLimit(c, &input, 48<<10) {
		return
	}
	rows, _, ok := s.selectedBusinessRows(c, input)
	if ok {
		retailRespond(c, gin.H{"rows": rows}, nil)
	}
}

var businessColumnLabels = map[string]map[string]string{
	"projects": {
		"number": "项目编号", "title": "项目名称", "customer": "客户名称", "product": "软件产品",
		"manufacturer": "厂商", "status": "项目阶段", "due": "目标日期",
	},
	"orders": {
		"number": "订单号", "origin": "订单来源", "customer": "客户名称", "title": "关联项目",
		"product": "软件产品", "manufacturer": "厂商", "created": "下单日期", "status": "订单状态",
		"amount": "订单金额（元）", "cost": "渠道成本（元）", "commission": "应计佣金（元）",
		"receipt": "客户付代理商", "payout": "代理商付厂商",
	},
}

var businessReportTitles = map[string]string{
	"projects": "项目信息",
	"orders":   "订单信息",
}

func (s server) exportBusinessXLSX(c *gin.Context) {
	var input struct {
		businessSelection
		Stamp bool `json:"stamp"`
	}
	if !decodeWithLimit(c, &input, 48<<10) {
		return
	}
	rows, _, ok := s.selectedBusinessRows(c, input.businessSelection)
	if !ok {
		return
	}
	actor := principal(c)
	var sealPNG []byte
	if input.Stamp {
		seal, err := readDealerPrintSeal(s.db.WithContext(c.Request.Context()), actor.OrganizationID)
		if err != nil {
			retailRespond(c, nil, err)
			return
		}
		if !seal.canStamp(actor) {
			respond(c, http.StatusForbidden, "print_stamp_forbidden", nil)
			return
		}
		sealPNG = sealOverlayPNG(seal.Image)
	}
	source := c.Param("source")
	labels := businessColumnLabels[source]
	headers := make([]string, len(input.Columns))
	for i, col := range input.Columns {
		if label := labels[col]; label != "" {
			headers[i] = label
		} else {
			headers[i] = col
		}
	}
	payload, err := buildStampedXLSX(xlsxExportSpec{
		Title:        businessReportTitles[source],
		Organization: actor.Organization.Name,
		ExportedAt:   time.Now().In(chinaTime),
		Columns:      headers,
		Rows:         rows,
		SealPNG:      sealPNG,
	})
	if err != nil {
		retailRespond(c, nil, err)
		return
	}
	respondXLSX(c, source+".xlsx", payload)
}

func (s server) issueBusinessPrint(c *gin.Context) {
	var input businessPrintRequest
	if !decodeWithLimit(c, &input, 48<<10) {
		return
	}
	if !customerPrintID.MatchString(input.RequestID) {
		respond(c, 400, "invalid_request", nil)
		return
	}
	rows, names, ok := s.selectedBusinessRows(c, input.businessSelection)
	if !ok {
		return
	}
	var image []byte
	if input.Stamp {
		actor := principal(c)
		seal, err := readDealerPrintSeal(s.db.WithContext(c.Request.Context()), actor.OrganizationID)
		if err != nil {
			retailRespond(c, nil, err)
			return
		}
		if !seal.canStamp(actor) {
			respond(c, 403, "print_stamp_forbidden", nil)
			return
		}
		image = sealOverlayPNG(seal.Image)
	}
	source := c.Param("source")
	s.recordBusinessPrint(c, input.RequestID, []any{source, input}, rows, image, customerPrintSelection{Source: source, Columns: input.Columns, Records: names})
}
