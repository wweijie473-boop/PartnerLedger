package tables

import (
	"context"
	"database/sql"
	"encoding/csv"
	"io"
	"strings"
	"unicode"

	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
)

const MaxExportRows = 10000

func (s Service) ExportCSV(ctx context.Context, actor data.User, id string, start int, count int, out io.Writer) error {
	return s.ExportCSVRange(ctx, actor, id, ViewOptions{Start: start, Count: count}, false, false, out)
}

func (s Service) ExportCSVRange(ctx context.Context, actor data.User, id string, options ViewOptions, exact, projected bool, out io.Writer) error {
	start, count := options.Start, options.Count
	if start < 0 || start >= MaxRows || count < 1 || count > MaxExportRows {
		return ErrInvalid
	}
	select {
	case s.exportSlots <- struct{}{}:
		defer func() { <-s.exportSlots }()
	default:
		return ErrBusy
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	sheet, err := fetch(ctx, tx, actor, id, "")
	if err != nil {
		return err
	}
	var order []int
	if projected {
		order, err = viewRows(ctx, tx, sheet, options)
		if err != nil {
			return err
		}
	} else if exact {
		if start+count > sheet.RowCount {
			return ErrInvalid
		}
		order = make([]int, count)
		for i := range order {
			order[i] = start + i
		}
	}
	var bytes int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(OCTET_LENGTH(input)),0) FROM pl_sheet_cells
		WHERE sheet_id=? AND row_no>=? AND row_no<?`, id, start, start+count).Scan(&bytes); err != nil {
		return err
	}
	if bytes > 8<<20 {
		return ErrInvalid
	}
	rows, err := tx.QueryContext(ctx, `SELECT row_no,col_no,input FROM pl_sheet_cells
		WHERE sheet_id=? AND row_no>=? AND row_no<? ORDER BY row_no,col_no`, id, start, start+count)
	if err != nil {
		return err
	}
	defer rows.Close()
	if _, err := io.WriteString(out, "\uFEFF"); err != nil {
		return err
	}
	csvOut := csv.NewWriter(out)
	record := make([]string, len(sheet.Columns))
	for i, column := range sheet.Columns {
		record[i] = safeCSV(column.Label)
	}
	if err := csvOut.Write(record); err != nil {
		return err
	}
	if exact || projected {
		positions := make(map[int]int, len(order))
		for i, row := range order {
			positions[row] = i
		}
		matrix := make([][]Cell, len(order))
		for rows.Next() {
			var cell Cell
			if err := rows.Scan(&cell.Row, &cell.Col, &cell.Input); err != nil {
				return err
			}
			if i, ok := positions[cell.Row]; ok {
				matrix[i] = append(matrix[i], cell)
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, cells := range matrix {
			clear(record)
			for _, cell := range cells {
				record[cell.Col] = safeCSV(cell.Input)
			}
			if err := csvOut.Write(record); err != nil {
				return err
			}
		}
		csvOut.Flush()
		if err := csvOut.Error(); err != nil {
			return err
		}
		return tx.Commit()
	}
	clear(record)
	row := start
	hasData := false
	for rows.Next() {
		var cell Cell
		if err := rows.Scan(&cell.Row, &cell.Col, &cell.Input); err != nil {
			return err
		}
		for row < cell.Row {
			if err := csvOut.Write(record); err != nil {
				return err
			}
			clear(record)
			row++
		}
		record[cell.Col], hasData = safeCSV(cell.Input), true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if hasData {
		if err := csvOut.Write(record); err != nil {
			return err
		}
	}
	csvOut.Flush()
	if err := csvOut.Error(); err != nil {
		return err
	}
	return tx.Commit()
}

type ExportData struct {
	Title   string
	Columns []string
	Rows    [][]string
}

func (s Service) ExportRowsRange(ctx context.Context, actor data.User, id string, options ViewOptions, exact, projected bool) (ExportData, error) {
	start, count := options.Start, options.Count
	if start < 0 || start >= MaxRows || count < 1 || count > MaxExportRows {
		return ExportData{}, ErrInvalid
	}
	select {
	case s.exportSlots <- struct{}{}:
		defer func() { <-s.exportSlots }()
	default:
		return ExportData{}, ErrBusy
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return ExportData{}, err
	}
	defer tx.Rollback()
	sheet, err := fetch(ctx, tx, actor, id, "")
	if err != nil {
		return ExportData{}, err
	}
	var order []int
	if projected {
		order, err = viewRows(ctx, tx, sheet, options)
		if err != nil {
			return ExportData{}, err
		}
	} else if exact {
		if start+count > sheet.RowCount {
			return ExportData{}, ErrInvalid
		}
		order = make([]int, count)
		for i := range order {
			order[i] = start + i
		}
	}
	var byteSize int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(OCTET_LENGTH(input)),0) FROM pl_sheet_cells
		WHERE sheet_id=? AND row_no>=? AND row_no<?`, id, start, start+count).Scan(&byteSize); err != nil {
		return ExportData{}, err
	}
	if byteSize > 8<<20 {
		return ExportData{}, ErrInvalid
	}
	rows, err := tx.QueryContext(ctx, `SELECT row_no,col_no,input FROM pl_sheet_cells
		WHERE sheet_id=? AND row_no>=? AND row_no<? ORDER BY row_no,col_no`, id, start, start+count)
	if err != nil {
		return ExportData{}, err
	}
	defer rows.Close()
	columns := make([]string, len(sheet.Columns))
	for i, column := range sheet.Columns {
		columns[i] = column.Label
	}
	var outRows [][]string
	if exact || projected {
		positions := make(map[int]int, len(order))
		for i, row := range order {
			positions[row] = i
		}
		matrix := make([][]Cell, len(order))
		for rows.Next() {
			var cell Cell
			if err := rows.Scan(&cell.Row, &cell.Col, &cell.Input); err != nil {
				return ExportData{}, err
			}
			if i, ok := positions[cell.Row]; ok {
				matrix[i] = append(matrix[i], cell)
			}
		}
		if err := rows.Err(); err != nil {
			return ExportData{}, err
		}
		lastNonEmpty := -1
		for i, cells := range matrix {
			if len(cells) > 0 {
				lastNonEmpty = i
			}
		}
		limit := lastNonEmpty + 1
		if projected {
			limit = len(matrix)
		}
		outRows = make([][]string, limit)
		for i := 0; i < limit; i++ {
			record := make([]string, len(sheet.Columns))
			for _, cell := range matrix[i] {
				if cell.Col >= 0 && cell.Col < len(record) {
					record[cell.Col] = cell.Input
				}
			}
			outRows[i] = record
		}
	} else {
		record := make([]string, len(sheet.Columns))
		row := start
		hasData := false
		for rows.Next() {
			var cell Cell
			if err := rows.Scan(&cell.Row, &cell.Col, &cell.Input); err != nil {
				return ExportData{}, err
			}
			for row < cell.Row {
				cp := make([]string, len(record))
				copy(cp, record)
				outRows = append(outRows, cp)
				clear(record)
				row++
			}
			if cell.Col >= 0 && cell.Col < len(record) {
				record[cell.Col], hasData = cell.Input, true
			}
		}
		if err := rows.Err(); err != nil {
			return ExportData{}, err
		}
		if hasData {
			cp := make([]string, len(record))
			copy(cp, record)
			outRows = append(outRows, cp)
		}
	}
	if err := tx.Commit(); err != nil {
		return ExportData{}, err
	}
	return ExportData{Title: sheet.Name, Columns: columns, Rows: outRows}, nil
}

func safeCSV(value string) string {
	trimmed := strings.TrimLeftFunc(value, func(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' })
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) && !decimalPattern.MatchString(trimmed) {
		return "'" + value
	}
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") {
		return "'" + value
	}
	return value
}
