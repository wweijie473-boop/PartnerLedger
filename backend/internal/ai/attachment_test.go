package ai

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func TestExtractDocumentBytes(t *testing.T) {
	csvOut, err := ExtractDocumentBytes("客户采购清单.csv", []byte("模块,席位\r\n财务,15\r\n库存,10\r\n"))
	if err != nil {
		t.Fatalf("csv extract error: %v", err)
	}
	if !strings.Contains(csvOut, "财务,15") || !strings.Contains(csvOut, "库存,10") {
		t.Fatalf("unexpected csv output: %q", csvOut)
	}

	// Build minimal .docx in-memory
	var docxBuf bytes.Buffer
	zw := zip.NewWriter(&docxBuf)
	f, _ := zw.Create("word/document.xml")
	_, _ = f.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:r><w:t>制造企业150人</w:t></w:r></w:p>
    <w:p><w:r><w:t>采购T+Cloud财务与生产模块30席</w:t></w:r></w:p>
  </w:body>
</w:document>`))
	_ = zw.Close()

	docxOut, err := ExtractDocumentBytes("招标需求.docx", docxBuf.Bytes())
	if err != nil {
		t.Fatalf("docx extract error: %v", err)
	}
	if !strings.Contains(docxOut, "制造企业150人") || !strings.Contains(docxOut, "30席") {
		t.Fatalf("unexpected docx output: %q", docxOut)
	}

	// Build minimal .xlsx in-memory
	var xlsxBuf bytes.Buffer
	xzw := zip.NewWriter(&xlsxBuf)
	ss, _ := xzw.Create("xl/sharedStrings.xml")
	_, _ = ss.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><sst><si><t>畅捷通好业财</t></si><si><t>云部署</t></si></sst>`))
	sh, _ := xzw.Create("xl/worksheets/sheet1.xml")
	_, _ = sh.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><worksheet><sheetData><row><c t="s"><v>0</v></c><c t="s"><v>1</v></c><c><v>25</v></c></row></sheetData></worksheet>`))
	_ = xzw.Close()

	xlsxOut, err := ExtractDocumentBytes("选型参数.xlsx", xlsxBuf.Bytes())
	if err != nil {
		t.Fatalf("xlsx extract error: %v", err)
	}
	if !strings.Contains(xlsxOut, "畅捷通好业财 | 云部署 | 25") {
		t.Fatalf("unexpected xlsx output: %q", xlsxOut)
	}
}
