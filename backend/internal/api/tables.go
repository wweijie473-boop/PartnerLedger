package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
	"github.com/wweijie473-boop/PartnerLedger/backend/internal/tables"
)

func (s server) registerSheets(group *gin.RouterGroup) {
	group.GET("", func(c *gin.Context) {
		page, err := s.tables.List(c.Request.Context(), principal(c), c.Query("after"))
		sheetResult(c, http.StatusOK, page, err)
	})
	group.POST("", func(c *gin.Context) {
		var input struct {
			RequestID string `json:"requestId"`
			tables.Settings
		}
		if !decodeSheet(c, &input) {
			return
		}
		sheet, err := s.tables.Create(c.Request.Context(), principal(c), input.RequestID, input.Settings)
		sheetResult(c, http.StatusCreated, sheet, err)
	})
	group.GET("/:id", func(c *gin.Context) {
		sheet, err := s.tables.Get(c.Request.Context(), principal(c), c.Param("id"))
		sheetResult(c, http.StatusOK, sheet, err)
	})
	group.GET("/:id/window", s.readSheetWindow)
	group.POST("/import", func(c *gin.Context) {
		var input struct {
			RequestID string `json:"requestId"`
			tables.Settings
			Records [][]string `json:"records"`
		}
		if !decodeSheetLimit(c, &input, 8<<20) {
			return
		}
		sheet, err := s.tables.Import(c.Request.Context(), principal(c), input.RequestID, input.Settings, input.Records)
		sheetResult(c, http.StatusCreated, sheet, err)
	})
	group.GET("/:id/view", s.readSheetView)
	group.POST("/:id/search", func(c *gin.Context) {
		var input tables.SearchInput
		if !decodeSheet(c, &input) {
			return
		}
		page, err := s.tables.Search(c.Request.Context(), principal(c), c.Param("id"), input)
		sheetResult(c, http.StatusOK, page, err)
	})
	group.POST("/:id/changes", func(c *gin.Context) {
		var change tables.Change
		if !decodeSheet(c, &change) {
			return
		}
		revision, err := s.tables.Apply(c.Request.Context(), principal(c), c.Param("id"), change)
		sheetResult(c, http.StatusOK, gin.H{"revision": revision}, err)
	})
	group.GET("/:id/csv", s.exportSheet)
	group.GET("/:id/xlsx", s.exportSheetXLSX)
	group.POST("/:id/print", s.issueSheetPrint)
}

func (s server) readSheetWindow(c *gin.Context) {
	row, rowErr := strconv.Atoi(c.Query("row"))
	col, colErr := strconv.Atoi(c.Query("col"))
	height, heightErr := strconv.Atoi(c.Query("height"))
	width, widthErr := strconv.Atoi(c.Query("width"))
	if rowErr != nil || colErr != nil || heightErr != nil || widthErr != nil {
		sheetResult(c, 0, nil, tables.ErrInvalid)
		return
	}
	result, err := s.tables.ReadWindow(c.Request.Context(), principal(c), c.Param("id"),
		tables.Area{Row: row, Col: col, Height: height, Width: width})
	sheetResult(c, http.StatusOK, result, err)
}

func (s server) exportSheet(c *gin.Context) {
	options, ok := sheetViewOptions(c)
	if !ok {
		return
	}
	var buffer bytes.Buffer
	if err := s.tables.ExportCSVRange(c.Request.Context(), principal(c), c.Param("id"), options, c.Query("exact") == "1", c.Query("view") == "1", &buffer); err != nil {
		sheetResult(c, 0, nil, err)
		return
	}
	c.Header("Content-Disposition", "attachment; filename=sheet.csv")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buffer.Bytes())
}

func (s server) resolveSheetSeal(c *gin.Context, stamp bool) ([]byte, bool) {
	if !stamp {
		return nil, true
	}
	actor := principal(c)
	if actor.Organization.Kind != data.Reseller {
		respond(c, http.StatusForbidden, "print_stamp_forbidden", nil)
		return nil, false
	}
	seal, err := readDealerPrintSeal(s.db.WithContext(c.Request.Context()), actor.OrganizationID)
	if err != nil {
		retailRespond(c, nil, err)
		return nil, false
	}
	if !seal.canStamp(actor) {
		respond(c, http.StatusForbidden, "print_stamp_forbidden", nil)
		return nil, false
	}
	return sealOverlayPNG(seal.Image), true
}

func (s server) exportSheetXLSX(c *gin.Context) {
	options, ok := sheetViewOptions(c)
	if !ok {
		return
	}
	sealPNG, ok := s.resolveSheetSeal(c, c.Query("stamp") == "1")
	if !ok {
		return
	}
	actor := principal(c)
	exported, err := s.tables.ExportRowsRange(c.Request.Context(), actor, c.Param("id"), options, c.Query("exact") == "1", c.Query("view") == "1")
	if err != nil {
		sheetResult(c, 0, nil, err)
		return
	}
	payload, err := buildStampedXLSX(xlsxExportSpec{
		Title:        exported.Title,
		Organization: actor.Organization.Name,
		ExportedAt:   time.Now().In(chinaTime),
		Columns:      exported.Columns,
		Rows:         exported.Rows,
		SealPNG:      sealPNG,
	})
	if err != nil {
		retailRespond(c, nil, err)
		return
	}
	respondXLSX(c, "sheet.xlsx", payload)
}

