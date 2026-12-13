package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const maxSealBytes = 1 << 20
const maxPrintCustomers = 1000

var customerPrintID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var errInvalidPrintSeal = errors.New("invalid print seal")

type dealerPrintSeal struct {
	OrganizationID     uint64 `gorm:"primaryKey"`
	Image              []byte
	ConsultantCanStamp bool
	UpdatedAt          time.Time
}

func (dealerPrintSeal) TableName() string { return "pl_dealer_print_seals" }

type printCustomerName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type customerPrintSelection struct {
	Source    string              `json:"source,omitempty"`
	Records   []printCustomerName `json:"records,omitempty"`
	Columns   []string            `json:"columns"`
	Customers []printCustomerName `json:"customers"`
}

type dealerCustomerPrint struct {
	OrganizationID uint64                 `gorm:"primaryKey"`
	RequestID      string                 `gorm:"primaryKey" json:"reference"`
	CreatedBy      uint64                 `json:"-"`
	CreatedAt      time.Time              `json:"created_at"`
	SealDigest     string                 `json:"-"`
	PayloadDigest  string                 `json:"-"`
	Selection      customerPrintSelection `gorm:"serializer:json" json:"selection"`
}

func (dealerCustomerPrint) TableName() string { return "pl_dealer_customer_prints" }

type customerPrintRequest struct {
	RequestID   string   `json:"request_id"`
	CustomerIDs []string `json:"customer_ids"`
	Columns     []string `json:"columns"`
	Stamp       bool     `json:"stamp"`
}

func (s server) registerCustomerPrint(group *gin.RouterGroup) {
	group.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if principal(c).EffectiveRole() == data.RoleEngineer {
			respond(c, http.StatusForbidden, "forbidden", nil)
			c.Abort()
		}
	})
	group.GET("/settings", s.customerPrintSettings)
	group.POST("/documents", s.issueCustomerPrint)
	group.POST("/xlsx", s.exportCustomerXLSX)
	admin := group.Group("", func(c *gin.Context) {
		if principal(c).EffectiveRole() != data.RoleOwner {
			respond(c, http.StatusForbidden, "forbidden", nil)
			c.Abort()
		}
	})
	admin.PUT("/seal", s.saveCustomerPrintSeal)
	admin.DELETE("/seal", s.removeCustomerPrintSeal)
	admin.PUT("/settings", s.updateCustomerPrintSettings)
	admin.GET("/history", s.customerPrintHistory)
}

func readDealerPrintSeal(db *gorm.DB, organization uint64) (dealerPrintSeal, error) {
	var seal dealerPrintSeal
	err := db.Where("organization_id = ?", organization).Take(&seal).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return seal, err
}

func (seal dealerPrintSeal) canStamp(actor data.User) bool {
	return len(seal.Image) > 0 && (actor.EffectiveRole() == data.RoleOwner ||
		actor.EffectiveRole() == data.RoleConsultant && seal.ConsultantCanStamp)
}

func (s server) customerPrintSettings(c *gin.Context) {
	actor := principal(c)
	seal, err := readDealerPrintSeal(s.db.WithContext(c.Request.Context()), actor.OrganizationID)
	canStamp := seal.canStamp(actor)
	settings := gin.H{"has_seal": len(seal.Image) != 0, "can_stamp": canStamp}
	if len(seal.Image) != 0 && (canStamp || actor.EffectiveRole() == data.RoleOwner) {
		settings["seal_preview"] = sealOverlayPNG(seal.Image)
	}
	if actor.EffectiveRole() == data.RoleOwner {
		settings["consultant_can_stamp"] = seal.ConsultantCanStamp
	}
	retailRespond(c, settings, err)
}

func normalizePrintSeal(raw []byte) ([]byte, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") || config.Width < 1 || config.Height < 1 ||
		config.Width > maxSealInputDim || config.Height > maxSealInputDim {
		return nil, errInvalidPrintSeal
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errInvalidPrintSeal
	}
	processed := extractSealImage(raw, decoded, format)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, processed); err != nil || encoded.Len() > maxSealBytes {
		return nil, errInvalidPrintSeal
	}
	return encoded.Bytes(), nil
}

func (s server) saveCustomerPrintSeal(c *gin.Context) {
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxSealUploadBytes))
	if err != nil {
		respond(c, http.StatusBadRequest, "invalid_print_seal", nil)
		return
	}
	pngImage, err := normalizePrintSeal(raw)
	if err != nil {
		respond(c, http.StatusBadRequest, "invalid_print_seal", nil)
		return
	}
	actor := principal(c)
	seal := dealerPrintSeal{OrganizationID: actor.OrganizationID, Image: pngImage, UpdatedAt: time.Now().UTC()}
	err = s.db.WithContext(c.Request.Context()).Clauses(clause.OnConflict{
		DoUpdates: clause.AssignmentColumns([]string{"image", "updated_at"}),
	}).Create(&seal).Error
	retailRespond(c, gin.H{"has_seal": true}, err)
}

