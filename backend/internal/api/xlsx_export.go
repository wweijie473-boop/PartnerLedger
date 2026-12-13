package api

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/png"
	"strings"
	"time"
	"unicode/utf8"
)

type xlsxExportSpec struct {
	Title        string
	Organization string
	ExportedAt   time.Time
	Columns      []string
	Rows         [][]string
	SealPNG      []byte
}

// buildStampedXLSX builds a self-contained OOXML .xlsx workbook with a clean print layout,
// a bottom-right organization/date signature block, and an optional transparent floating seal
// anchored directly over the signature block.
func buildStampedXLSX(spec xlsxExportSpec) ([]byte, error) {
	colCount := max(1, len(spec.Columns))
	exported := spec.ExportedAt
	if exported.IsZero() {
		exported = time.Now().In(chinaTime)
	} else {
		exported = exported.In(chinaTime)
	}
	dateText := exported.Format(time.DateOnly)
	title := sanitizeXMLText(spec.Title)
	if title == "" {
		title = "信息表"
	}
	sheetName := sanitizeSheetName(title)
	orgName := sanitizeXMLText(spec.Organization)

	var sealW, sealH int
	hasSeal := len(spec.SealPNG) > 0
	if hasSeal {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(spec.SealPNG))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			hasSeal = false
		} else {
			sealW, sealH = cfg.Width, cfg.Height
		}
	}

	colWidths := computeXLSXColWidths(spec.Columns, spec.Rows)
	// Ensure rightmost signature area has comfortable total width for org name & stamp.
	sigStartCol := max(0, colCount-2)
	if colCount >= 4 {
		sigStartCol = colCount - 3
	}
	sigAreaWidth := 0.0
	for c := sigStartCol; c < colCount; c++ {
		sigAreaWidth += colWidths[c]
	}
	if sigAreaWidth < 26 {
		colWidths[colCount-1] += 26 - sigAreaWidth
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeEntry := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}

	if err := writeEntry("[Content_Types].xml", []byte(xlsxContentTypes(hasSeal))); err != nil {
		return nil, err
	}
	if err := writeEntry("_rels/.rels", []byte(xlsxRootRels)); err != nil {
		return nil, err
	}
	if err := writeEntry("xl/workbook.xml", []byte(xlsxWorkbookXML(sheetName))); err != nil {
		return nil, err
	}
	if err := writeEntry("xl/_rels/workbook.xml.rels", []byte(xlsxWorkbookRels)); err != nil {
		return nil, err
	}
	if err := writeEntry("xl/styles.xml", []byte(xlsxStylesXML)); err != nil {
		return nil, err
	}

	// Layout rows (1-based):
	// Row 1: Title
	// Row 2: Subtitle (organization + export date + row count)
	// Row 3: Column headers
	// Row 4..3+len(Rows): Data rows
	// Row 4+len(Rows): Spacer
	// Row 5+len(Rows): Signature organization line
	// Row 6+len(Rows): Signature date line
	// Row 7+len(Rows): Bottom padding for seal overflow
	sigRow := 5 + len(spec.Rows)
	sheetXML := buildXLSXWorksheetXML(title, orgName, dateText, spec.Columns, spec.Rows, colWidths, sigStartCol, sigRow, hasSeal)
	if err := writeEntry("xl/worksheets/sheet1.xml", []byte(sheetXML)); err != nil {
		return nil, err
	}
	if hasSeal {
		if err := writeEntry("xl/worksheets/_rels/sheet1.xml.rels", []byte(xlsxSheetRels)); err != nil {
			return nil, err
		}
		if err := writeEntry("xl/drawings/drawing1.xml", []byte(buildXLSXDrawingXML(colCount, colWidths, sigStartCol, sigRow, sealW, sealH))); err != nil {
			return nil, err
		}
		if err := writeEntry("xl/drawings/_rels/drawing1.xml.rels", []byte(xlsxDrawingRels)); err != nil {
			return nil, err
		}
		if err := writeEntry("xl/media/seal.png", spec.SealPNG); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func computeXLSXColWidths(columns []string, rows [][]string) []float64 {
	widths := make([]float64, max(1, len(columns)))
	for i, col := range columns {
		widths[i] = max(12.0, float64(displayWidth(col))+5.0)
	}
	sampleLimit := min(len(rows), 200)
	for r := 0; r < sampleLimit; r++ {
		for c := 0; c < len(columns) && c < len(rows[r]); c++ {
			w := float64(displayWidth(rows[r][c])) + 3.5
			if w > widths[c] {
				widths[c] = w
			}
		}
	}
	for i := range widths {
		if widths[i] < 12 {
			widths[i] = 12
		}
		if widths[i] > 38 {
			widths[i] = 38
		}
	}
	return widths
}

func displayWidth(s string) int {
	longest := 0
	for _, line := range strings.Split(s, "\n") {
		w := 0
		for _, r := range line {
			if r > 0x7F {
				w += 2
			} else {
				w++
			}
		}
		if w > longest {
			longest = w
		}
	}
	return longest
}

func xlsxColRef(index int) string {
	index++
	var out []byte
	for index > 0 {
		index--
		out = append(out, byte('A'+index%26))
		index /= 26
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}

func sanitizeSheetName(name string) string {
	replacer := strings.NewReplacer(":", " ", "\\", " ", "/", " ", "?", " ", "*", " ", "[", "(", "]", ")")
	clean := strings.TrimSpace(replacer.Replace(name))
	if clean == "" {
		return "Sheet1"
	}
	runes := []rune(clean)
	if len(runes) > 31 {
		clean = string(runes[:31])
	}
	return clean
}

func sanitizeXMLText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == 0x9 || r == 0xA || r == 0xD || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF) {
			if utf8.ValidRune(r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

func escapeXML(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(sanitizeXMLText(s)))
	return b.String()
}

func xlsxInlineCell(ref string, style int, value string) string {
	escaped := escapeXML(value)
	preserve := ""
	if strings.HasPrefix(value, " ") || strings.HasSuffix(value, " ") || strings.ContainsAny(value, "\n\r\t") {
		preserve = ` xml:space="preserve"`
	}
	return fmt.Sprintf(`<c r="%s" t="inlineStr" s="%d"><is><t%s>%s</t></is></c>`, ref, style, preserve, escaped)
}

func buildXLSXWorksheetXML(title, orgName, dateText string, columns []string, rows [][]string, colWidths []float64, sigStartCol, sigRow int, hasSeal bool) string {
	colCount := max(1, len(columns))
	lastCol := xlsxColRef(colCount - 1)
	sigStartRef := xlsxColRef(sigStartCol)

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`)
	b.WriteString(`<sheetPr><pageSetUpPr fitToPage="1"/></sheetPr>`)
	b.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="3" topLeftCell="A4" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	b.WriteString(`<sheetFormatPr defaultRowHeight="20"/>`)
	b.WriteString(`<cols>`)
	for i, width := range colWidths {
		fmt.Fprintf(&b, `<col min="%d" max="%d" width="%.2f" customWidth="1"/>`, i+1, i+1, width)
	}
	b.WriteString(`</cols>`)
	b.WriteString(`<sheetData>`)

	// Row 1: Title
	b.WriteString(`<row r="1" ht="28" customHeight="1">`)
	b.WriteString(xlsxInlineCell("A1", 1, title))
	b.WriteString(`</row>`)

	// Row 2: Organization & export metadata
	meta := fmt.Sprintf("导出日期：%s    共 %d 条记录", dateText, len(rows))
	if orgName != "" {
		meta = fmt.Sprintf("组织：%s    %s", orgName, meta)
	}
	b.WriteString(`<row r="2" ht="20" customHeight="1">`)
	b.WriteString(xlsxInlineCell("A2", 2, meta))
	b.WriteString(`</row>`)

	// Row 3: Table headers
	b.WriteString(`<row r="3" ht="24" customHeight="1">`)
	for c, label := range columns {
		b.WriteString(xlsxInlineCell(fmt.Sprintf("%s3", xlsxColRef(c)), 3, label))
	}
	b.WriteString(`</row>`)

	// Row 4..: Data rows
	for i, row := range rows {
		rNum := 4 + i
		fmt.Fprintf(&b, `<row r="%d">`, rNum)
		for c := 0; c < len(columns); c++ {
			val := ""
			if c < len(row) {
				val = row[c]
			}
			b.WriteString(xlsxInlineCell(fmt.Sprintf("%s%d", xlsxColRef(c), rNum), 4, val))
		}
		b.WriteString(`</row>`)
	}

	// Spacer row + bottom-right signature block where the transparent seal overlaps cleanly.
	fmt.Fprintf(&b, `<row r="%d" ht="18" customHeight="1"/>`, sigRow-1)
	orgLine := orgName
	if orgLine == "" {
		orgLine = "公司盖章"
	}
	fmt.Fprintf(&b, `<row r="%d" ht="26" customHeight="1">`, sigRow)
	b.WriteString(xlsxInlineCell(fmt.Sprintf("%s%d", sigStartRef, sigRow), 5, orgLine))
	b.WriteString(`</row>`)
	fmt.Fprintf(&b, `<row r="%d" ht="24" customHeight="1">`, sigRow+1)
	b.WriteString(xlsxInlineCell(fmt.Sprintf("%s%d", sigStartRef, sigRow+1), 6, dateText))
	b.WriteString(`</row>`)
	fmt.Fprintf(&b, `<row r="%d" ht="34" customHeight="1"/>`, sigRow+2)

	b.WriteString(`</sheetData>`)

	// Merge title, subtitle, and signature cells when table has multiple columns.
	var merges []string
	if colCount > 1 {
		merges = append(merges,
			fmt.Sprintf("A1:%s1", lastCol),
			fmt.Sprintf("A2:%s2", lastCol),
		)
	}
	if sigStartCol < colCount-1 {
		merges = append(merges,
			fmt.Sprintf("%s%d:%s%d", sigStartRef, sigRow, lastCol, sigRow),
			fmt.Sprintf("%s%d:%s%d", sigStartRef, sigRow+1, lastCol, sigRow+1),
		)
	}
	if len(merges) > 0 {
		fmt.Fprintf(&b, `<mergeCells count="%d">`, len(merges))
		for _, m := range merges {
			fmt.Fprintf(&b, `<mergeCell ref="%s"/>`, m)
		}
		b.WriteString(`</mergeCells>`)
	}

	b.WriteString(`<pageMargins left="0.5" right="0.5" top="0.6" bottom="0.6" header="0.3" footer="0.3"/>`)
	orientation := "portrait"
	if colCount > 6 {
		orientation = "landscape"
	}
	fmt.Fprintf(&b, `<pageSetup paperSize="9" orientation="%s" fitToWidth="1" fitToHeight="0"/>`, orientation)
	if hasSeal {
		b.WriteString(`<drawing r:id="rId1"/>`)
	}
	b.WriteString(`</worksheet>`)
	return b.String()
}

// buildXLSXDrawingXML places the transparent seal right over the bottom-right signature block,
// preserving natural aspect ratio at ~38mm diameter (standard company round stamp size).
func buildXLSXDrawingXML(colCount int, colWidths []float64, sigStartCol, sigRow, imgW, imgH int) string {
	// Target ~38mm (1,368,000 EMU; 1 inch = 914,400 EMU = 25.4mm => 1mm = 36,000 EMU).
	const targetMaxEMU = 1368000
	var cx, cy int64
	if imgW >= imgH {
		cx = targetMaxEMU
		cy = int64(targetMaxEMU) * int64(imgH) / int64(imgW)
	} else {
		cy = targetMaxEMU
		cx = int64(targetMaxEMU) * int64(imgW) / int64(imgH)
	}
	// Estimate column widths in EMU (~72,000 EMU per Excel character width unit) to position
	// the stamp neatly aligned near the right edge over the signature text.
	const emuPerChar = 72000.0
	totalSigEMU := 0.0
	for c := sigStartCol; c < colCount; c++ {
		totalSigEMU += colWidths[c] * emuPerChar
	}
	// Right-aligned offset: leave ~4mm (144,000 EMU) breathing room from the right table edge.
	fromRight := float64(cx) + 144000.0
	targetFromSigStart := max(0.0, totalSigEMU-fromRight)
	anchorCol := sigStartCol
	colOff := int64(targetFromSigStart)
	for anchorCol < colCount-1 {
		wEMU := int64(colWidths[anchorCol] * emuPerChar)
		if colOff < wEMU {
			break
		}
		colOff -= wEMU
		anchorCol++
	}
	// Row index is 0-based; place stamp starting slightly above the org-name row so it
	// centers vertically across the org-name and date rows.
	anchorRow := max(0, sigRow-2)
	rowOff := int64(50000)

	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
		`<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`+
		`<xdr:oneCellAnchor>`+
		`<xdr:from><xdr:col>%d</xdr:col><xdr:colOff>%d</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>%d</xdr:rowOff></xdr:from>`+
		`<xdr:ext cx="%d" cy="%d"/>`+
		`<xdr:pic>`+
		`<xdr:nvPicPr><xdr:cNvPr id="2" name="公司公章"/><xdr:cNvPicPr><a:picLocks noChangeAspect="1"/></xdr:cNvPicPr></xdr:nvPicPr>`+
		`<xdr:blipFill><a:blip r:embed="rId1"/><a:stretch><a:fillRect/></a:stretch></xdr:blipFill>`+
		`<xdr:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></xdr:spPr>`+
		`</xdr:pic>`+
		`<xdr:clientData/>`+
		`</xdr:oneCellAnchor>`+
		`</xdr:wsDr>`, anchorCol, colOff, anchorRow, rowOff, cx, cy, cx, cy)
}

func xlsxContentTypes(hasSeal bool) string {
	extra := ""
	if hasSeal {
		extra = `<Default Extension="png" ContentType="image/png"/><Override PartName="/xl/drawings/drawing1.xml" ContentType="application/vnd.openxmlformats-officedocument.drawing+xml"/>`
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		extra +
		`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
		`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.worksheet+xml"/>` +
		`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
		`</Types>`
}

func xlsxWorkbookXML(sheetName string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
		`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`+
		`<sheets><sheet name="%s" sheetId="1" r:id="rId1"/></sheets>`+
		`</workbook>`, escapeXML(sheetName))
}

const xlsxRootRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
	`</Relationships>`

const xlsxWorkbookRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
	`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
	`</Relationships>`

const xlsxSheetRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/>` +
	`</Relationships>`

const xlsxDrawingRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/seal.png"/>` +
	`</Relationships>`

const xlsxStylesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
	`<fonts count="4">` +
	`<font><sz val="10"/><color rgb="FF1B2635"/><name val="Microsoft YaHei"/></font>` +
	`<font><b/><sz val="14"/><color rgb="FF1B2635"/><name val="Microsoft YaHei"/></font>` +
	`<font><sz val="9"/><color rgb="FF455467"/><name val="Microsoft YaHei"/></font>` +
	`<font><b/><sz val="10"/><color rgb="FF1B2635"/><name val="Microsoft YaHei"/></font>` +
	`</fonts>` +
	`<fills count="3">` +
	`<fill><patternFill patternType="none"/></fill>` +
	`<fill><patternFill patternType="gray125"/></fill>` +
	`<fill><patternFill patternType="solid"><fgColor rgb="FFEDF2F8"/><bgColor indexed="64"/></patternFill></fill>` +
	`</fills>` +
	`<borders count="2">` +
	`<border><left/><right/><top/><bottom/><diagonal/></border>` +
	`<border>` +
	`<left style="thin"><color rgb="FF9DAAB9"/></left>` +
	`<right style="thin"><color rgb="FF9DAAB9"/></right>` +
	`<top style="thin"><color rgb="FF9DAAB9"/></top>` +
	`<bottom style="thin"><color rgb="FF9DAAB9"/></bottom>` +
	`<diagonal/>` +
	`</border>` +
	`</borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="7">` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
	`<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1" applyAlignment="1"><alignment horizontal="left" vertical="center"/></xf>` +
	`<xf numFmtId="0" fontId="2" fillId="0" borderId="0" xfId="0" applyFont="1" applyAlignment="1"><alignment horizontal="left" vertical="center"/></xf>` +
	`<xf numFmtId="0" fontId="3" fillId="2" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="left" vertical="center" wrapText="1"/></xf>` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="1" xfId="0" applyFont="1" applyBorder="1" applyAlignment="1"><alignment horizontal="left" vertical="top" wrapText="1"/></xf>` +
	`<xf numFmtId="0" fontId="3" fillId="0" borderId="0" xfId="0" applyFont="1" applyAlignment="1"><alignment horizontal="right" vertical="center"/></xf>` +
	`<xf numFmtId="0" fontId="2" fillId="0" borderId="0" xfId="0" applyFont="1" applyAlignment="1"><alignment horizontal="right" vertical="center"/></xf>` +
	`</cellXfs>` +
	`</styleSheet>`