func (s server) issueSheetPrint(c *gin.Context) {
	var input struct {
		RequestID string `json:"request_id"`
		Start     int    `json:"start"`
		Count     int    `json:"count"`
		Column    int    `json:"column"`
		Filter    string `json:"filter"`
		Order     string `json:"order"`
		Exact     bool   `json:"exact"`
		View      bool   `json:"view"`
		Stamp     bool   `json:"stamp"`
	}
	if !decodeWithLimit(c, &input, 16<<10) {
		return
	}
	if !customerPrintID.MatchString(input.RequestID) || input.Count < 1 || input.Count > maxPrintCustomers {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	sealPNG, ok := s.resolveSheetSeal(c, input.Stamp)
	if !ok {
		return
	}
	actor := principal(c)
	options := tables.ViewOptions{
		Start:  input.Start,
		Count:  input.Count,
		Column: input.Column,
		Filter: input.Filter,
		Order:  input.Order,
	}
	exported, err := s.tables.ExportRowsRange(c.Request.Context(), actor, c.Param("id"), options, input.Exact, input.View)
	if err != nil {
		sheetResult(c, 0, nil, err)
		return
	}
	if len(exported.Rows) > maxPrintCustomers {
		respond(c, http.StatusBadRequest, "invalid_request", nil)
		return
	}
	if actor.Organization.Kind == data.Reseller {
		s.recordBusinessPrint(c, input.RequestID, []any{"sheet", c.Param("id"), input}, exported.Rows, sealPNG, customerPrintSelection{
			Source:  "sheet",
			Columns: exported.Columns,
			Records: []printCustomerName{{ID: c.Param("id"), Name: exported.Title}},
		})
		return
	}
	respond(c, http.StatusOK, "success", gin.H{
		"reference":    input.RequestID,
		"organization": actor.Organization.Name,
		"created_at":   time.Now().UTC(),
		"columns":      exported.Columns,
		"rows":         exported.Rows,
		"seal":         nil,
	})
}

func (s server) readSheetView(c *gin.Context) {
	options, ok := sheetViewOptions(c)
	if !ok {
		return
	}
	result, err := s.tables.ViewRows(c.Request.Context(), principal(c), c.Param("id"), options)
	sheetResult(c, http.StatusOK, result, err)
}

func sheetViewOptions(c *gin.Context) (tables.ViewOptions, bool) {
	start, startErr := strconv.Atoi(c.DefaultQuery("start", "0"))
	count, countErr := strconv.Atoi(c.DefaultQuery("count", "10000"))
	column, columnErr := strconv.Atoi(c.DefaultQuery("column", "0"))
	if startErr != nil || countErr != nil || columnErr != nil {
		sheetResult(c, 0, nil, tables.ErrInvalid)
		return tables.ViewOptions{}, false
	}
	return tables.ViewOptions{Start: start, Count: count, Column: column, Filter: c.Query("filter"), Order: c.Query("order")}, true
}

func decodeSheet(c *gin.Context, input any) bool {
	return decodeSheetLimit(c, input, 384<<10)
}

func decodeSheetLimit(c *gin.Context, input any, maxBytes int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(input)
	if err == nil {
		err = decoder.Decode(new(any))
		if err == io.EOF {
			return true
		}
	}
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		respond(c, http.StatusRequestEntityTooLarge, "sheet_request_too_large", nil)
	} else {
		sheetResult(c, 0, nil, tables.ErrInvalid)
	}
	return false
}

func sheetResult(c *gin.Context, status int, value any, err error) {
	var cell tables.CellError
	switch {
	case err == nil:
		respond(c, status, "success", value)
	case errors.Is(err, tables.ErrInvalid):
		respond(c, http.StatusBadRequest, err.Error(), nil)
	case errors.As(err, &cell):
		respond(c, http.StatusUnprocessableEntity, cell.Error(), gin.H{"index": cell.Index})
	case errors.Is(err, tables.ErrNotFound):
		respond(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, tables.ErrForbidden):
		respond(c, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, tables.ErrBusy), errors.Is(err, tables.ErrSearchBusy):
		c.Header("Retry-After", "2")
		respond(c, http.StatusTooManyRequests, err.Error(), nil)
	case errors.Is(err, tables.ErrConflict), errors.Is(err, tables.ErrIdempotency):
		respond(c, http.StatusConflict, err.Error(), value)
	default:
		respond(c, http.StatusServiceUnavailable, "sheet_storage_unavailable", nil)
	}
}
