package tables

import (
	"context"
	"database/sql"
	"math/big"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/wweijie473-boop/PartnerLedger/backend/internal/data"
)

type ViewOptions struct {
	Start, Count, Column int
	Filter, Order        string
}

type RowView struct {
	Revision uint64 `json:"revision"`
	Rows     []int  `json:"rows"`
}

func (s Service) ViewRows(ctx context.Context, actor data.User, id string, options ViewOptions) (RowView, error) {
	select {
	case s.searchSlots <- struct{}{}:
		defer func() { <-s.searchSlots }()
	default:
		return RowView{}, ErrSearchBusy
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return RowView{}, err
	}
	defer tx.Rollback()
	sheet, err := fetch(ctx, tx, actor, id, "")
	if err != nil {
		return RowView{}, err
	}
	rows, err := viewRows(ctx, tx, sheet, options)
	if err != nil {
		return RowView{}, err
	}
	return RowView{sheet.Revision, rows}, tx.Commit()
}

func viewRows(ctx context.Context, tx *sql.Tx, sheet Sheet, options ViewOptions) ([]int, error) {
	if options.Start < 0 || options.Start >= sheet.RowCount || options.Count < 1 || options.Count > MaxExportRows ||
		options.Column < 0 || options.Column >= len(sheet.Columns) || utf8.RuneCountInString(options.Filter) > 160 ||
		options.Order != "" && options.Order != "asc" && options.Order != "desc" {
		return nil, ErrInvalid
	}
	end := min(sheet.RowCount, options.Start+options.Count)
	rows, err := tx.QueryContext(ctx, "SELECT row_no,input FROM pl_sheet_cells WHERE sheet_id=? AND col_no=? AND row_no>=? AND row_no<?",
		sheet.ID, options.Column, options.Start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make(map[int]string)
	for rows.Next() {
		var row int
		var value string
		if err := rows.Scan(&row, &value); err != nil {
			return nil, err
		}
		values[row] = value
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return sortViewRows(values, options, end, sheet.Columns[options.Column].Kind), nil
}

func sortViewRows(values map[int]string, options ViewOptions, end int, kind string) []int {
	result := make([]int, 0, end-options.Start)
	keys := make(map[int]string)
	numbers := make(map[int]*big.Rat)
	needle := strings.ToLower(strings.TrimSpace(options.Filter))
	for row := options.Start; row < end; row++ {
		key := strings.ToLower(values[row])
		if !strings.Contains(key, needle) {
			continue
		}
		result = append(result, row)
		if options.Order != "" {
			keys[row] = key
			if (kind == "number" || kind == "auto") && decimalPattern.MatchString(key) {
				numbers[row], _ = new(big.Rat).SetString(key)
			}
		}
	}
	if options.Order == "" {
		return result
	}
	sort.SliceStable(result, func(i, j int) bool {
		left, right := result[i], result[j]
		if (keys[left] == "") != (keys[right] == "") {
			return keys[right] == ""
		}
		a, b := numbers[left], numbers[right]
		order := strings.Compare(keys[left], keys[right])
		switch {
		case a != nil && b != nil:
			order = a.Cmp(b)
		case a != nil:
			order = -1
		case b != nil:
			order = 1
		}
		if options.Order == "desc" {
			return order > 0
		}
		return order < 0
	})
	return result
}