func (s server) removeCustomerPrintSeal(c *gin.Context) {
	err := s.db.WithContext(c.Request.Context()).Model(&dealerPrintSeal{}).
		Where("organization_id = ?", principal(c).OrganizationID).
		Updates(map[string]any{"image": nil, "consultant_can_stamp": false, "updated_at": time.Now().UTC()}).Error
	retailRespond(c, gin.H{"has_seal": false}, err)
}

func (s server) updateCustomerPrintSettings(c *gin.Context) {
	var input struct {
		ConsultantCanStamp *bool `json:"consultant_can_stamp"`
	}
	if !decode(c, &input) {
		return
	}
	if input.ConsultantCanStamp == nil {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	result := s.db.WithContext(c.Request.Context()).Model(&dealerPrintSeal{}).
		Where("organization_id = ? AND image IS NOT NULL", principal(c).OrganizationID).
		Updates(map[string]any{"consultant_can_stamp": *input.ConsultantCanStamp, "updated_at": time.Now().UTC()})
	if result.Error == nil && result.RowsAffected == 0 {
		respond(c, http.StatusConflict, "print_seal_required", nil)
		return
	}
	retailRespond(c, gin.H{"consultant_can_stamp": *input.ConsultantCanStamp}, result.Error)
}

func (input customerPrintRequest) valid() bool {
	if !customerPrintID.MatchString(input.RequestID) || len(input.CustomerIDs) == 0 ||
		len(input.CustomerIDs) > maxPrintCustomers || len(input.Columns) == 0 || len(input.Columns) > 4 {
		return false
	}
	ids := make(map[string]bool, len(input.CustomerIDs))
	for _, id := range input.CustomerIDs {
		if _, _, ok := customerProfileKey(id); !ok || ids[id] {
			return false
		}
		ids[id] = true
	}
	columns := make(map[string]bool, len(input.Columns))
	for _, column := range input.Columns {
		switch column {
		case "name", "contact", "status", "note":
			if columns[column] {
				return false
			}
			columns[column] = true
		default:
			return false
		}
	}
	return true
}

func customerPrintCells(row operationsCustomer, columns []string) []string {
	cells := make([]string, 0, len(columns))
	for _, column := range columns {
		switch column {
		case "name":
			cells = append(cells, row.Name)
		case "contact":
			cells = append(cells, row.Contact)
		case "note":
			cells = append(cells, row.Note)
		case "status":
			status := "直购客户"
			if row.Prospect {
				status = "潜在客户"
			} else if row.Linked {
				status = "已关联"
			}
			cells = append(cells, status)
		}
	}
	return cells
}

func (s server) issueCustomerPrint(c *gin.Context) {
	var input customerPrintRequest
	if !decodeWithLimit(c, &input, 48<<10) {
		return
	}
	if !input.valid() {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	actor := principal(c)
	db := s.db.WithContext(c.Request.Context())
	var image []byte
	if input.Stamp {
		seal, err := readDealerPrintSeal(db, actor.OrganizationID)
		if err != nil {
			retailRespond(c, nil, err)
			return
		}
		if !seal.canStamp(actor) {
			respond(c, http.StatusForbidden, "print_stamp_forbidden", nil)
			return
		}
		image = sealOverlayPNG(seal.Image)
	}
	org := actor.OrganizationID
	var customers []operationsCustomer
	err := db.Raw(`SELECT * FROM (`+dealerCustomerRows+`) customers WHERE id IN ?`,
		org, org, org, org, org, input.CustomerIDs).Scan(&customers).Error
	if err != nil {
		retailRespond(c, nil, err)
		return
	}
	if len(customers) != len(input.CustomerIDs) {
		respond(c, http.StatusConflict, "print_customers_changed", nil)
		return
	}
	byID := make(map[string]operationsCustomer, len(customers))
	for _, customer := range customers {
		byID[customer.ID] = customer
	}
	rows := make([][]string, 0, len(customers))
	names := make([]printCustomerName, 0, len(customers))
	for _, id := range input.CustomerIDs {
		customer := byID[id]
		rows = append(rows, customerPrintCells(customer, input.Columns))
		names = append(names, printCustomerName{ID: id, Name: customer.Name})
	}
	s.recordBusinessPrint(c, input.RequestID, input, rows, image, customerPrintSelection{Columns: input.Columns, Customers: names})
}

var customerColumnLabels = map[string]string{
	"name":    "企业名称",
	"status":  "客户关系",
	"contact": "联系人",
	"note":    "服务备注",
}

func (s server) exportCustomerXLSX(c *gin.Context) {
	var input struct {
		CustomerIDs []string `json:"customer_ids"`
		Columns     []string `json:"columns"`
		Stamp       bool     `json:"stamp"`
	}
	if !decodeWithLimit(c, &input, 48<<10) {
		return
	}
	check := customerPrintRequest{
		RequestID:   "00000000-0000-4000-8000-000000000000",
		CustomerIDs: input.CustomerIDs,
		Columns:     input.Columns,
		Stamp:       input.Stamp,
	}
	if !check.valid() {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	actor := principal(c)
	db := s.db.WithContext(c.Request.Context())
	var sealPNG []byte
	if input.Stamp {
		seal, err := readDealerPrintSeal(db, actor.OrganizationID)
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
	var customers []operationsCustomer
	err := db.Raw(`SELECT * FROM (`+dealerCustomerRows+`) customers WHERE id IN ?`,
		actor.OrganizationID, actor.OrganizationID, actor.OrganizationID, input.CustomerIDs).Scan(&customers).Error
	if err != nil {
		retailRespond(c, nil, err)
		return
	}
	if len(customers) != len(input.CustomerIDs) {
		respond(c, http.StatusConflict, "print_customers_changed", nil)
		return
	}
	byID := make(map[string]operationsCustomer, len(customers))
	for _, customer := range customers {
		byID[customer.ID] = customer
	}
	rows := make([][]string, 0, len(customers))
	for _, id := range input.CustomerIDs {
		rows = append(rows, customerPrintCells(byID[id], input.Columns))
	}
	headers := make([]string, len(input.Columns))
	for i, col := range input.Columns {
		headers[i] = customerColumnLabels[col]
	}
	payload, err := buildStampedXLSX(xlsxExportSpec{
		Title:        "客户信息",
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
	respondXLSX(c, "customers.xlsx", payload)
}

func respondXLSX(c *gin.Context, filename string, payload []byte) {
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", payload)
}

// Retain the scope of the generated document without storing its financial or contact fields.
func (s server) recordBusinessPrint(c *gin.Context, requestID string, input any, rows [][]string, image []byte, selection customerPrintSelection) {
	actor := principal(c)
	org := actor.OrganizationID
	db := s.db.WithContext(c.Request.Context())
	entry := dealerCustomerPrint{OrganizationID: org, RequestID: requestID, CreatedBy: actor.ID,
		CreatedAt: time.Now().UTC(), Selection: selection}
	if len(image) > 0 {
		entry.SealDigest = printDigest(image)
	}
	payload, err := json.Marshal([]any{input, rows, entry.SealDigest})
	if err != nil {
		retailRespond(c, nil, err)
		return
	}
	entry.PayloadDigest = printDigest(payload)
	result := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&entry)
	if result.Error != nil {
		retailRespond(c, nil, result.Error)
		return
	}
	// MySQL implements DO NOTHING as a self-assignment. Reading the stored row also covers clients using FOUND_ROWS.
	var stored dealerCustomerPrint
	err = db.Where("organization_id = ? AND request_id = ?", org, requestID).Take(&stored).Error
	if err != nil {
		retailRespond(c, nil, err)
		return
	}
	if stored.CreatedBy != actor.ID || stored.PayloadDigest != entry.PayloadDigest {
		respond(c, http.StatusConflict, "print_request_conflict", nil)
		return
	}
	respond(c, http.StatusOK, "success", gin.H{"reference": stored.RequestID, "organization": actor.Organization.Name,
		"created_at": stored.CreatedAt, "columns": selection.Columns, "rows": rows, "seal": image})
}

func printDigest(payload []byte) string {
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}

func (s server) customerPrintHistory(c *gin.Context) {
	type historyItem struct {
		RequestID string                 `json:"reference"`
		CreatedAt time.Time              `json:"created_at"`
		Selection customerPrintSelection `gorm:"serializer:json" json:"selection"`
		Username  string                 `json:"username"`
		Stamped   bool                   `json:"stamped"`
	}
	items := make([]historyItem, 0)
	err := s.db.WithContext(c.Request.Context()).Table("pl_dealer_customer_prints AS document").
		Select("document.request_id, document.created_at, document.selection, actor.username, (document.seal_digest <> '') AS stamped").
		Joins("JOIN pl_users actor ON actor.id = document.created_by").
		Where("document.organization_id = ?", principal(c).OrganizationID).
		Order("document.created_at DESC, document.request_id DESC").Limit(20).Scan(&items).Error
	retailRespond(c, gin.H{"items": items}, err)
}
